"""Execute the actual generated acceptance probe against sparse local fixtures."""
import contextlib
import importlib.util
import io
import json
import os
from pathlib import Path
import tempfile
import unittest
from unittest import mock

spec = importlib.util.spec_from_file_location('story16_retries', Path(__file__).parent/'story16/retries.py')
retries = importlib.util.module_from_spec(spec)
spec.loader.exec_module(retries)
GiB = 1024**3


class ProbeTests(unittest.TestCase):
    def execute(self, mode, write, path, expected=None, capacity=None):
        out = io.StringIO()
        with contextlib.redirect_stdout(out):
            exec(compile(retries.probe_code(mode, write, expected, str(path), capacity), '<generated-probe>', 'exec'), {})
        return json.loads(out.getvalue())

    def test_filesystem_capacity_tail_preserves_valid_gpt(self):
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory)/'disk.img'
            path.write_bytes(bytes(4096))
            seeded = self.execute('Filesystem', True, directory)
            self.assertEqual(seeded['bytes'], 18*GiB)
            self.assertEqual(seeded['originalBytes'], 4096)
            with self.assertRaisesRegex(AssertionError, 'unexpected filesystem output capacity'):
                self.execute('Filesystem', False, directory, 10*GiB, 30*GiB)
            # Merely expanding the old partial file preserves its stale interior marker.
            with path.open('r+b') as f:
                f.truncate(30*GiB)
            with self.assertRaisesRegex(AssertionError, 'stale output tail'):
                self.execute('Filesystem', False, directory, 10*GiB, 30*GiB)
            path.unlink()
            with path.open('xb') as f:
                f.truncate(30*GiB)
                f.seek(10*GiB-512)
                f.write(b'EFI PART'.ljust(512, b'G'))
            verified = self.execute('Filesystem', False, directory, 10*GiB, 30*GiB)
            self.assertTrue(verified['tailVerified'])
            with path.open('rb') as f:
                f.seek(10*GiB-512)
                self.assertEqual(f.read(8), b'EFI PART')
            with path.open('r+b') as f:
                f.seek(30*GiB-512)
                f.write(b'stale last sector')
            with self.assertRaisesRegex(AssertionError, 'stale output tail'):
                self.execute('Filesystem', False, directory, 10*GiB, 30*GiB)
            with self.assertRaisesRegex(ValueError, 'trusted filesystem output capacity'):
                self.execute('Filesystem', False, directory, 10*GiB)

    def test_case_selection_and_honest_partial_manifest(self):
        import argparse
        cases = retries.selected_cases('block-wffc,filesystem-wffc,interrupted-reset')
        result = retries.result_manifest(cases)
        self.assertFalse(result['matrixPassed'])
        self.assertEqual(result['selectedCases'], cases)
        self.assertEqual(result['selectedCaseCount'], 3)
        self.assertEqual(result['cases'], 2)
        self.assertEqual(result['interruptedResetCases'], 1)
        self.assertFalse(result['restartAfterReset'])
        self.assertTrue(retries.result_manifest(retries.CASE_NAMES)['matrixPassed'])
        for invalid in ('', 'unknown', 'block-wffc,block-wffc', 'block-wffc,'):
            with self.assertRaises(argparse.ArgumentTypeError):
                retries.selected_cases(invalid)

    def test_filesystem_seed_rejects_missing_symlink_and_hardlink(self):
        with tempfile.TemporaryDirectory() as directory, tempfile.TemporaryDirectory() as outside:
            path = Path(directory)/'disk.img'
            with self.assertRaises(FileNotFoundError):
                self.execute('Filesystem', True, directory)
            target = Path(outside)/'keep'
            target.write_bytes(bytes(4096))
            path.symlink_to(target)
            with self.assertRaises(OSError):
                self.execute('Filesystem', True, directory)
            path.unlink()
            os.link(target, path)
            with self.assertRaises(AssertionError):
                self.execute('Filesystem', True, directory)
            self.assertEqual(target.stat().st_size, 4096)

    def test_block_requires_zero_tail_beyond_artifact(self):
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory)/'block-model'
            with path.open('wb') as f:
                f.truncate(20*GiB)
            # Only the device-type predicate is mocked; actual descriptor I/O executes.
            with mock.patch('stat.S_ISBLK', return_value=True):
                self.execute('Block', True, path)
                with self.assertRaisesRegex(AssertionError, 'stale output tail'):
                    self.execute('Block', False, path, 10*GiB)
                with path.open('r+b') as f:
                    f.seek(20*GiB-512)
                    f.write(bytes(512))
                with self.assertRaisesRegex(AssertionError, 'stale output tail'):
                    self.execute('Block', False, path, 10*GiB)
                with path.open('r+b') as f:
                    for offset in (12*GiB,16*GiB):
                        f.seek(offset)
                        self.assertEqual(f.write(bytes(512)),512)
                self.assertTrue(self.execute('Block', False, path, 10*GiB)['tailVerified'])
                with path.open('r+b') as f:
                    f.seek(10*GiB+512)
                    f.write(b'hostile interior tail')
                with self.assertRaisesRegex(AssertionError, 'stale output tail'):
                    self.execute('Block', False, path, 10*GiB)
            with self.assertRaises(AssertionError):
                self.execute('Block', False, path, 10*GiB)

    def test_guest_start_checks_exact_uid_and_marker(self):
        writer=dict(name='writer',uid='current')
        pod=dict(metadata=dict(uid='current'),status=dict(phase='Running'))
        result=type('Result',(),dict(returncode=0,stdout=b'bootc-appliance stage=guest-start\n'))()
        with tempfile.TemporaryDirectory() as directory:
            with mock.patch.object(retries.m,'get',return_value=pod), mock.patch.object(retries.subprocess,'run',return_value=result):
                retries.wait_guest_start(writer,Path(directory))
            evidence=json.loads((Path(directory)/'guest-start-observation.json').read_text())
            self.assertEqual(evidence['worker'],writer)
            with mock.patch.object(retries.m,'get',side_effect=[pod,dict(metadata=dict(uid='replacement'))]), mock.patch.object(retries.subprocess,'run',return_value=result):
                with self.assertRaisesRegex(ValueError,'replaced'):
                    retries.wait_guest_start(writer,Path(directory))
            result.stdout=b'bootc-appliance stage=devices\n'
            with mock.patch.object(retries.m,'get',return_value=pod), mock.patch.object(retries.subprocess,'run',return_value=result), mock.patch.object(retries.time,'monotonic',side_effect=[0,1,601]), mock.patch.object(retries.time,'sleep'):
                with self.assertRaises(TimeoutError):
                    retries.wait_guest_start(writer,Path(directory))


if __name__ == '__main__':
    unittest.main()
