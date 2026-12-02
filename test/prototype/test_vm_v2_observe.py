"""Target observer regression: API snapshots can straddle successful handoff."""
import contextlib
import importlib.util
import io
import json
from pathlib import Path
import tempfile
import unittest
from unittest.mock import Mock, patch

ROOT=Path(__file__).resolve().parents[2]
spec=importlib.util.spec_from_file_location('story14_observe',ROOT/'test/prototype/story14/observe.py')
observe=importlib.util.module_from_spec(spec);spec.loader.exec_module(observe)


class HandoffObservationTests(unittest.TestCase):
    def run_case(self, replacement=False):
        pending=dict(metadata=dict(uid='request-uid'),status=dict(phase='Pending'),spec={})
        bound=dict(metadata=dict(uid='replacement' if replacement else 'request-uid'),status=dict(phase='Bound'),spec=dict(volumeName='pv'))
        record=dict(schemaVersion=3,phase='succeeded',request=dict(uid='request-uid'),result=dict(verified=True,pv=dict(name='pv',uid='pv-uid'),appliance=dict(converterExitCode=0,verifierExitCode=0)))
        cm=dict(metadata=dict(labels={observe.PREFIX+'request-uid':'request-uid',observe.PREFIX+'component':'request-state'}),data={'request.json':json.dumps(record)})
        reads=[]
        def get(kind,namespace,name=None):
            if kind=='pvc':
                reads.append(kind)
                return pending if len(reads)<3 else bound
            if kind=='configmaps':return dict(items=[cm])
            if kind=='pv':return dict(metadata=dict(name='pv',uid='pv-uid'),spec=dict(claimRef=dict(uid='request-uid',namespace='bootc-volume-upload-test',name='claim')))
            return dict(items=[])
        with tempfile.TemporaryDirectory() as directory, \
             patch.object(observe,'get',side_effect=get), \
             patch.object(observe.subprocess,'run',return_value=Mock(stdout=b'')), \
             patch('sys.argv',['observe','--name','claim','--evidence-dir',str(Path(directory)/'evidence')]), \
             contextlib.redirect_stdout(io.StringIO()):
            observe.main()
        return reads

    def test_refreshes_pvc_after_record_advances_to_success(self):
        self.assertGreaterEqual(len(self.run_case()),3)

    def test_replacement_after_success_is_not_accepted(self):
        with self.assertRaisesRegex(ValueError,'trusted handoff mismatch'):
            self.run_case(replacement=True)


class NegativeDeploymentGuardTests(unittest.TestCase):
    def test_observe_only_rejects_replacement_without_mutation(self):
        spec=importlib.util.spec_from_file_location('story14_negative',ROOT/'test/prototype/story14/negative.py')
        negative=importlib.util.module_from_spec(spec);spec.loader.exec_module(negative)
        with tempfile.TemporaryDirectory() as directory:
            root=Path(directory);pin=root/'pin.json';values=root/'values.json'
            pin.write_text(json.dumps(dict(case='exit-mismatch',realConversion=False,controllerImage='quay.io/raffaelespazzoli/bootc-volume-upload-controller@sha256:'+'a'*64)))
            values.write_text(json.dumps(dict(controller=dict(image='old'))))
            with patch.object(negative,'get',return_value=dict(metadata=dict(uid='replacement'))), \
                 patch.object(negative.subprocess,'run') as run, \
                 patch('sys.argv',['negative','--pin',str(pin),'--values',str(values),'--name','existing','--evidence-dir',str(root/'evidence'),'--observe-only-uid','expected']):
                with self.assertRaisesRegex(ValueError,'negative output handed off or request replaced'):negative.main()
                run.assert_not_called()

    def test_prior_attempt_must_be_terminal_and_temporaries_settled(self):
        spec=importlib.util.spec_from_file_location('story14_negative',ROOT/'test/prototype/story14/negative.py')
        negative=importlib.util.module_from_spec(spec);spec.loader.exec_module(negative)
        for phase,credential,allowed in [('in-progress','not-created',False),('failed','pending',False),('succeeded','not-created',True),('failed','complete',True)]:
            with self.subTest(phase=phase,credential=credential), tempfile.TemporaryDirectory() as directory:
                root=Path(directory);pin=root/'pin.json';values=root/'values.json'
                pin.write_text(json.dumps(dict(case='partial',realConversion=False,controllerImage='quay.io/raffaelespazzoli/bootc-volume-upload-controller@sha256:'+'a'*64)))
                values.write_text(json.dumps(dict(installationId='installation',controller=dict(image='old'))))
                record=dict(phase=phase,cleanup=dict(worker='complete',scratch='complete',credentials=credential))
                with patch.object(negative,'get',return_value=dict(items=[dict(data={'request.json':json.dumps(record)})])), \
                     patch.object(negative.subprocess,'run',side_effect=RuntimeError('deployment boundary')) as run, \
                     patch('sys.argv',['negative','--pin',str(pin),'--values',str(values),'--name','fresh','--evidence-dir',str(root/'evidence')]):
                    if allowed:
                        with self.assertRaisesRegex(RuntimeError,'deployment boundary'):negative.main()
                        self.assertEqual(run.call_count,1)
                    else:
                        with self.assertRaisesRegex(ValueError,'prior attempt temporary cleanup'):negative.main()
                        run.assert_not_called()


if __name__=='__main__':unittest.main()
