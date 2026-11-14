"""Normal and recovered bootstrap publication preserve distinct identity evidence."""
import importlib.util
import json
from pathlib import Path
import sys
import tempfile
import unittest

DIRECTORY = Path(__file__).resolve().parents[2] / 'hack' / 'worker-appliance'
sys.path.insert(0, str(DIRECTORY))
SPEC = importlib.util.spec_from_file_location('publish_retained', DIRECTORY / 'publish-retained.py')
PUBLISH = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(PUBLISH)
sys.path.pop(0)


class PublicationEvidenceTests(unittest.TestCase):
    def test_normal_success_uses_exact_observed_writer_uids(self):
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory)
            for name, uid in [('vmi', 'vmi-id'), ('launcher', 'pod-id')]:
                (path / (name + '-observed.json')).write_text(json.dumps(dict(
                    metadata=dict(uid=uid), status=dict(phase='Succeeded'))))
            self.assertEqual(PUBLISH.bootstrap_writer_evidence(path, 'vm-id'),
                             dict(vmUid='vm-id', vmiUid='vmi-id', launcherUid='pod-id'))
            (path / 'launcher-observed.json').write_text(json.dumps(dict(
                metadata=dict(uid='pod-id'), status=dict(phase='Failed'))))
            with self.assertRaises(ValueError):
                PUBLISH.bootstrap_writer_evidence(path, 'vm-id')

    def test_missing_observation_does_not_invent_recovery(self):
        with tempfile.TemporaryDirectory() as directory:
            with self.assertRaises(FileNotFoundError):
                PUBLISH.bootstrap_writer_evidence(Path(directory), 'vm-id')

    def test_explicit_recovery_is_not_rebound_to_new_inventory(self):
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory)
            evidence = dict(vmUid='old-vm', vmiUid='old-vmi', launcherUid='old-pod')
            (path / 'recovery.json').write_text(json.dumps(evidence))
            self.assertEqual(PUBLISH.bootstrap_writer_evidence(path, 'replacement'), evidence)


if __name__ == '__main__':
    unittest.main()
