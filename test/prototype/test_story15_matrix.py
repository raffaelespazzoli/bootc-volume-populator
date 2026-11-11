import importlib.util
import tempfile
import copy
import json
import unittest
from pathlib import Path
from unittest.mock import patch

spec = importlib.util.spec_from_file_location('story15_matrix', Path(__file__).parent/'story15/matrix.py')
matrix = importlib.util.module_from_spec(spec)
spec.loader.exec_module(matrix)


class MatrixTests(unittest.TestCase):
    def test_derivatives_preserve_backend_and_never_modify_shared_class(self):
        source = dict(apiVersion='storage.k8s.io/v1', kind='StorageClass', metadata=dict(name='ontap-san', uid='shared'), provisioner='csi.trident.netapp.io', parameters=dict(backendType='ontap-san'), volumeBindingMode='Immediate', allowVolumeExpansion=True)
        created = []
        with patch.object(matrix, 'get', return_value=source), patch.object(matrix, 'create', side_effect=lambda obj, _: created.append(obj)):
            matrix.prepare_classes('story15-test', Path('/tmp'))
        self.assertEqual(source['volumeBindingMode'], 'Immediate')
        self.assertEqual(len(created), 2)
        for obj in created:
            self.assertEqual(obj['volumeBindingMode'], 'WaitForFirstConsumer')
            self.assertNotIn('uid', obj['metadata'])
            self.assertEqual(obj['parameters'], source['parameters'])

    def test_placement_consumer_does_not_write_or_receive_token(self):
        for mode in ('Block', 'Filesystem'):
            with patch.object(matrix, 'create', side_effect=lambda obj, _: obj):
                pod = matrix.placement('story15-test', mode, 'pinned', Path('/tmp'))
            spec = pod['spec']
            self.assertFalse(spec['automountServiceAccountToken'])
            self.assertTrue(spec['volumes'][0]['persistentVolumeClaim']['readOnly'])
            self.assertEqual(spec['containers'][0]['command'][-1], 'import time; time.sleep(4500)')
            self.assertNotIn('nodeName', spec)

    def test_replaced_placement_is_never_deleted(self):
        with tempfile.TemporaryDirectory() as directory, patch.object(matrix, 'get', return_value=dict(metadata=dict(uid='new'))), patch.object(matrix.subprocess, 'run') as run:
            with self.assertRaises(ValueError):
                matrix.stop_placement(dict(metadata=dict(name='p', uid='old')), Path(directory))
            run.assert_not_called()

    def test_negative_audit_catches_unrecorded_worker(self):
        record = dict(request=dict(uid='request'), phase='failed', reason='InsufficientCapacity', cycle=dict(attemptsStarted=1))
        record['attempt'] = dict(vm=dict(invocation=dict(storage=dict(version=1, failure=dict(reason='InsufficientCapacity')))))
        orphan = dict(kind='VirtualMachine', metadata=dict(name='worker', uid='worker-uid', labels={matrix.PREFIX+'request-uid':'request'}))
        with tempfile.TemporaryDirectory() as directory, patch.object(matrix, 'secret_metadata', return_value=[]), patch.object(matrix, 'get', side_effect=lambda kind: dict(items=[orphan] if kind == 'vm' else [])):
            with self.assertRaisesRegex(ValueError, 'launched worker'):
                matrix.audit_rejection(record, Path(directory))

    def test_negative_failure_restores_and_retains_both_outcomes(self):
        for restoration_fails in (False, True):
            values = dict(worker=dict(candidate=dict(enabled=True, scratchBytes=40)))
            calls = []
            def deploy(label):
                calls.append(copy.deepcopy(values))
                if restoration_fails:
                    raise TimeoutError()
            with tempfile.TemporaryDirectory() as directory:
                with self.assertRaisesRegex(ValueError, 'original'):
                    with matrix.restore_candidate(values, deploy, Path(directory)):
                        values['worker']['candidate']['enabled'] = False
                        raise ValueError('original')
                outcome = json.loads((Path(directory)/'negative-restoration.json').read_text())
                self.assertEqual(calls[0]['worker']['candidate']['enabled'], True)
                self.assertEqual(outcome['original'], dict(passed=False, errorType='ValueError'))
                self.assertEqual(outcome['restoration']['passed'], not restoration_fails)

    def test_secret_absence_query_is_scoped_and_metadata_only(self):
        with patch.object(matrix.subprocess, 'check_output', return_value=b'ns\tcopy\tuid\n') as run:
            self.assertEqual(matrix.secret_metadata('request'), [dict(namespace='ns', name='copy', uid='uid')])
        args, kwargs = run.call_args
        command = args[0]
        self.assertIn(matrix.PREFIX+'request-uid=request', command)
        self.assertIn(matrix.SYSTEM, command)
        self.assertNotIn('\n', command[-1])
        self.assertIn(r'{"\n"}', command[-1])
        self.assertNotIn('.data', command[-1])
        self.assertNotIn('.stringData', command[-1])
        self.assertEqual(kwargs['timeout'], 30)

    def test_negative_audit_catches_orphan_secrets(self):
        record = dict(request=dict(uid='request'), reason='InsufficientCapacity',
                      attempt=dict(vm=dict(invocation=dict(storage=dict(failure=dict(reason='InsufficientCapacity'))))))
        for name in ('credential-copy', 'payload'):
            with tempfile.TemporaryDirectory() as directory, patch.object(matrix, 'secret_metadata', return_value=[dict(name=name, namespace=matrix.SYSTEM, uid='orphan')]):
                with self.assertRaisesRegex(ValueError, 'scoped Secrets'):
                    matrix.audit_rejection(record, Path(directory))
                self.assertNotIn('data', (Path(directory)/'negative-secret-metadata.json').read_text())

