#!/usr/bin/env python3
"""Host-only regression tests. These never connect to a cluster or write a disk."""
import argparse
import base64
import copy
import importlib.util
import json
from pathlib import Path
import unittest
from unittest import mock
import tempfile
import yaml

ROOT = Path(__file__).resolve().parents[2]
def load(name, filename):
    spec = importlib.util.spec_from_file_location(name, ROOT / filename)
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module
h = load('vm_experiment', 'hack/prototype/vm/experiment.py')
g = load('disk_guard', 'hack/prototype/vm/disk-guard.py')
production_guard = load('production_disk_guard', 'internal/worker/payload/disk_guard.py')

class Safety(unittest.TestCase):
    def setUp(self):
        self.args = argparse.Namespace(context='etl7', run_id='12345678-1234-1234-1234-123456789abc',
            source='quay.io/raffaelespazzoli/bootc-volume-upload-test@sha256:' + 'a'*64,
            worker='quay.io/raffaelespazzoli/bootc-volume-upload-worker@sha256:' + 'b'*64, build_seconds=3600)
        self.disk = dict(path='/dev/vdb', type='disk', size=42949672960, serial='scratch-12345678',
                         ro=False, mountpoints=[None], fstype=None)
        self.result = dict(schemaVersion=1, runId=self.args.run_id, source=self.args.source, worker=self.args.worker,
                           exitCode=0, bytes=1048576, sha256='c'*64)
    def select(self, disks, guard=g):
        return guard.select(dict(blockdevices=disks), 'scratch-12345678', 42949672960)
    def test_fresh_disk(self):
        for guard in (g, production_guard):
            with self.subTest(guard=guard.__name__):
                self.assertEqual(self.select([self.disk], guard), '/dev/vdb')
    def test_disk_refusals(self):
        for guard in (g, production_guard):
            for changes in [dict(children=[dict(mountpoints=['/'])]), dict(mountpoints=['/']), dict(fstype='xfs'),
                            dict(ro=True), dict(type='part'), dict(size=1), dict(path='/dev/sda'),
                            dict(path='/dev/vdb1'), dict(serial='root'), dict(path='/dev/vd../sda')]:
                with self.subTest(guard=guard.__name__, changes=changes), self.assertRaises(ValueError):
                    self.select([dict(self.disk, **changes)], guard)
    def test_missing_and_duplicate(self):
        for guard in (g, production_guard):
            for disks in [[], [self.disk, self.disk], [self.disk, dict(children=[self.disk])]]:
                with self.subTest(guard=guard.__name__, disks=disks), self.assertRaises(ValueError):
                    self.select(disks, guard)
    def test_pins_context_and_bounds(self):
        for attr, value in [('context','other'), ('source','fedora:44'), ('worker','quay.io/other@sha256:'+'a'*64),
                            ('run_id','not-a-uuid'), ('build_seconds',0)]:
            args = copy.copy(self.args); setattr(args, attr, value)
            with self.assertRaises(ValueError): h.manifests(args)
    def test_render(self):
        objects = h.manifests(self.args)
        self.assertEqual(len(objects),4)
        for pvc in objects[:2]:
            self.assertEqual(pvc['spec']['volumeMode'],'Block')
            self.assertEqual(pvc['spec']['storageClassName'],'ontap-san')
        vm = objects[-1]; spec = vm['spec']['template']['spec']
        self.assertEqual(vm['spec']['runStrategy'],'Once')
        self.assertNotIn('cpu', spec['domain']['resources']['limits'])
        self.assertEqual(spec['domain']['cpu']['cores'],4)
        self.assertTrue(spec['domain']['devices']['logSerialConsole'])
        self.assertEqual(spec['volumes'][0]['containerDisk']['image'], h.GUEST)
        self.assertFalse(any('hostDisk' in v or 'serviceAccount' in v for v in spec['volumes']))
        self.assertEqual(spec['volumes'][1]['cloudInitNoCloud']['secretRef']['name'], objects[2]['metadata']['name'])
        self.assertTrue(objects[2]['immutable'])
        userdata = base64.b64decode(objects[2]['data']['userdata']).decode()
        self.assertIn('podman-5:5.8.9-1.fc44.x86_64', userdata)
        self.assertIn('guest-supervisor.sh', userdata)
    def test_guest_service_lifecycle(self):
        objects = h.manifests(self.args)
        cloud = yaml.safe_load(base64.b64decode(objects[2]['data']['userdata']))
        self.assertEqual(cloud['bootcmd'], [['systemctl', 'mask', '--now', 'serial-getty@ttyS0.service']])
        self.assertNotIn('power_state', cloud)
        self.assertEqual(cloud['runcmd'][-1], ['systemctl', 'start', '--no-block', 'bootc-converter.service'])
        files = {f['path']: f['content'] for f in cloud['write_files']}
        unit = files['/etc/systemd/system/bootc-converter.service']
        self.assertIn('RuntimeMaxSec=3690', unit)
        self.assertIn('ExecStopPost=/usr/bin/systemctl --no-block poweroff', unit)
        self.assertIn('StandardInput=null', unit)
        self.assertIn('StandardOutput=append:/dev/ttyS0', unit)
        self.assertIn('TTYReset=no', unit)
        self.assertIn('Environment=TERM=dumb', unit)
        for script in ('guest-supervisor.sh', 'guest-convert.sh'):
            self.assertNotIn('exec >/dev/ttyS0', files['/usr/local/bin/' + script])
        self.assertIn('timeout --signal=TERM --kill-after=30', files['/usr/local/bin/guest-supervisor.sh'])
    def test_admission_change(self):
        vm = h.manifests(self.args)[-1]
        admitted = copy.deepcopy(vm)
        admitted['spec']['template']['spec']['domain']['resources']['limits']['cpu']='4'
        with self.assertRaises(ValueError): h.validate_vm_security(admitted)
        admitted['spec']['runStrategy']='Always'
        self.assertFalse(h.contains(admitted['spec'], vm['spec']))
    def test_result_valid_terminal_format(self):
        console='noise\n\x1b[0m\rBOOTC_VM_RESULT '+json.dumps(self.result)+'\r\n'
        self.assertEqual(h.result_from_console(console,self.args), self.result)
    def test_result_fedora_terminal_prefix(self):
        prefix = '\x1b[!p\x1b]104\x1b\\\x1b[?7h'
        console = prefix + 'BOOTC_VM_RESULT ' + json.dumps(self.result) + '\r\n'
        self.assertEqual(h.result_from_console(console, self.args), self.result)
        bel = '\x1b]104\x07BOOTC_VM_RESULT ' + json.dumps(self.result)
        self.assertEqual(h.result_from_console(bel, self.args), self.result)
    def test_console_window_rollover(self):
        old = 'a' * (h.LOG_LIMIT - 4096) + 'b' * 4096
        new = old[8:] + 'progress'
        self.assertEqual(len(new), h.LOG_LIMIT)
        self.assertEqual(h.console_delta(old, new), 'progress')
        self.assertEqual(h.console_delta(new, new), '')
        self.assertEqual(h.console_delta('start', 'start-more'), '-more')
        refreshed = h.console_delta(old, 'c' * 10000 + 'latest')
        self.assertIn('window refreshed', refreshed)
        self.assertTrue(refreshed.endswith('latest'))
        self.assertLess(len(refreshed), 8300)
    def test_partial_fault_marker_and_render(self):
        self.args.test_fault_after_partial_copy=True
        objects=h.manifests(self.args)
        cloud=yaml.safe_load(base64.b64decode(objects[2]['data']['userdata']))
        files={f['path']:f['content'] for f in cloud['write_files']}
        self.assertIn('TEST_FAULT_AFTER_PARTIAL_COPY=1',files['/etc/bootc-experiment.env'])
        self.args.test_fault_after_partial_copy=False
        normal=yaml.safe_load(base64.b64decode(h.manifests(self.args)[2]['data']['userdata']))
        self.assertTrue(any('TEST_FAULT_AFTER_PARTIAL_COPY=0' in f['content'] for f in normal['write_files']))
        fault=dict(schemaVersion=1,runId=self.args.run_id,source=self.args.source,worker=self.args.worker,
                   outputSerial='output-'+self.args.run_id[:8],writtenBytes=64*1024*1024,artifactBytes=10737418240,
                   sha256='a'*64,prefixSha256='b'*64)
        console='BOOTC_VM_FAULT_READY '+json.dumps(fault)
        self.assertEqual(h.fault_from_console(console,self.args),fault)
        with self.assertRaises(ValueError):h.result_from_console(console,self.args)
        for updates in [dict(runId='wrong'),dict(writtenBytes=1),dict(artifactBytes=1),dict(prefixSha256='bad')]:
            with self.assertRaises(ValueError):h.fault_from_console('BOOTC_VM_FAULT_READY '+json.dumps(dict(fault,**updates)),self.args)
    def test_writer_cessation(self):
        def workload(uid,phase,claim=None):
            return dict(metadata=dict(uid=uid),status=dict(phase=phase),
                        spec=dict(volumes=[dict(persistentVolumeClaim=dict(claimName=claim))] if claim else []))
        stopped=lambda v,p:h.writers_stopped(v,p,{'old-output','old-scratch'},'vm','vmi','pod')
        self.assertTrue(stopped([],[]))
        self.assertTrue(stopped([workload('vmi','Failed')],[workload('pod','Succeeded')]))
        self.assertFalse(stopped([workload('vmi','Running')],[]))
        self.assertFalse(stopped([],[workload('other','Pending','old-output')]))
        self.assertFalse(stopped([workload('other','Unknown','old-scratch')],[]))
        self.assertTrue(stopped([],[workload('other','Running','unrelated')]))
    def test_interruption_api_failure_never_proves_cessation(self):
        with tempfile.TemporaryDirectory() as directory:
            runner=h.Run(self.args,Path(directory))
            runner.inventory=[dict(kind='PersistentVolumeClaim',name='old-output',uid='claim')]
            with mock.patch.object(runner,'halt'), mock.patch.object(runner,'get',side_effect=RuntimeError('API unavailable')):
                with self.assertRaises(RuntimeError):runner.interrupt_partial('vm','uid','vmi','pod',{},'')
            self.assertFalse((Path(directory)/'interruption.json').exists())
    def test_fault_requires_fresh_running_workers(self):
        vm=dict(metadata=dict(uid='vm',labels={h.LABEL:self.args.run_id}),spec=dict(runStrategy='Once'))
        vmi=dict(metadata=dict(uid='vmi',ownerReferences=[dict(uid='vm')]),status=dict(phase='Running'))
        pod=dict(metadata=dict(uid='pod',labels={'kubevirt.io/created-by':'vmi'},ownerReferences=[dict(uid='vmi')]),status=dict(phase='Running'))
        with mock.patch.object(h,'fault_from_console',return_value={'ready':True}):
            h.validate_fault_running(vm,vmi,pod,'vm','vmi','pod',self.args,'')
            for obj in (vmi,pod):
                obj['status']['phase']='Succeeded'
                with self.assertRaises(ValueError):h.validate_fault_running(vm,vmi,pod,'vm','vmi','pod',self.args,'')
                obj['status']['phase']='Running'
            with self.assertRaises(ValueError):h.validate_fault_running(vm,vmi,pod,'vm','vmi','different',self.args,'')
            with self.assertRaises(ValueError):h.validate_fault_running(vm,vmi,pod,'vm','vmi','pod',self.args,'BOOTC_VM_RESULT {}')
    def test_halt_uid_precondition(self):
        runner=h.Run(self.args,Path('/unused'))
        with mock.patch.object(runner,'command') as command:
            runner.halt('owned','immutable-uid')
        patch=json.loads(command.call_args.args[-1])
        self.assertEqual(patch[0],dict(op='test',path='/metadata/uid',value='immutable-uid'))
        self.assertEqual(patch[1]['value'],'Halted')
    def test_false_success(self):
        for updates in [dict(exitCode=1),dict(bytes=0),dict(sha256=None),dict(runId='wrong'),dict(source='wrong'),dict(worker='wrong')]:
            with self.assertRaises(ValueError):
                h.result_from_console('BOOTC_VM_RESULT '+json.dumps(dict(self.result, **updates)),self.args)
        for console in ['Succeeded','', 'BOOTC_VM_RESULT '+json.dumps(self.result)+'\nBOOTC_VM_RESULT '+json.dumps(self.result)]:
            with self.assertRaises(ValueError): h.result_from_console(console,self.args)

if __name__ == '__main__': unittest.main()
