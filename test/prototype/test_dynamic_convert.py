"""Dynamic main-flow tests with external devices/processes replaced by safe fixtures."""
import io
import json
import os
from pathlib import Path
import struct
import subprocess
import sys
import tempfile
import unittest
from unittest.mock import Mock, patch
import zlib

sys.path.insert(0,str(Path(__file__).resolve().parents[2]/'internal/worker/payload'))
import convert


class DynamicConversion(unittest.TestCase):
    def flow(self, usable, artifact_size, formatter_ok=True):
        with tempfile.TemporaryDirectory() as root:
            def path(value,*parts):
                return Path(root,str(value).lstrip('/'),*parts)
            cfg=dict(storageVersion=2,requestedBytes=20<<30,outputBytes=0,scratchBytes=12<<30,
                     artifactBytes=0,scratchSerial='scratch-id',outputSerial='output-id',
                     credentialMode='anonymous',sourceDigest='registry.example/custom@sha256:'+'a'*64,
                     builderImage='quay.io/example/builder@sha256:'+'b'*64,deadlineSeconds=300)
            path('/etc/bootc').mkdir(parents=True);path('/etc/bootc/config.json').write_text(json.dumps(cfg))
            path('/run').mkdir();path('/var/lib').mkdir(parents=True)
            header=bytearray(512);header[:8]=b'EFI PART'
            struct.pack_into('<I',header,12,92);struct.pack_into('<Q',header,32,(12<<30)//512-1)
            struct.pack_into('<QII',header,72,2,128,128);struct.pack_into('<I',header,16,zlib.crc32(header[:92]))
            scratch=path('/scratch-device');scratch.write_bytes(bytes(512)+header)
            calls=[];stages=[]
            def execute(args,**kwargs):
                calls.append(args)
                if args[:2]==('mkfs.xfs','-N') and not formatter_ok:
                    raise subprocess.CalledProcessError(1,args)
                if args[:2]==('podman','run'):
                    with path('/var/lib/bootc-scratch/attempt/disk.raw').open('wb') as f:f.truncate(artifact_size)
                return Mock(returncode=0)
            def output(args,**kwargs):
                if 'disk_guard.py' in args[1]:return b'/dev/vdb' if args[2]=='scratch-id' else b'/dev/vdc'
                if args[0]=='blockdev':return str(12<<30 if args[-1]=='/dev/vdb' else usable).encode()
                if args[0]=='sfdisk':return json.dumps(dict(partitiontable=dict(label='gpt',sectorsize=512,partitions=[dict(start=2048,node='/dev/vdb1')]))).encode()
                raise AssertionError(args)
            def planning(args,c):
                if 12<<30 > min(c['requestedBytes'],c['outputBytes']):raise OverflowError('capacity')
                c['artifactBytes']=12<<30
            original_open=open
            def opened(name,*args,**kwargs):
                return original_open(scratch if name=='/dev/vdb' else name,*args,**kwargs)
            with patch.object(convert,'Path',side_effect=path),patch.object(convert,'Measurement'),patch.object(convert,'stage',side_effect=stages.append),patch.object(convert.subprocess,'run',side_effect=execute),patch.object(convert.subprocess,'check_output',side_effect=output),patch.object(convert,'check_build',side_effect=planning),patch('builtins.open',side_effect=opened),patch.dict(os.environ,{},clear=False):
                expected=OverflowError if usable < 12<<30 else ValueError
                if not formatter_ok:expected=subprocess.CalledProcessError
                with self.assertRaises(expected):convert.main()
            self.assertFalse(any(args[0]=='dd' for args in calls))
            if usable < 12<<30:
                self.assertFalse(any(args[:2]==('podman','run') for args in calls))
                self.assertIn('planning',stages);self.assertIn('capacity-rejected',stages);self.assertNotIn('build-started',stages)
            elif formatter_ok:
                self.assertIn('build-started',stages);self.assertIn('artifact-verify',stages);self.assertNotIn('output-write',stages)
            else:
                self.assertFalse(any(args[0]=='podman' for args in calls))
                self.assertEqual(json.loads(path('/run/bootc-failure.json').read_text()),dict(category='UnsupportedConfiguration'))
            self.assertTrue(any(args[:2]==('mkfs.xfs','-N') for args in calls))

    def test_insufficient_usable_capacity_never_builds_or_writes(self):self.flow(8<<30,10<<30)
    def test_manifest_artifact_mismatch_never_writes_output(self):self.flow(20<<30,10<<30)
    def test_formatter_dry_run_rejects_before_source_pull(self):self.flow(20<<30,10<<30,False)
