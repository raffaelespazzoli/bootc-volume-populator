"""Composition guards and anonymous post-publication verification without network."""
import gzip
import hashlib
import importlib.util
import io
import json
from pathlib import Path
import shutil
import tarfile
import tempfile
import unittest
from unittest.mock import patch

ROOT=Path(__file__).resolve().parents[2]
SPEC=importlib.util.spec_from_file_location('compose',ROOT/'hack/worker-appliance/oci-compose.py')
COMPOSE=importlib.util.module_from_spec(SPEC);SPEC.loader.exec_module(COMPOSE)


class OCICompose(unittest.TestCase):
    def execute(self, mismatch=False):
        with tempfile.TemporaryDirectory() as temporary:
            root=Path(temporary)
            for d in ['work','config','composition','dev']:(root/d).mkdir()
            disk=b'd'*1048576;launcher=b'launcher';helper=b'helper'
            (root/'composition/appliance-launcher').write_bytes(launcher);(root/'composition/virtiofsd').write_bytes(helper)
            cfg=dict(diskImage=COMPOSE.REPO+'@sha256:'+'a'*64,diskBytes=len(disk),diskSHA256='b'*64 if mismatch else hashlib.sha256(disk).hexdigest(),launcherSHA256=hashlib.sha256(launcher).hexdigest(),destination=COMPOSE.REPO+':story113-12345678-cluster-outer',runId='12345678-1234-1234-1234-123456789012')
            (root/'config/request.json').write_text(json.dumps(cfg))
            def pull(image,path):
                blobs=path/'blobs/sha256';blobs.mkdir(parents=True)
                if image==cfg['diskImage']:
                    stream=io.BytesIO()
                    with tarfile.open(fileobj=stream,mode='w') as archive:
                        item=tarfile.TarInfo('disk');item.type=tarfile.DIRTYPE;item.mode=0o755;archive.addfile(item)
                        item=tarfile.TarInfo('disk/disk.img');item.mode=0o440;item.uid=item.gid=107;item.size=len(disk);archive.addfile(item,io.BytesIO(disk))
                    data=gzip.compress(stream.getvalue());digest=hashlib.sha256(data).hexdigest();(blobs/digest).write_bytes(data)
                    return dict(layers=[dict(digest='sha256:'+digest,size=len(data))]),{}
                if image==COMPOSE.BASE:
                    return dict(layers=[]),dict(architecture='amd64',os='linux',config=dict(Env=['HOME=/old','KEEP=yes'],Cmd=['old']),rootfs=dict(type='layers',diff_ids=[]))
                shutil.rmtree(path);shutil.copytree(root/'registry',path)
                index=json.loads((path/'index.json').read_text());manifest=json.loads((path/'blobs/sha256'/index['manifests'][0]['digest'].split(':')[1]).read_text())
                config=json.loads((path/'blobs/sha256'/manifest['config']['digest'].split(':')[1]).read_text())
                self.assertEqual(config['config']['Entrypoint'],['/usr/local/bin/appliance-launcher'])
                self.assertNotIn('Cmd',config['config']);self.assertEqual(config['config']['Env'],['KEEP=yes','HOME=/work','TMPDIR=/work'])
                layer=path/'blobs/sha256'/manifest['layers'][-1]['digest'].split(':')[1]
                self.assertEqual(config['rootfs']['diff_ids'],['sha256:'+hashlib.sha256(gzip.decompress(layer.read_bytes())).hexdigest()])
                return manifest,config
            def publish(argv,seconds):
                self.assertIn('--preserve-digests',argv);shutil.copytree(root/'work/outer',root/'registry')
            with patch.object(COMPOSE,'Path',side_effect=lambda p:root/str(p).lstrip('/')),patch.object(COMPOSE,'pull',side_effect=pull),patch.object(COMPOSE.pack,'command',side_effect=publish) as publication:
                if mismatch:
                    with self.assertRaises(ValueError):COMPOSE.compose()
                    publication.assert_not_called();return
                COMPOSE.compose();publication.assert_called_once()
            result=json.loads((root/'dev/termination-log').read_text());self.assertTrue(result['anonymousRawHashVerified']);self.assertEqual(result['diskSHA256'],cfg['diskSHA256'])

    def test_anonymous_pull_rejects_corrupted_blob(self):
        with tempfile.TemporaryDirectory() as temporary:
            path=Path(temporary);blobs=path/'blobs/sha256';blobs.mkdir(parents=True)
            layer=gzip.compress(b'layer');layer_digest=hashlib.sha256(layer).hexdigest()
            config=json.dumps(dict(rootfs=dict(diff_ids=['sha256:'+hashlib.sha256(b'layer').hexdigest()]))).encode();config_digest=hashlib.sha256(config).hexdigest()
            manifest=json.dumps(dict(config=dict(digest='sha256:'+config_digest,size=len(config)),layers=[dict(digest='sha256:'+layer_digest,size=len(layer))])).encode();digest=hashlib.sha256(manifest).hexdigest()
            (blobs/digest).write_bytes(manifest);(blobs/config_digest).write_bytes(config);(blobs/layer_digest).write_bytes(layer)
            (path/'index.json').write_text(json.dumps(dict(manifests=[dict(digest='sha256:'+digest)])))
            with patch.object(COMPOSE.pack,'command') as download:
                COMPOSE.pull(COMPOSE.REPO+'@sha256:'+digest,path)
                self.assertIn('--src-no-creds',download.call_args.args[0])
                (blobs/layer_digest).write_bytes(b'x'*len(layer))
                with self.assertRaisesRegex(ValueError,'blob hash mismatch'):COMPOSE.pull(COMPOSE.REPO+'@sha256:'+digest,path)

    def test_outer_has_exact_readable_disk_and_binaries_and_fresh_anonymous_pull(self):self.execute()
    def test_mismatched_raw_bytes_never_publish(self):self.execute(True)


if __name__=='__main__':unittest.main()
