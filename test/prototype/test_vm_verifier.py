#!/usr/bin/env python3
"""Read-only remount verifier regressions; no cluster access or disk writes."""
import base64
import copy
import hashlib
import importlib.util
import io
import json
from pathlib import Path
import struct
import sys
import unittest
import zlib
import yaml

ROOT = Path(__file__).resolve().parents[2]
sys.path.insert(0, str(ROOT/'hack/prototype/vm'))
def load(name, filename):
    spec = importlib.util.spec_from_file_location(name, ROOT/'hack/prototype/vm'/filename)
    module = importlib.util.module_from_spec(spec); spec.loader.exec_module(module)
    return module
h = load('render_verifier', 'render-verifier.py')
g = load('guest_verify', 'guest-verify.py')

class Verifier(unittest.TestCase):
    def setUp(self):
        self.run = '12345678-1234-1234-1234-123456789abc'
        self.inputs = dict(context='etl7', run_id=self.run, source='quay.io/raffaelespazzoli/bootc-volume-upload-test@sha256:'+'a'*64,
            worker='quay.io/raffaelespazzoli/bootc-volume-upload-worker@sha256:'+'b'*64, build_seconds=3600)
        self.result = dict(schemaVersion=1, runId=self.run, source=self.inputs['source'], worker=self.inputs['worker'], exitCode=0, bytes=1048576, sha256='c'*64)
        self.vm = dict(metadata=dict(name='converter',uid='vm-uid',labels={h.converter.LABEL:self.run}))
        self.claim = dict(metadata=dict(name='converter-output',uid='pvc-uid',namespace=h.converter.NAMESPACE,labels={h.converter.LABEL:self.run}),
            spec=dict(volumeMode='Block', storageClassName='ontap-san', accessModes=['ReadWriteOnce'], resources=dict(requests=dict(storage='20Gi'))), status=dict(phase='Bound'))
        self.inventory = [dict(kind='VirtualMachine',name='converter',uid='vm-uid'),dict(kind='PersistentVolumeClaim',name='converter-output',uid='pvc-uid')]
        self.vmi = dict(metadata=dict(uid='vmi-uid',ownerReferences=[dict(uid='vm-uid')]),status=dict(phase='Succeeded'))
        self.pod = dict(metadata=dict(labels={'kubevirt.io/created-by':'vmi-uid'}),status=dict(phase='Succeeded'))
    def eligible(self):
        return h.verify_ownership(self.result,self.inputs,self.inventory,self.vm,[self.vmi],[self.pod],[self.claim])
    def test_identity_and_writer_guards(self):
        self.assertEqual(self.eligible(),self.claim)
        for target, key, value in [(self.claim['metadata'],'uid','wrong'),(self.vmi['status'],'phase','Running'),
                                  (self.pod['status'],'phase','Running'),(self.result,'exitCode',1)]:
            old=target[key];target[key]=value
            with self.assertRaises(ValueError):self.eligible()
            target[key]=old
        other=dict(metadata={},spec=dict(volumes=[dict(persistentVolumeClaim=dict(claimName='converter-output'))]),status=dict(phase='Pending'))
        with self.assertRaises(ValueError):h.verify_ownership(self.result,self.inputs,self.inventory,self.vm,[self.vmi],[self.pod,other],[self.claim])
    def test_render_is_read_only_and_offline(self):
        objects, expected=h.render(self.result,self.claim,'87654321-1234-1234-1234-123456789abc')
        self.assertEqual([o['kind'] for o in objects],['Secret','VirtualMachine'])
        spec=objects[1]['spec']['template']['spec']; devices=spec['domain']['devices']
        self.assertFalse(devices['autoattachPodInterface']);self.assertNotIn('networks',spec)
        self.assertTrue(devices['disks'][-1]['disk']['readonly'])
        self.assertTrue(spec['volumes'][-1]['persistentVolumeClaim']['readOnly'])
        self.assertEqual(spec['volumes'][0]['containerDisk']['image'],h.converter.GUEST)
        cloud=yaml.safe_load(base64.b64decode(objects[0]['data']['userdata']))
        unit=cloud['write_files'][-1]['content']
        self.assertIn('RuntimeMaxSec=900',unit);self.assertIn('ExecStopPost=',unit)
        self.assertNotIn('network-online',unit)
        self.assertEqual(expected['outputPVCUid'],'pvc-uid')
    def test_disk_and_byte_guards(self):
        disk=dict(path='/dev/vdb',type='disk',size=21474836480,serial='verify',ro=True,mountpoints=[None])
        self.assertEqual(g.select_disk(dict(blockdevices=[disk]),'verify',1048576),'/dev/vdb')
        for changes in [dict(ro=False),dict(type='part'),dict(mountpoints=['/']),dict(children=[dict(mountpoints=['/boot'])])]:
            with self.assertRaises(ValueError):g.select_disk(dict(blockdevices=[dict(disk,**changes)]),'verify',1048576)
        with self.assertRaises(ValueError):g.select_disk(dict(blockdevices=[disk,disk]),'verify',1048576)
        for size in [0,1048577,21474836481,True]:
            with self.assertRaises(ValueError):g.validate_expected(dict(bytes=size,sha256='c'*64))
    def test_result_identity(self):
        _,expected=h.render(self.result,self.claim,'87654321-1234-1234-1234-123456789abc')
        result=dict(expected,exitCode=0,schemaVersion=1)
        console='BOOTC_VM_VERIFY_RESULT '+json.dumps(result)
        self.assertEqual(h.result_from_console(console,expected),result)
        for change in [dict(outputPVCUid='wrong'),dict(bytes=512),dict(verificationId=self.run),dict(exitCode=1)]:
            with self.assertRaises(ValueError):h.result_from_console('BOOTC_VM_VERIFY_RESULT '+json.dumps(dict(result,**change)),expected)
    def test_gpt_and_exact_hash(self):
        size=1048576; data=bytearray(size);data[510:512]=b'\x55\xaa'
        data[450] = 0xEE
        struct.pack_into('<II', data, 454, 1, size // 512 - 1)
        table=bytearray(256)
        for offset,start,end in [(0,34,100),(128,101,200)]:
            table[offset:offset+16]=b'a'*16;struct.pack_into('<QQ',table,offset+32,start,end)
        data[1024:1280]=table;data[size-1024:size-768]=table
        def header(current,backup,lba):
            buf=bytearray(512);buf[:8]=b'EFI PART';struct.pack_into('<I',buf,12,92)
            struct.pack_into('<QQQQ',buf,24,current,backup,34,size//512-3)
            struct.pack_into('<QIII',buf,72,lba,2,128,zlib.crc32(table))
            struct.pack_into('<I',buf,16,zlib.crc32(buf[:92]));return buf
        data[512:1024]=header(1,size//512-1,2);data[-512:]=header(size//512-1,1,size//512-2)
        expected=dict(bytes=size,sha256=hashlib.sha256(data).hexdigest())
        self.assertEqual(g.verify_stream(io.BytesIO(data+b'extra capacity bytes'),expected),expected)
        for index in [520,1030,size-500,40000]:
            altered=bytearray(data);altered[index]^=1
            with self.assertRaises(ValueError):g.verify_stream(io.BytesIO(altered),expected)

if __name__=='__main__':unittest.main()
