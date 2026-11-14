"""OCI publication guards; no test contacts a registry or writes a device."""
import gzip
import hashlib
import importlib.util
import json
from pathlib import Path
import tarfile
import tempfile
import unittest
from unittest.mock import patch

ROOT = Path(__file__).resolve().parents[2]
SPEC = importlib.util.spec_from_file_location('oci_pack', ROOT/'hack/worker-appliance/oci-pack.py')
PACK = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(PACK)


class ApplianceOCIPack(unittest.TestCase):
    def execute(self, mutate=None, accepted=True):
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            data = bytes(range(256))*4096
            (root/'input').write_bytes(data)
            cfg = dict(source=PACK.REPOSITORY+'@sha256:'+'a'*64, builder=PACK.BUILDER, expectedBytes=len(data), expectedSHA256=hashlib.sha256(data).hexdigest(), destination=PACK.REPOSITORY+':story113-12345678-cluster-disk', runId='12345678-1234-1234-1234-123456789012')
            if mutate:
                mutate(cfg)
            (root/'config').mkdir()
            (root/'work').mkdir()
            (root/'dev').mkdir()
            (root/'config/request.json').write_text(json.dumps(cfg))
            original_open = PACK.os.open
            def opened(path, flags, *rest):
                self.assertEqual(path, '/dev/output')
                self.assertEqual(flags & PACK.os.O_ACCMODE, PACK.os.O_RDONLY)
                self.assertTrue(flags & PACK.os.O_NOFOLLOW)
                return original_open(root/'input', flags, *rest)
            with patch.object(PACK, 'Path', side_effect=lambda path: root/str(path).lstrip('/')), patch.object(PACK.os, 'open', side_effect=opened), patch.object(PACK.stat, 'S_ISBLK', return_value=True), patch.object(PACK, 'command') as publish:
                if not accepted:
                    with self.assertRaises(ValueError):
                        PACK.pack()
                    publish.assert_not_called()
                    return
                PACK.pack()
                publish.assert_called_once()
            result = json.loads((root/'dev/termination-log').read_text())
            blobs = root/'work/oci/blobs/sha256'
            manifest_bytes = (blobs/result['manifestSHA256']).read_bytes()
            self.assertEqual(hashlib.sha256(manifest_bytes).hexdigest(), result['manifestSHA256'])
            manifest = json.loads(manifest_bytes)
            config = json.loads((blobs/result['configSHA256']).read_bytes())
            compressed = (blobs/result['layerSHA256']).read_bytes()
            self.assertEqual(hashlib.sha256(compressed).hexdigest(), result['layerSHA256'])
            self.assertEqual(len(compressed), manifest['layers'][0]['size'])
            self.assertEqual(config['rootfs']['diff_ids'], ['sha256:'+hashlib.sha256(gzip.decompress(compressed)).hexdigest()])
            with tarfile.open(blobs/result['layerSHA256'], mode='r:gz') as archive:
                self.assertEqual(archive.getnames(), ['disk', 'disk/disk.img'])
                member = archive.getmember('disk/disk.img')
                self.assertEqual((member.uid, member.gid, member.mode, member.size), (107, 107, 0o440, len(data)))
                self.assertEqual(archive.extractfile(member).read(), data)
            self.assertEqual(result['image'], PACK.REPOSITORY+'@sha256:'+result['manifestSHA256'])

    def test_verified_layer_and_both_content_digests(self):
        self.execute()

    def test_mismatched_bytes_never_publish(self):
        self.execute(lambda cfg: cfg.update(expectedSHA256='b'*64), accepted=False)

    def test_user_source_never_publishes(self):
        self.execute(lambda cfg: cfg.update(source='quay.io/user/private@sha256:'+'a'*64), accepted=False)

    def test_other_destination_never_publishes(self):
        self.execute(lambda cfg: cfg.update(destination='quay.io/user/disk:latest'), accepted=False)


if __name__ == '__main__':
    unittest.main()
