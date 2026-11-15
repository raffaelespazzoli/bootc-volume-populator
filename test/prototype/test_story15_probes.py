"""Probe safety boundaries without a target cluster."""
import importlib.util
import json
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest
from unittest.mock import patch

SPEC = importlib.util.spec_from_file_location('story15_probe', Path(__file__).parent/'story15/probe.py')
probe = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(probe)


class Probes(unittest.TestCase):
    def render(self, planning=False):
        objects = []
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            values = root/'values.json'
            pin = 'quay.io/example/image@sha256:'+'a'*64
            values.write_text(json.dumps(dict(worker=dict(applianceImage=pin,builderImage=pin),fixture=dict(image=pin))))
            def create(command, **kwargs):
                self.assertEqual(command[1:3], ['--context','etl7'])
                self.assertIn('create', command)
                obj = json.loads(kwargs['input'])
                objects.append(obj)
                return subprocess.CompletedProcess(command,0,json.dumps(obj).encode(),b'')
            argv = ['probe.py','--name','story15-probe-unit','--values',str(values),'--evidence',str(root/'evidence')]
            if planning:
                argv.append('--planning')
            with patch.object(sys,'argv',argv), patch.object(probe.subprocess,'run',side_effect=create):
                probe.main()
        return objects

    def test_mapping_is_scoped_and_has_no_credentials(self):
        objects = self.render()
        self.assertEqual([x['kind'] for x in objects],['PersistentVolumeClaim','Secret','VirtualMachine'])
        self.assertEqual(objects[0]['spec']['storageClassName'],'ontap-nas')
        spec = objects[-1]['spec']['template']['spec']
        self.assertFalse(spec['domain']['devices']['autoattachPodInterface'])
        self.assertFalse(any('secret' in x or 'serviceAccount' in x or 'hostDisk' in x for x in spec['volumes']))

    def test_planning_preserves_isolation_and_deadline(self):
        objects = self.render(True)
        self.assertEqual(objects[0]['spec']['resources']['requests']['storage'],'40Gi')
        self.assertEqual(objects[1]['spec']['resources']['requests']['storage'],'20Gi')
        self.assertTrue(all(x['spec']['storageClassName']=='ontap-san' and x['spec']['volumeMode']=='Block' for x in objects[:2]))
        spec = objects[-1]['spec']['template']['spec']
        self.assertEqual(spec['domain']['memory']['guest'],'8Gi')
        self.assertEqual(spec['domain']['cpu']['cores'],4)
        self.assertFalse(any('serviceAccount' in x or 'hostDisk' in x for x in spec['volumes']))
        cloud = json.loads(objects[2]['stringData']['userdata'].split('\n',1)[1])
        units = [f for f in cloud['write_files'] if f['path'].endswith('.service')]
        self.assertIn('TimeoutStartSec=3600',units[0]['content'])
        self.assertNotIn('auths',objects[2]['stringData']['userdata'].split('config.json',1)[0])

class ManifestGate(unittest.TestCase):
    def setUp(self):
        from types import SimpleNamespace
        self.fake = SimpleNamespace(run=lambda *args, **kwargs: 'built', CFG=dict(artifactBytes=10737418240,outputBytes=21474443264))
        spec = importlib.util.spec_from_file_location('story15_measure', Path(__file__).parent/'story15/guest-measure.py')
        self.measure = importlib.util.module_from_spec(spec)
        with patch.dict(sys.modules, {'convert': self.fake}):
            spec.loader.exec_module(self.measure)
        self.command = ('podman','run','builder','build','--cache','cache','--rpmmd-cache','rpm','--bootc-ref','source','--bootc-default-fs','ext4','--output-dir','out','raw')

    def manifest(self,size="10737418240"):
        return dict(version='2',pipelines=[dict(name='image',stages=[dict(type='org.osbuild.truncate',options=dict(filename='disk.raw',size=size))])])

    def test_matching_manifest_precedes_build(self):
        with patch.object(self.measure.subprocess,'run',return_value=subprocess.CompletedProcess([],0,json.dumps(self.manifest()).encode(),b'')) as plan, patch.object(self.measure,'original_run',return_value='built') as build, patch('builtins.open',unittest.mock.mock_open()):
            self.assertEqual(self.measure.run(*self.command),'built')
            actual=plan.call_args.args[0]
            self.assertNotIn('--cache',actual)
            self.assertNotIn('--output-dir',actual)
            self.assertIn('--rpmmd-cache',actual)
            build.assert_called_once_with(*self.command)

    def test_changed_or_unknown_size_never_builds(self):
        for size in ('0','10737418241',10737418240,True):
            with self.subTest(size=size), patch.object(self.measure.subprocess,'run',return_value=subprocess.CompletedProcess([],0,json.dumps(self.manifest(size)).encode(),b'')), patch.object(self.measure,'original_run') as build, patch('builtins.open',unittest.mock.mock_open()):
                with self.assertRaises(ValueError):
                    self.measure.run(*self.command)
                build.assert_not_called()

    def test_manifest_failure_never_builds(self):
        with patch.object(self.measure.subprocess,'run',return_value=subprocess.CompletedProcess([],1,b'',b'')), patch.object(self.measure,'original_run') as build:
            with self.assertRaises(ValueError):
                self.measure.run(*self.command)
            build.assert_not_called()


if __name__=='__main__':
    unittest.main()
