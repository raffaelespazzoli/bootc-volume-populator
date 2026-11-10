"""Offline v2 supervisor checks; no guest devices or cluster operations."""
import importlib.util
import io
import json
from pathlib import Path
import struct
import unittest
from unittest.mock import patch, Mock

ROOT = Path(__file__).resolve().parents[2]
spec = importlib.util.spec_from_file_location('supervisor_v2', ROOT/'internal/worker/payload/supervisor.py')
supervisor = importlib.util.module_from_spec(spec)
spec.loader.exec_module(supervisor)


class Slot(io.BytesIO):
    def __exit__(self, *args):
        pass

    def fileno(self):
        return 99


class SupervisorTests(unittest.TestCase):
    def run_exit(self, code):
        cfg = dict(invocationId='12345678-1234-1234-1234-123456789abc', requestUid='request', attemptSequence=1,
                   sourceDigest='quay.io/test/source@sha256:'+'a'*64, payloadSHA256='b'*64, deadlineSeconds=300)
        contents = {'/etc/bootc/config.json': json.dumps(cfg), '/run/bootc-scratch-device': '/dev/vdb',
                    '/run/bootc-artifact.json': json.dumps(dict(bytes=10737418240, sha256='c'*64))}
        stream = Slot(bytes(69632))
        child = Mock(); child.wait.return_value = code
        with patch.object(Path, 'read_text', lambda path: contents[str(path)]), \
             patch.object(supervisor.subprocess, 'Popen', return_value=child), \
             patch('builtins.open', return_value=stream) as opened, \
             patch.object(supervisor.os, 'fsync') as flush, patch.object(supervisor.os, 'sync'):
            supervisor.main()
        opened.assert_called_once_with('/dev/vdb', 'r+b', buffering=0)
        flush.assert_called_once_with(99)
        slot = stream.getvalue()[65536:69632]
        self.assertEqual(slot[:16], b'BOOTCRESULTV2\0\0\0')
        length = struct.unpack('<I', slot[16:20])[0]
        self.assertLessEqual(length, 2048)
        self.assertEqual(slot[20+length:], bytes(4096-20-length))
        return json.loads(slot[20:20+length])

    def test_actual_nonzero_exit_never_reports_success(self):
        result = self.run_exit(17)
        self.assertEqual(result['converterExitCode'], 17)
        self.assertEqual(result['outcome'], 'failed')
        self.assertEqual(result['bytes'], 0)

    def test_success_records_artifact_after_converter_exit(self):
        result = self.run_exit(0)
        self.assertEqual(result['outcome'], 'succeeded')
        self.assertEqual(result['bytes'], 10737418240)
        self.assertEqual(result['converterExitCode'], 0)

    def test_signal_exit_retained(self):
        self.assertEqual(self.run_exit(-9)['converterExitCode'], 137)

class ScratchGeometryTests(unittest.TestCase):
    def test_result_slot_cannot_overlap_gpt_metadata(self):
        import sys
        import zlib
        sys.path.insert(0, str(ROOT/'internal/worker/payload'))
        import convert
        def make(entries=128, entry_size=128, lba=2):
            header=bytearray(512);header[:8]=b'EFI PART'
            struct.pack_into('<I',header,12,92)
            struct.pack_into('<Q',header,32,42949672960//512-1)
            struct.pack_into('<QII',header,72,lba,entries,entry_size)
            struct.pack_into('<I',header,16,zlib.crc32(header[:92]))
            return header
        convert.validate_scratch_header(make())
        for header in [make(entries=1024),make(entry_size=512),make(lba=128),bytes(512)]:
            with self.assertRaises(ValueError):convert.validate_scratch_header(header)

class WritableGuestPathTests(unittest.TestCase):
    def test_scratch_contract_uses_mutable_var_for_host_and_builder(self):
        source = (ROOT/'internal/worker/payload/convert.py').read_text()
        base = '/var/lib/bootc-scratch'
        self.assertNotIn("'/scratch", source)
        self.assertNotIn('"/scratch', source)
        for fragment in [
            "Path('"+base+"').mkdir(exist_ok=True)",
            "run('mount', part, '"+base+"')",
            'runroot="'+base+'/run/storage"',
            'graphroot="'+base+'/storage"',
            "CONTAINERS_STORAGE_CONF='"+base+"/storage.conf'",
            "'CONTAINERS_STORAGE_CONF="+base+"/storage.conf'",
            "'"+base+":"+base+"'",
            "'--cache', '"+base+"/cache/osbuild'",
            "'--output-dir', '"+base+"/attempt'",
        ]:
            self.assertIn(fragment, source)

    def test_diagnostics_reject_non_allowlisted_text(self):
        import sys
        sys.path.insert(0, str(ROOT/'internal/worker/payload'))
        import convert
        with patch('builtins.open') as opened:
            with self.assertRaises(ValueError):
                convert.stage('sensitive arbitrary exception text')
            opened.assert_not_called()
            convert.stage('source-pull')
            opened.return_value.__enter__.return_value.write.assert_called_once_with('bootc-converter stage=source-pull\n')


if __name__ == '__main__':
    unittest.main()