class AuditTests(unittest.TestCase):
    def setUp(self):
        spec = importlib.util.spec_from_file_location('story15_audit', Path(__file__).parent/'story15/audit.py')
        self.audit = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(self.audit)

    def test_placement_identity_substitutions(self):
        ids = {k: dict(namespace='ns', name=k, uid=k) for k in ('scratch', 'verifier', 'launcher', 'pvc')}
        record = dict(request=ids['pvc'], attempt=dict(scratch=ids['scratch'], vm=dict(verifier=ids['verifier'], launchers=[ids['launcher']])))
        objects = {k+'.json': dict(metadata=copy.deepcopy(v)) for k,v in ids.items()}
        self.audit.check_placement_identities(record, objects.__getitem__)
        for key in objects:
            for field in ('namespace', 'name', 'uid'):
                changed = copy.deepcopy(objects)
                changed[key]['metadata'][field] = 'stale'
                with self.assertRaises(ValueError):
                    self.audit.check_placement_identities(record, changed.__getitem__)

    def test_consumer_removed_and_terminal_and_unsafe(self):
        def obj(name):
            return dict(metadata=dict(namespace='ns', name=name, uid=name))
        vm,vmi,launcher = [obj(k) for k in ('vm','vmi','launcher')]
        vm.update(spec=dict(runStrategy='Halted'), status=dict(printableStatus='Stopped', observedGeneration=2))
        vm['metadata']['generation'] = 2
        vmi['metadata']['ownerReferences'] = [dict(uid='vm')]
        launcher['metadata']['labels'] = {'kubevirt.io/created-by':'vmi'}
        boot = dict(vmUid='vm',vmiUid='vmi')
        originals = {'consumer/created.json':vm,'consumer/vmi.json':vmi,'consumer/launcher.json':launcher}
        for removed in (True, False):
            shutdown = copy.deepcopy(dict(vm=vm,vmi=vmi,launcher=launcher,vmiRemoved=removed,launcherRemoved=removed))
            for key in ('vmi','launcher'):
                shutdown[key]['status'] = dict(phase='Succeeded' if not removed else 'Running')
            self.audit.check_cessation(boot,shutdown,originals.__getitem__)
            for fault in ('uid','generation','running','owner'):
                bad = copy.deepcopy(shutdown)
                if fault == 'uid': bad['launcher']['metadata']['uid'] = 'replacement'
                if fault == 'generation': bad['vm']['status']['observedGeneration'] = 1
                if fault == 'running':
                    bad['vmiRemoved'] = False
                    bad['vmi']['status']['phase'] = 'Running'
                if fault == 'owner': bad['vmi']['metadata']['ownerReferences'] = []
                with self.assertRaises(ValueError):
                    self.audit.check_cessation(boot,bad,originals.__getitem__)


