"""Offline regressions for VM harness review findings; no cluster operations."""
import argparse
import contextlib
import copy
import importlib.util
import io
import json
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest
from unittest import mock

ROOT = Path(__file__).resolve().parents[2]
spec = importlib.util.spec_from_file_location('review_vm_experiment', ROOT / 'hack/prototype/vm/experiment.py')
h = importlib.util.module_from_spec(spec)
spec.loader.exec_module(h)


def inputs():
    return argparse.Namespace(context='etl7', run_id='12345678-1234-1234-1234-123456789abc',
        source='quay.io/raffaelespazzoli/bootc-volume-upload-test@sha256:' + 'a' * 64,
        worker='quay.io/raffaelespazzoli/bootc-volume-upload-worker@sha256:' + 'b' * 64,
        build_seconds=300)


def reply(value):
    return subprocess.CompletedProcess([], 0, json.dumps(value) if value is not None else '', '')


class ReviewSafety(unittest.TestCase):
    def setUp(self):
        self.directory = tempfile.TemporaryDirectory()
        self.addCleanup(self.directory.cleanup)
        self.path = Path(self.directory.name)
        self.args = inputs()
        self.run = h.Run(self.args, self.path)

    def test_console_log_truncated_utf8_is_diagnostic_only(self):
        # Execute a harmless real process so decoding happens in subprocess.run,
        # exactly as for kubectl's --limit-bytes output (including a split suffix).
        self.run.base = [sys.executable, '-c',
                         "import os; os.write(1, b'console \\xff tail \\xe2\\x82')"]
        completed = self.run.command('logs', 'launcher', '-c', 'guest-console-log',
                                     '--limit-bytes=64056')
        self.assertEqual(completed.returncode, 0)
        self.assertEqual(completed.stdout, 'console \ufffd tail \ufffd')
        journal = json.loads((self.path / 'commands.jsonl').read_text())
        self.assertEqual(journal['exitCode'], 0)

    def test_structured_commands_and_other_logs_keep_strict_utf8(self):
        self.run.base = [sys.executable, '-c',
                         "import os; os.write(1, b'{\"value\":\"\\xff\"}')"]
        for argv in [('get', 'pod', 'launcher', '-o', 'json'),
                     ('logs', 'launcher', '-c', 'compute'),
                     ('get', 'pod', 'guest-console-log', '-o', 'json')]:
            with self.subTest(argv=argv), self.assertRaises(UnicodeDecodeError):
                self.run.command(*argv)

    def test_registry_hostname_is_literal(self):
        for field in ('source', 'worker'):
            args = inputs()
            setattr(args, field, getattr(args, field).replace('quay.io', 'quayxio'))
            with self.assertRaises(ValueError):
                h.validate(args)

    def test_lost_create_response_recovers_uid_but_preserves_error(self):
        obj = h.manifests(self.args)[-1]
        def get_created(*unused):
            created = copy.deepcopy(obj)
            created['metadata']['uid'] = 'owned-uid'
            return created
        error = subprocess.TimeoutExpired('kubectl create', 30)
        with mock.patch.object(self.run, 'command', side_effect=[reply(None), error]), mock.patch.object(self.run, 'get', side_effect=get_created):
            with self.assertRaises(subprocess.TimeoutExpired) as caught:
                self.run.create(obj)
        self.assertIs(caught.exception, error)
        self.assertEqual(self.run.inventory[-1]['uid'], 'owned-uid')
        self.assertEqual(json.loads((self.path / 'inventory.json').read_text())[-1]['uid'], 'owned-uid')

    def test_existing_or_racing_foreign_vm_never_adopted(self):
        obj = h.manifests(self.args)[-1]
        with mock.patch.object(self.run, 'command', return_value=reply(obj)) as command:
            with self.assertRaisesRegex(ValueError, 'already exists'):
                self.run.create(obj)
            self.assertEqual(command.call_count, 1)
        foreign = copy.deepcopy(obj)
        foreign['metadata'].update(uid='foreign', annotations={h.CREATE_TOKEN: 'different-invocation'})
        with mock.patch.object(self.run, 'command', side_effect=[reply(None), RuntimeError('conflict')]), mock.patch.object(self.run, 'get', return_value=foreign):
            with self.assertRaisesRegex(RuntimeError, 'conflict'):
                self.run.create(obj)
        self.assertEqual(self.run.inventory, [])
        self.assertEqual(self.run.diagnostic_errors[-1]['operation'], 'recover-create:VirtualMachine')

    def test_capture_attempts_every_resource_after_failure(self):
        def command(*argv):
            if argv[1] in ('vm', 'pvc'):
                raise RuntimeError('API unavailable')
            return reply({'items': []})
        with mock.patch.object(self.run, 'command', side_effect=command) as call:
            self.assertFalse(self.run.capture('vm'))
        self.assertEqual(call.call_count, 6)
        self.assertTrue((self.path / 'secrets-final.json').exists())
        self.assertEqual(len(json.loads((self.path / 'diagnostic-errors.json').read_text())), 2)

    def test_serial_archive_preserves_bootstrap_and_records_gaps(self):
        first = 'package inventory\n' + 'x' * 4500
        current = first[-4096:] + '\nnew stage\n'
        with contextlib.redirect_stdout(io.StringIO()):
            self.run.record_console(first)
            self.run.record_console(current)
            self.run.record_console('no overlapping evidence\n')
        saved = (self.path / 'console.log').read_text()
        self.assertTrue(saved.startswith('package inventory\n'))
        self.assertEqual(saved.count('new stage'), 1)
        self.assertTrue(saved.endswith('no overlapping evidence\n'))
        self.assertIn('serial evidence gap', saved)
        self.assertEqual(len((self.path / 'console-gaps.jsonl').read_text().splitlines()), 1)
        with mock.patch.object(h, 'MAX_CONSOLE_BYTES', self.run.console_bytes):
            with self.assertRaisesRegex(ValueError, 'size bound'):
                self.run.record_console('extra evidence')
        self.assertEqual((self.path / 'console.log').read_text(), saved)

    def test_platform_baseline_enforced(self):
        version = {'status': {'desired': {'version': '4.22.8'}, 'history': [{'version': '4.22.8', 'state': 'Completed'}]}}
        storage = {'provisioner': 'csi.trident.netapp.io'}
        virt = {'items': [{'status': {'versions': [{'name': 'operator', 'version': '4.22.9'}]}}]}
        nodes = {'items': [{'status': {'nodeInfo': {'architecture': 'amd64'}}}]}
        h.validate_platform(version, storage, virt, nodes)
        for index, bad in [(0, {'status': {'desired': {'version': '4.23.0'}}}),
                           (0, {'status': {'desired': {'version': '4.22.8'}, 'history': [{'state': 'Partial', 'version': '4.22.8'}]}}),
                           (1, {'provisioner': 'other'}), (2, {'items': []}), (3, {'items': []})]:
            values = [version, storage, virt, nodes]
            values[index] = bad
            with self.assertRaises(ValueError):
                h.validate_platform(*values)

    def recorded_runtime(self):
        evidence = json.loads((ROOT / 'docs/vm-worker-evidence.json').read_text())['conversionAttempts'][-1]
        return evidence['vm'], evidence['vmi']['items'][0], evidence['pods']['items'][0]

    def test_recorded_successful_runtime_profile_is_accepted(self):
        vm, vmi, pod = self.recorded_runtime()
        h.validate_runtime(vm, vmi, pod)
        # These are platform exceptions actually captured, not broader guest grants.
        self.assertEqual(pod['spec']['securityContext']['runAsUser'], 107)
        self.assertIn('NET_BIND_SERVICE', pod['spec']['containers'][0]['securityContext']['capabilities']['add'])
        self.assertIn('cpu', pod['spec']['initContainers'][0]['resources']['limits'])

    def test_runtime_admission_mutations_rejected(self):
        vm, vmi, pod = self.recorded_runtime()
        mutations = [
            lambda v, p: v['spec']['domain']['resources']['limits'].update(cpu='4'),
            lambda v, p: v['spec']['volumes'].append({'name': 'host', 'hostDisk': {'path': '/dev/sda'}}),
            lambda v, p: p['spec'].update(hostPID=True),
            lambda v, p: p['spec'].update(automountServiceAccountToken=True),
            lambda v, p: p['metadata']['ownerReferences'][0].update(uid='other'),
            lambda v, p: p['spec']['volumes'].append({'name': 'host', 'hostPath': {'path': '/'}}),
            lambda v, p: p['spec']['volumes'].append({'name': 'secret', 'secret': {'secretName': 'unrelated'}}),
            lambda v, p: p['spec']['containers'][0]['securityContext'].update(privileged=True),
            lambda v, p: p['spec']['containers'][0]['securityContext']['capabilities']['add'].append('SYS_ADMIN'),
            lambda v, p: p['spec']['containers'][0]['resources']['limits'].update(cpu='4'),
        ]
        for mutate in mutations:
            with self.subTest(mutation=mutate):
                vi, po = copy.deepcopy(vmi), copy.deepcopy(pod)
                mutate(vi, po)
                with self.assertRaises(ValueError):
                    h.validate_runtime(vm, vi, po)

    def test_execute_recovers_and_halts_lost_vm_create_without_masking_failure(self):
        objects = h.manifests(self.args)
        primary = subprocess.TimeoutExpired('create VM', 30)
        def create(obj):
            obj = copy.deepcopy(obj)
            obj['metadata']['uid'] = obj['kind'] + '-uid'
            self.run.remember_created(obj)
            if obj['kind'] == 'VirtualMachine':
                raise primary
            return obj
        def command(*argv, **kwargs):
            return reply(json.loads(kwargs['data'])) if '--dry-run=server' in argv else reply({'items': []})
        with mock.patch.object(self.run, 'get', return_value={}), mock.patch.object(self.run, 'command', side_effect=command), \
             mock.patch.object(h, 'validate_platform'), mock.patch.object(self.run, 'create', side_effect=create), \
             mock.patch.object(self.run, 'halt', side_effect=RuntimeError('halt unavailable')) as halt, \
             mock.patch.object(self.run, 'capture', return_value=False) as capture:
            with self.assertRaises(subprocess.TimeoutExpired) as caught:
                self.run.execute(objects)
        self.assertIs(caught.exception, primary)
        halt.assert_called_once_with(objects[-1]['metadata']['name'], 'VirtualMachine-uid')
        capture.assert_called_once()
        self.assertEqual(self.run.diagnostic_errors[-1]['operation'], 'halt')
        self.assertFalse((self.path / 'result.json').exists())

    def test_execute_waits_for_launcher_success(self):
        objects = h.manifests(self.args)
        vm = copy.deepcopy(objects[-1]); vm['metadata']['uid'] = 'vm'
        vmi = {'metadata': {'uid': 'vmi', 'labels': {h.LABEL: self.args.run_id}, 'ownerReferences': [{'uid': 'vm'}]},
               'spec': copy.deepcopy(vm['spec']['template']['spec']), 'status': {'phase': 'Succeeded'}}
        pod = {'metadata': {'name': 'launcher', 'uid': 'pod'}, 'spec': {'containers': [{'name': 'guest-console-log'}]}, 'status': {'phase': 'Running'}}
        result = dict(schemaVersion=1, runId=self.args.run_id, source=self.args.source, worker=self.args.worker,
                      exitCode=0, bytes=1048576, sha256='c' * 64)
        created = {}
        def create(obj):
            actual = copy.deepcopy(obj); actual['metadata']['uid'] = 'vm' if obj['kind'] == 'VirtualMachine' else obj['metadata']['name']
            created[(obj['kind'], obj['metadata']['name'])] = actual
            self.run.remember_created(actual)
            return actual
        def get(kind, name):
            if kind == 'vm': return vm
            return created.get((kind, name), {})
        def command(*argv, **kwargs):
            if '--dry-run=server' in argv: return reply(json.loads(kwargs['data']))
            if argv[:2] == ('get', 'vmi'): return reply({'items': [vmi]})
            if argv[:2] == ('get', 'pods'): return reply({'items': [pod]})
            if argv[0] == 'logs': return subprocess.CompletedProcess([], 0, 'BOOTC_VM_RESULT ' + json.dumps(result) + '\n', '')
            return reply({'items': []})
        def sleep(unused):
            self.assertFalse((self.path / 'result.json').exists())
            pod['status']['phase'] = 'Succeeded'
        with mock.patch.object(self.run, 'get', side_effect=get), mock.patch.object(self.run, 'command', side_effect=command), \
             mock.patch.object(h, 'validate_platform'), mock.patch.object(h, 'validate_runtime'), \
             mock.patch.object(self.run, 'create', side_effect=create), mock.patch.object(self.run, 'capture', return_value=True), \
             mock.patch.object(h.time, 'sleep', side_effect=sleep) as pause, contextlib.redirect_stdout(io.StringIO()):
            self.run.execute(objects)
        self.assertEqual(pause.call_count, 1)
        self.assertEqual(json.loads((self.path / 'result.json').read_text()), result)


if __name__ == '__main__':
    unittest.main()
