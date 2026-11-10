"""Offline regressions for bounded Story 1.4 acceptance and export helpers."""
import copy
import gzip
import hashlib
import importlib.util
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import time
import unittest
from unittest.mock import Mock, patch

ROOT = Path(__file__).resolve().parents[2]


def load(name, path):
    spec = importlib.util.spec_from_file_location(name, ROOT / path)
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


export = load('appliance_export', 'hack/worker-appliance/export.py')
consumer = load('story14_consumer', 'test/prototype/story14/consumer.py')
observe = load('story14_observe_guard', 'test/prototype/story14/observe.py')


class ExportDeadlineTests(unittest.TestCase):
    def test_stalled_stream_is_killed_and_reaped(self):
        children = []
        real_popen = subprocess.Popen
        def launch(*args, **kwargs):
            child = real_popen(*args, **kwargs)
            children.append(child)
            return child
        with tempfile.TemporaryDirectory() as tmp, patch.object(export.subprocess, 'Popen', side_effect=launch):
            started = time.monotonic()
            with self.assertRaisesRegex(TimeoutError, 'stream deadline'):
                export.export_stream([sys.executable, '-c', 'import time; time.sleep(30)'],
                                     Path(tmp)/'raw', dict(bytes=1, sha256='unused'), timeout_seconds=0.15)
            self.assertLess(time.monotonic()-started, 5)
            self.assertIsNotNone(children[0].returncode)
            self.assertTrue(children[0].stdout.closed)

    def test_valid_stream_and_failure_both_reap_child(self):
        data = b'\0'*1024+b'bootc'
        compressed = gzip.compress(data)
        command = [sys.executable, '-c', 'import sys;sys.stdout.buffer.write('+repr(compressed)+')']
        with tempfile.TemporaryDirectory() as tmp:
            count, checksum = export.export_stream(command, Path(tmp)/'raw', dict(bytes=len(data), sha256=hashlib.sha256(data).hexdigest()), timeout_seconds=2)
            self.assertEqual(count, len(data))
            self.assertEqual(checksum, hashlib.sha256(data).hexdigest())
            with self.assertRaises(ValueError):
                export.export_stream(command, Path(tmp)/'wrong', dict(bytes=1, sha256='wrong'), timeout_seconds=2)


class ConsumerShutdownTests(unittest.TestCase):
    def objects(self):
        vm = dict(metadata=dict(name='vm', uid='vm-uid', generation=2), spec=dict(runStrategy='Halted'), status=dict(printableStatus='Stopping', observedGeneration=1))
        vmi = dict(metadata=dict(name='vm', uid='vmi-uid', ownerReferences=[dict(uid='vm-uid')]), status=dict(phase='Running'))
        pod = dict(metadata=dict(name='launcher', uid='pod-uid', labels={'kubevirt.io/created-by':'vmi-uid'}), status=dict(phase='Running'))
        return vm, vmi, pod

    def test_delayed_shutdown_retains_terminal_evidence(self):
        vm, vmi, pod = self.objects()
        reads = 0
        def get(kind, name=None):
            nonlocal reads
            if kind == 'vm':
                reads += 1
                obj = copy.deepcopy(vm)
                if reads >= 3:
                    obj['status'] = dict(printableStatus='Stopped', observedGeneration=2)
                return obj
            obj = copy.deepcopy(vmi if kind == 'vmi' else pod)
            if reads >= 3: obj['status']['phase'] = 'Failed'
            return dict(items=[obj])
        with tempfile.TemporaryDirectory() as tmp, patch.object(consumer, 'get', side_effect=get), patch.object(consumer.time, 'sleep'), patch.object(consumer.subprocess, 'run', return_value=Mock(returncode=0)) as run:
            consumer.stop_and_wait('vm', 'vm-uid', Path(tmp), vmi, pod)
            evidence = json.loads((Path(tmp)/'shutdown-result.json').read_text())
            self.assertEqual(evidence['launcher']['status']['phase'], 'Failed')
            self.assertGreaterEqual(reads, 3)
            self.assertEqual(run.call_count, 1)
            self.assertIn('replace', run.call_args.args[0])
            self.assertNotIn('delete', run.call_args.args[0])

    def test_uid_confirmed_removal_after_current_generation_stopped(self):
        vm, vmi, pod = self.objects()
        vm['status'] = dict(printableStatus='Stopped', observedGeneration=2)
        with tempfile.TemporaryDirectory() as tmp, patch.object(consumer, 'get', side_effect=lambda kind, name=None: vm if kind=='vm' else dict(items=[])), patch.object(consumer.subprocess, 'run'):
            consumer.stop_and_wait('vm', 'vm-uid', Path(tmp), vmi, pod)
            evidence = json.loads((Path(tmp)/'shutdown-result.json').read_text())
            self.assertTrue(evidence['vmiRemoved'])
            self.assertTrue(evidence['launcherRemoved'])

    def test_replacements_never_pass(self):
        for target in ('vm', 'vmi', 'pods'):
            with self.subTest(target=target), tempfile.TemporaryDirectory() as tmp:
                vm, vmi, pod = self.objects()
                def get(kind, name=None):
                    obj = copy.deepcopy(dict(vm=vm, vmi=vmi, pods=pod)[kind])
                    if kind == target: obj['metadata']['uid'] = 'replacement'
                    return obj if kind == 'vm' else dict(items=[obj])
                with patch.object(consumer, 'get', side_effect=get), patch.object(consumer.subprocess, 'run') as run:
                    with self.assertRaisesRegex(ValueError, 'replaced'):
                        consumer.stop_and_wait('vm', 'vm-uid', Path(tmp), vmi, pod)
                    self.assertFalse((Path(tmp)/'shutdown-result.json').exists())
                    if target == 'vm': run.assert_not_called()

    def test_timeout_retains_last_observation(self):
        vm, vmi, pod = self.objects()
        # A stale observed generation must not establish shutdown.
        vm['status']['printableStatus'] = 'Stopped'
        def get(kind, name=None):
            return vm if kind == 'vm' else dict(items=[vmi if kind == 'vmi' else pod])
        with tempfile.TemporaryDirectory() as tmp, patch.object(consumer, 'get', side_effect=get), patch.object(consumer.time, 'monotonic', side_effect=[0, 0, 2]), patch.object(consumer.time, 'sleep'), patch.object(consumer.subprocess, 'run'):
            with self.assertRaisesRegex(TimeoutError, 'shutdown deadline'):
                consumer.stop_and_wait('vm', 'vm-uid', Path(tmp), vmi, pod, seconds=1)
            self.assertTrue((Path(tmp)/'shutdown-last.json').exists())
            self.assertFalse((Path(tmp)/'shutdown-result.json').exists())