class DynamicNegativeAudit(unittest.TestCase):
    def test_guest_capacity_rejection_requires_positive_prebuild_markers(self):
        record=dict(request=dict(namespace='tenant',name='claim',uid='request'),phase='failed',reason='InsufficientCapacity',attempt=dict(vm=dict(writersStoppedAt='now',invocationId='invocation',verifier=dict(uid='verifier'))))
        result=dict(schemaVersion=3,invocationId='invocation',outcome='failed',category='InsufficientCapacity',bytes=0)
        verifier={'metadata': {'uid':'verifier'}, 'status': {'containerStatuses':[{'state':{'terminated':{'message':json.dumps(result)}}}]}}
        claim=dict(metadata=dict(uid='request'),spec={},status=dict(phase='Pending'))
        with tempfile.TemporaryDirectory() as directory, patch.object(matrix,'get',return_value=claim):
            directory=Path(directory);(directory/'verifier.json').write_text(json.dumps(verifier))
            for markers,valid in [('bootc-converter stage=planning\nbootc-converter stage=capacity-rejected\n',True),('',False),('bootc-converter stage=capacity-rejected\n',False),('bootc-converter stage=planning\nbootc-converter stage=capacity-rejected\nbootc-converter stage=build-started\n',False)]:
                (directory/'measurements.txt').write_text(markers)
                if valid:matrix.audit_guest_rejection(record,directory)
                else:
                    with self.assertRaises(ValueError):matrix.audit_guest_rejection(record,directory)

    def test_adoption_uses_current_disable_flag(self):
        source=(Path(__file__).parent/'story15/adopt.py').read_text()
        self.assertIn("changed['worker']['candidate']['enabled'] = False",source)
        self.assertIn('--candidate-enabled=false',source)
        self.assertNotIn('candidate-source-digest',source)


class ReadOnlyRetries(unittest.TestCase):
    def test_transient_timeout_and_command_failure_recover_same_read(self):
        failures=[matrix.subprocess.TimeoutExpired('oc',30),matrix.subprocess.CalledProcessError(1,'oc')]
        with patch.object(matrix.subprocess,'check_output',side_effect=failures+[b'{"metadata":{"uid":"same"}}']) as read, patch.object(matrix.time,'sleep') as sleep:
            self.assertEqual(matrix.get('vm','worker','control')['metadata']['uid'],'same')
        self.assertEqual(read.call_count,3)
        self.assertEqual(sleep.call_count,2)
        self.assertTrue(all(call==read.call_args_list[0] for call in read.call_args_list))
        self.assertEqual(read.call_args.args[0],matrix.BASE+['-n','control','get','vm','worker','-o','json'])
        self.assertEqual(read.call_args.kwargs,dict(timeout=30))

    def test_persistent_read_failure_stops_after_three_attempts(self):
        for failure in [matrix.subprocess.TimeoutExpired('oc',30),matrix.subprocess.CalledProcessError(1,'oc')]:
            with self.subTest(error=type(failure).__name__), patch.object(matrix.subprocess,'check_output',side_effect=failure) as read, patch.object(matrix.time,'sleep') as sleep:
                with self.assertRaises(type(failure)):matrix.get('pods')
                self.assertEqual(read.call_count,3);self.assertEqual(sleep.call_count,2)

    def test_invalid_json_is_not_retried(self):
        with patch.object(matrix.subprocess,'check_output',return_value=b'invalid') as read, patch.object(matrix.time,'sleep') as sleep:
            with self.assertRaises(json.JSONDecodeError):matrix.get('vm')
            read.assert_called_once();sleep.assert_not_called()

    def test_create_failure_is_not_retried(self):
        failure=matrix.subprocess.TimeoutExpired('oc',30)
        with patch.object(matrix.subprocess,'run',side_effect=failure) as create, patch.object(matrix.time,'sleep') as sleep:
            with self.assertRaises(matrix.subprocess.TimeoutExpired):matrix.create(dict(kind='VirtualMachine'),Path('/tmp'))
            create.assert_called_once();sleep.assert_not_called()
