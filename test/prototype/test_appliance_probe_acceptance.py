"""A valid disk cannot turn a failed outer launcher into positive acceptance."""
import importlib.util
import json
from pathlib import Path
import sys
import tempfile
import unittest
from unittest.mock import patch

SCRIPTS = Path(__file__).parent / 'story113'
sys.path.insert(0, str(SCRIPTS))
SPEC = importlib.util.spec_from_file_location('appliance_wait_verify', SCRIPTS / 'wait_verify.py')
HARNESS = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(HARNESS)
sys.path.pop(0)


class ProbeAcceptanceTests(unittest.TestCase):
    def test_successful_readback_requires_successful_launcher(self):
        config = dict(invocationId='invocation', requestUid='request', attemptSequence=1,
                      sourceDigest='source', runtimeSHA256='runtime')
        result = dict(config, schemaVersion=4, workerUid='writer', outcome='succeeded',
                      converterExitCode=0, bytes=1048576, sha256='a' * 64)
        reader = dict(metadata=dict(uid='reader'), status=dict(phase='Succeeded',
                      containerStatuses=[dict(state=dict(terminated=dict(exitCode=0,
                                            message=json.dumps(result))))]))
        for phase, code in [('Failed', 1), ('Failed', 0), ('Succeeded', 1), ('Succeeded', 0)]:
            with self.subTest(phase=phase, code=code), tempfile.TemporaryDirectory() as directory:
                root = Path(directory)
                (root / 'run.json').write_text(json.dumps(dict(name='writer', uid='writer', config=config)))
                (root / 'verifier-created.json').write_text(json.dumps(dict(metadata=dict(name='reader', uid='reader'))))
                writer = dict(metadata=dict(uid='writer'), status=dict(phase=phase,
                              containerStatuses=[dict(state=dict(terminated=dict(exitCode=code)))]))
                with patch.object(sys, 'argv', ['wait_verify.py', '--evidence', directory]), \
                     patch.object(HARNESS, 'get', side_effect=[writer, reader]), \
                     patch.object(HARNESS.subprocess, 'run'):
                    if phase == 'Succeeded' and code == 0:
                        HARNESS.main()
                    else:
                        with self.assertRaisesRegex(ValueError, 'writer failed'):
                            HARNESS.main()
                        self.assertTrue((root / 'verified-result.json').exists())


if __name__ == '__main__':
    unittest.main()
