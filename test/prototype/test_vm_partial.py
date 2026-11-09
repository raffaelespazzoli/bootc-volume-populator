#!/usr/bin/env python3
"""Partial-output diagnostic safety tests; no cluster or block-device access."""
import base64
import copy
import hashlib
import importlib.util
import json
from pathlib import Path
import sys
import tempfile
import unittest
from unittest import mock
import yaml

ROOT=Path(__file__).resolve().parents[2]
sys.path.insert(0,str(ROOT/'hack/prototype/vm'))
def load(name,path):
    spec=importlib.util.spec_from_file_location(name,path)
    module=importlib.util.module_from_spec(spec);spec.loader.exec_module(module);return module
h=load('render_partial',ROOT/'hack/prototype/vm/render-partial.py')
g=load('guest_partial',ROOT/'hack/prototype/vm/guest-partial.py')
fixture=load('verifier_fixture',ROOT/'test/prototype/test_vm_verifier.py')

class Partial(unittest.TestCase):
    def setUp(self):
        f=fixture.Verifier();f.setUp();self.f=f
        f.inputs['test_fault_after_partial_copy']=True;f.vm['spec']=dict(runStrategy='Halted')
        self.fault=dict(schemaVersion=1,runId=f.run,source=f.inputs['source'],worker=f.inputs['worker'],outputSerial='output-'+f.run[:8],
                        writtenBytes=67108864,artifactBytes=10737418240,sha256='a'*64,prefixSha256='b'*64)
        self.interruption=dict(runId=f.run,fault=self.fault,writerCessationConfirmed=True,conversionSuccessAccepted=False,retryRequiresFreshClaims=True,
                               vmUid='vm-uid',vmiUid='vmi-uid',podUid='pod-uid',claims=[f.inventory[1]])
    def eligible(self,pods=None):
        f=self.f
        return h.eligible(f.inputs,self.fault,self.interruption,f.inventory,f.vm,[f.claim],[],pods or [])
    def test_stale_uid_and_active_writer(self):
        self.assertEqual(self.eligible(),self.f.claim)
        self.f.claim['metadata']['uid']='wrong'
        with self.assertRaises(ValueError):self.eligible()
        self.f.claim['metadata']['uid']='pvc-uid'
        pod=dict(metadata=dict(uid='other'),status=dict(phase='Pending'),spec=dict(volumes=[dict(persistentVolumeClaim=dict(claimName='converter-output'))]))
        with self.assertRaises(ValueError):self.eligible([pod])
        self.f.vm['spec']['runStrategy']='Once'
        with self.assertRaises(ValueError):self.eligible()
    def test_no_fabricated_success_required(self):
        self.interruption['conversionSuccessAccepted']=True
        with self.assertRaises(ValueError):self.eligible()
        self.interruption['conversionSuccessAccepted']=False
        self.f.inputs['test_fault_after_partial_copy']=False
        with self.assertRaises(ValueError):self.eligible()
    def test_readonly_render_and_result_binding(self):
        objects,expected=h.render(self.fault,self.f.claim,'87654321-1234-1234-1234-123456789abc')
        self.assertNotIn('exitCode',expected)
        spec=objects[-1]['spec']['template']['spec'];devices=spec['domain']['devices']
        self.assertFalse(devices['autoattachPodInterface'])
        self.assertTrue(devices['disks'][-1]['disk']['readonly'])
        self.assertTrue(spec['volumes'][-1]['persistentVolumeClaim']['readOnly'])
        self.assertEqual(devices['disks'][0]['bootOrder'],1)
        self.assertNotIn('bootOrder',devices['disks'][-1])
        cloud=yaml.safe_load(base64.b64decode(objects[0]['data']['userdata']))
        self.assertTrue(any('ExecStart=/usr/bin/python3 /usr/local/lib/bootc/guest-partial.py' in f['content'] for f in cloud['write_files']))
        result=dict(expected,schemaVersion=1,exitCode=0,fullOutputAccepted=False)
        console='BOOTC_VM_PARTIAL_RESULT '+json.dumps(result)
        self.assertEqual(h.result_from_console(console,expected),result)
        for changes in [dict(fullOutputAccepted=True),dict(outputPVCUid='wrong'),dict(exitCode=1)]:
            with self.assertRaises(ValueError):h.result_from_console('BOOTC_VM_PARTIAL_RESULT '+json.dumps(dict(result,**changes)),expected)
    def test_wrong_prefix_and_unexpected_complete_output(self):
        with tempfile.TemporaryFile() as disk:
            disk.truncate(67108864)
            digest=hashlib.sha256()
            for _ in range(16):digest.update(bytes(4194304))
            expected=dict(bytes=10737418240,sha256='a'*64,writtenBytes=67108864,prefixSha256=digest.hexdigest())
            result=g.diagnose(disk,expected)
            self.assertFalse(result['fullOutputAccepted'])
            with self.assertRaises(ValueError):g.diagnose(disk,dict(expected,prefixSha256='b'*64))
            with mock.patch.object(g.verifier,'verify_stream',return_value={}):
                with self.assertRaisesRegex(ValueError,'unexpected complete output'):g.diagnose(disk,expected)

if __name__=='__main__':unittest.main()