class AcceptanceGuardTests(unittest.TestCase):
    def test_reused_evidence_or_missing_values_prevents_remote_calls(self):
        for missing_values in (False, True):
            with self.subTest(missing_values=missing_values), tempfile.TemporaryDirectory() as tmp:
                root = Path(tmp)
                values = root/'values'; values.write_text('{}')
                evidence = root/'evidence'; evidence.mkdir()
                marker = root/'remote-called'
                for name in ('helm', 'python3', 'oc'):
                    stub = root/name
                    stub.write_text('#!/bin/sh\ntouch "'+str(marker)+'"\nexit 0\n')
                    stub.chmod(0o755)
                env = dict(os.environ, PATH=str(root)+':'+os.environ['PATH'], BOOTC_STORY14_VALUES=str(values if not missing_values else root/'missing'), BOOTC_STORY14_REQUEST='fresh', BOOTC_STORY14_EVIDENCE=str(evidence))
                result = subprocess.run(['bash', str(ROOT/'test/prototype/story14/run.sh')], env=env, capture_output=True, timeout=5)
                self.assertNotEqual(result.returncode, 0)
                self.assertFalse(marker.exists())

    def test_log_timeout_preserves_primary_population_exception(self):
        pvc = dict(metadata=dict(uid='request-uid'))
        cm = dict(metadata=dict(labels={observe.PREFIX+'request-uid':'request-uid', observe.PREFIX+'component':'request-state'}), data={'request.json':json.dumps(dict(phase='failed',reason='ConversionFailed'))})
        def get(kind, namespace, name=None):
            if kind == 'pvc': return pvc
            if kind == 'configmaps': return dict(items=[cm])
            return dict(items=[])
        with tempfile.TemporaryDirectory() as tmp, patch.object(observe, 'get', side_effect=get), patch.object(observe.subprocess, 'run', side_effect=subprocess.TimeoutExpired('private command',30)), patch('sys.argv', ['observe','--name','claim','--evidence-dir',str(Path(tmp)/'evidence')]):
            with self.assertRaisesRegex(ValueError, 'population failed: ConversionFailed'):
                observe.main()
            note = (Path(tmp)/'evidence/diagnostic-failure.txt').read_text()
            self.assertLess(len(note), 100)
            self.assertNotIn('private', note)


if __name__ == '__main__': unittest.main()
