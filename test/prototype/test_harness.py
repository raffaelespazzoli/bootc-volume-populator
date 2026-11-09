import argparse
import copy
import importlib.util
from pathlib import Path
import tempfile
import struct
import zlib
import tomllib
import unittest
from unittest import mock

ROOT = Path(__file__).resolve().parents[2]
def module(name, path):
    spec = importlib.util.spec_from_file_location(name, ROOT / path)
    obj = importlib.util.module_from_spec(spec); spec.loader.exec_module(obj)
    return obj
h = module('harness', 'hack/prototype/harness.py')
v = module('verify', 'hack/prototype/verify-disk.py')

class Harness(unittest.TestCase):
    def setUp(self):
        self.a = argparse.Namespace(context='etl7', source='quay.io/raffaelespazzoli/bootc-volume-upload-test@sha256:' + 'a'*64,
            worker='quay.io/raffaelespazzoli/bootc-volume-upload-worker@sha256:' + 'b'*64,
            mcs='s0:c1,c2', timeout=30, run_id='c6720148-e5cf-4cab-9760-14aab6c186d4')

    def test_cpu_limit_removed_only_from_converter(self):
        worker = h.manifests(self.a)[-1]
        resources = worker['spec']['containers'][0]['resources']
        self.assertEqual(resources['requests'], {'cpu': '2', 'memory': '8Gi'})
        self.assertEqual(resources['limits'], {'memory': '16Gi'})
        verifier = h.verifier_manifest(worker)
        self.assertEqual(verifier['spec']['containers'][0]['resources']['limits'], {'cpu': '4', 'memory': '16Gi'})
        self.assertNotIn('cpu', resources['limits'])

    def test_diagnostics_capture_all_lines_with_byte_bound(self):
        worker = h.manifests(self.a)[-1]
        worker['status'] = {'phase': 'Failed'}
        with tempfile.TemporaryDirectory() as tmp, \
             mock.patch.object(h, 'wait_terminal', return_value=worker), \
             mock.patch.object(h, 'kubectl', side_effect=[worker, {'items': []}]), \
             mock.patch.object(h, 'command', return_value='debug lines') as command:
            h.observe(self.a, Path(tmp), worker['metadata']['name'])
            args = command.call_args.args[0]
            self.assertIn('--tail=-1', args)
            self.assertIn('--limit-bytes=1048576', args)
            self.assertEqual((Path(tmp) / (worker['metadata']['name'] + '.log')).read_text(), 'debug lines')

    def test_podman_temporary_paths_stay_on_scratch(self):
        conf = tomllib.loads((ROOT / 'hack/prototype/containers.conf').read_text())
        self.assertEqual(set(conf), {'containers', 'engine'})
        self.assertEqual(conf['containers']['cgroups'], 'disabled')
        self.assertEqual(conf['containers']['netns'], 'none')
        self.assertEqual(conf['engine']['cgroup_manager'], 'cgroupfs')
        pod = h.manifests(self.a)[-1]
        scratch_mounts = [Path(m['mountPath']) for m in pod['spec']['containers'][0]['volumeMounts'] if m['name'] == 'scratch']
        for path in [conf['engine']['tmp_dir'], conf['engine']['image_copy_tmp_dir']]:
            self.assertTrue(Path(path).is_absolute())
            self.assertTrue(any(Path(path).is_relative_to(mount) for mount in scratch_mounts))
            self.assertFalse(Path(path).is_relative_to('/output'))

    def test_inputs_fail_closed(self):
        for key, value in [('context', 'kind'), ('source', ''), ('worker', 'quay.io/example:latest'), ('timeout', 0), ('run_id', 'not-a-uuid')]:
            args = copy.deepcopy(self.a); setattr(args, key, value)
            with self.subTest(key=key), self.assertRaises(ValueError): h.validate(args)

    def test_unsafe_admission(self):
        mutations = [lambda p: p['spec'].update(hostPID=True),
            lambda p: p['spec'].update(automountServiceAccountToken=True),
            lambda p: p['spec']['securityContext'].update(runAsUser=0),
            lambda p: p['spec']['containers'][0]['securityContext'].update(privileged=True),
            lambda p: p['spec']['containers'][0]['securityContext'].update(capabilities={'add':['SYS_ADMIN']}),
            lambda p: p['spec']['volumes'].append({'name':'host','hostPath':{'path':'/'}})]
        for mutation in mutations:
            pod=h.manifests(self.a)[-1]; mutation(pod)
            with self.assertRaises(ValueError): h.security(pod)

    def test_container_cannot_override_nonroot(self):
        pod = h.manifests(self.a)[-1]
        self.assertNotIn('runAsUser', pod['spec']['containers'][0]['securityContext'])
        pod['spec']['containers'][0]['securityContext']['runAsNonRoot'] = False
        with self.assertRaisesRegex(ValueError, 'container security override'):
            h.security(pod)

    def test_approved_profile_and_admission_tampering(self):
        expected = h.manifests(self.a)[-1]
        actual = copy.deepcopy(expected)
        actual['metadata']['annotations']['openshift.io/scc'] = expected['metadata']['name']
        h.admitted_matches(actual, expected)
        mutations = [
            lambda p: p['spec'].update(hostUsers=True),
            lambda p: p['spec']['securityContext'].update(supplementalGroups=[0]),
            lambda p: p['spec']['securityContext']['seLinuxOptions'].update(level='s0:c3,c4'),
            lambda p: p['spec']['containers'][0]['securityContext'].update(seLinuxOptions={'type': 'spc_t', 'level': 's0'}),
            lambda p: p['spec']['containers'][0]['securityContext'].update(runAsGroup=0),
            lambda p: p['spec']['containers'][0]['securityContext'].update(procMount='Default'),
            lambda p: p['spec']['containers'][0]['securityContext'].update(seccompProfile={'type': 'RuntimeDefault'}),
            lambda p: p['spec']['containers'][0]['securityContext'].update(appArmorProfile={'type': 'Unconfined'}),
            lambda p: p['spec']['containers'][0].update(args=['injected']),
            lambda p: p['spec']['containers'][0]['volumeMounts'][0].update(mountPropagation='Bidirectional'),
            lambda p: p['metadata']['annotations'].update({'openshift.io/scc': 'privileged'}),
        ]
        for mutation in mutations:
            changed = copy.deepcopy(actual); mutation(changed)
            with self.subTest(mutation=mutation), self.assertRaises(ValueError):
                h.admitted_matches(changed, expected)

    def test_namespace_allocation_required(self):
        self.assertEqual(h.namespace_mcs({'metadata': {'annotations': {'openshift.io/sa.scc.mcs': 's0:c4,c6'}}}), 's0:c4,c6')
        for value in ['', 's0', 's0:c1,c2 system_u', 's0:c1']:
            with self.assertRaises(ValueError):
                h.namespace_mcs({'metadata': {'annotations': {'openshift.io/sa.scc.mcs': value}}})

    def test_security_resource_inventory_rejects_changes(self):
        objects = h.manifests(self.a)
        self.assertEqual(len(objects), 11)
        for expected in objects[:8]:
            actual = copy.deepcopy(expected); actual['metadata']['uid'] = 'original'
            h.owned(actual, expected, 'original')
            with self.assertRaises(ValueError): h.owned(actual, expected, 'replacement')
            kind = actual['kind']
            if kind == 'SecurityContextConstraints': actual['allowedCapabilities'].append('SYS_ADMIN')
            elif kind == 'Role': actual['rules'][0]['resourceNames'] = ['other-scc']
            elif kind == 'RoleBinding': actual['subjects'][0]['name'] = 'other-account'
            else: actual['automountServiceAccountToken'] = True
            with self.assertRaises(ValueError): h.owned(actual, expected, 'original')

    def test_resume_rejects_changed_converter_before_accept_or_reset(self):
        objects = h.manifests(self.a)
        mutations = [
            lambda p: p['spec']['containers'][0].update(command=['/bin/true']),
            lambda p: p['spec']['containers'][0]['securityContext'].update(runAsUser=0),
        ]
        for mode in ['verify', 'reset-check']:
            for mutation in mutations:
                with self.subTest(mode=mode, mutation=mutation), tempfile.TemporaryDirectory() as tmp:
                    inventory = [{'expected': obj, 'uid': str(i)} for i, obj in enumerate(objects)]
                    h.save(Path(tmp), 'inventory.json', inventory)
                    actuals = {}
                    for item in inventory:
                        obj = copy.deepcopy(item['expected'])
                        obj['metadata']['uid'] = item['uid']
                        actuals[(obj['kind'].lower(), obj['metadata']['name'])] = obj
                    pod = actuals[('pod', objects[-1]['metadata']['name'])]
                    pod['metadata']['annotations']['openshift.io/scc'] = pod['metadata']['name']
                    pod['status'] = {'phase': 'Succeeded' if mode == 'verify' else 'Failed'}
                    mutation(pod)

                    def get(_args, *words, **kwargs):
                        self.assertEqual(words[0] if words[0] != '-n' else words[2], 'get')
                        if 'namespace' in words:
                            return {'metadata': {'annotations': {'openshift.io/sa.scc.mcs': self.a.mcs}}}
                        offset = words.index('get')
                        if words[offset + 1] == 'pods':
                            return {'items': []}
                        return actuals[(words[offset + 1].lower(), words[offset + 2])]

                    argv = ['harness.py', mode, '--context', self.a.context, '--source', self.a.source,
                            '--worker', self.a.worker, '--run-id', self.a.run_id,
                            '--timeout', str(self.a.timeout), '--evidence', tmp]
                    with mock.patch.object(h.sys, 'argv', argv), mock.patch.object(h, 'kubectl', side_effect=get), \
                         mock.patch.object(h, 'accepted') as accept, mock.patch.object(h, 'reset_guard') as reset:
                        with self.assertRaises(ValueError):
                            h.main()
                        accept.assert_not_called()
                        reset.assert_not_called()

    def test_verifier_has_no_converter_exceptions(self):
        verify = h.verifier_manifest(h.manifests(self.a)[-1])
        h.security(verify, converter=False)
        self.assertEqual(verify['spec']['securityContext']['seLinuxOptions']['type'], 'container_t')
        self.assertEqual(verify['spec']['containers'][0]['volumeMounts'], [{'name': 'output', 'mountPath': '/output', 'readOnly': True}])
        verify['metadata']['annotations']['openshift.io/scc'] = verify['metadata']['name']
        h.admitted_matches(verify, verify, converter=False)
        verify['spec']['containers'][0]['securityContext']['allowPrivilegeEscalation'] = True
        with self.assertRaises(ValueError): h.security(verify, converter=False)

    def test_timeout_never_accepts_running(self):
        ticks=iter([0,0,1,2,3,4])
        with self.assertRaises(TimeoutError):
            h.wait_terminal(lambda: {'status': {'phase': 'Running'}}, 2, sleep=lambda _: None, clock=lambda: next(ticks))

    def test_terminal_failure_rejects_success_text(self):
        with self.assertRaises(ValueError): h.accepted({'status': {'phase':'Failed'}})
        with self.assertRaises(ValueError): h.accepted({'status': {'phase':'Succeeded','containerStatuses':[]}})

    def test_duplicate_result_key_is_rejected(self):
        message = '{"schemaVersion":1,"outcome":"failed","outcome":"succeeded","stage":"verifying","category":"Success"}'
        pod = {'status': {'phase': 'Succeeded', 'containerStatuses': [{'state': {'terminated': {'exitCode': 0, 'message': message}}}]}}
        with self.assertRaises(ValueError): h.accepted(pod)

    def test_partial_disk_not_evidence(self):
        with tempfile.TemporaryDirectory() as tmp:
            with self.assertRaises(ValueError): v.inspect(tmp)
            (Path(tmp)/'disk.raw').write_bytes(bytes(1048576))
            with self.assertRaises(ValueError): v.inspect(tmp)

    def test_gpt_integrity_and_partial_table(self):
        with tempfile.TemporaryDirectory() as tmp:
            data = bytearray(2 * 1024 * 1024)
            sectors = len(data) // 512
            data[510:512] = b'\x55\xaa'
            data[450] = 0xEE
            struct.pack_into('<II', data, 454, 1, sectors - 1)
            entries = bytearray(128 * 128)
            for offset, start, end in [(0, 34, 100), (128, 101, sectors - 34)]:
                entries[offset:offset + 16] = bytes([1]) * 16
                struct.pack_into('<QQ', entries, offset + 32, start, end)
            hdr = bytearray(512); hdr[:8] = b'EFI PART'
            struct.pack_into('<I', hdr, 12, 92)
            struct.pack_into('<QQQQ', hdr, 24, 1, sectors - 1, 34, sectors - 34)
            struct.pack_into('<QIII', hdr, 72, 2, 128, 128, zlib.crc32(entries))
            struct.pack_into('<I', hdr, 16, zlib.crc32(hdr[:92]))
            data[512:1024] = hdr; data[1024:1024 + len(entries)] = entries
            backup = bytearray(hdr)
            struct.pack_into('<QQ', backup, 24, sectors - 1, 1)
            struct.pack_into('<Q', backup, 72, sectors - 33)
            struct.pack_into('<I', backup, 16, 0)
            struct.pack_into('<I', backup, 16, zlib.crc32(backup[:92]))
            data[-512:] = backup
            data[-33 * 512:-512] = entries
            disk = Path(tmp) / 'disk.raw'; disk.write_bytes(data)
            self.assertEqual(v.inspect(tmp)['bytes'], len(data))
            data[1024] ^= 1; disk.write_bytes(data)
            with self.assertRaises(ValueError): v.inspect(tmp)

    def test_uid_and_claim_spec_guard(self):
        expected=next(o for o in h.manifests(self.a) if o['kind'] == 'PersistentVolumeClaim'); actual=copy.deepcopy(expected); actual['metadata']['uid']='first'
        h.owned(actual, expected, 'first')
        with self.assertRaises(ValueError): h.owned(actual, expected, 'other')
        actual['spec']['storageClassName']='unrelated'
        with self.assertRaises(ValueError): h.owned(actual, expected, 'first')

    def test_reset_rejects_completed_and_concurrent_writer(self):
        failed = {'status': {'phase': 'Failed'}}
        active = {'status': {'phase': 'Running'}, 'spec': {'volumes': [{'persistentVolumeClaim': {'claimName': 'output'}}]}}
        h.reset_guard(failed, [], {'output'})
        with self.assertRaises(ValueError): h.reset_guard(failed, [active], {'output'})
        with self.assertRaises(ValueError): h.reset_guard({'status': {'phase':'Succeeded'}}, [], {'output'})
        with self.assertRaises(ValueError): h.reset_guard({'status': {}}, [], {'output'})

    def test_claims_are_distinct_per_run(self):
        first=h.manifests(self.a); self.a.run_id='dfc72b7e-4211-4477-8a1b-08acdd4b05c3'; second=h.manifests(self.a)
        self.assertTrue(set(o['metadata']['name'] for o in first).isdisjoint(o['metadata']['name'] for o in second))
        claims = [o for o in first if o['kind'] == 'PersistentVolumeClaim']
        self.assertNotEqual(claims[0]['metadata']['name'], claims[1]['metadata']['name'])

if __name__ == '__main__': unittest.main()
