"""Execute the guest supervisor offline with real timeout and harmless shutdown stubs."""
import json
import os
from pathlib import Path
import subprocess
import tempfile
import unittest

ROOT = Path(__file__).resolve().parents[2]


class SupervisorExecution(unittest.TestCase):
    def run_supervisor(self, converter, expected_exit, success=None, duration='2'):
        with tempfile.TemporaryDirectory() as temporary:
            directory = Path(temporary)
            environment = directory / 'experiment.env'
            environment.write_text('export RUN_ID=test-run SOURCE_IMAGE=test-source WORKER_IMAGE=test-worker\n'
                                   f'BUILD_SECONDS={duration}\n')
            child = directory / 'convert'
            child.write_text('#!/bin/bash\n' + converter + '\n')
            child.chmod(0o755)
            evidence = directory / 'success.json'
            if success is not None:
                evidence.write_text(json.dumps(success))
            actions = directory / 'actions'
            for name in ('sync', 'systemctl'):
                stub = directory / name
                stub.write_text('#!/bin/bash\nprintf "%s\\n" "' + name + ' $*" >> "$TEST_ACTIONS"\n')
                stub.chmod(0o755)
            env = dict(os.environ, PATH=str(directory) + ':' + os.environ['PATH'],
                       BOOTC_EXPERIMENT_ENV=str(environment), BOOTC_CONVERTER=str(child),
                       BOOTC_SUCCESS_FILE=str(evidence), TEST_ACTIONS=str(actions))
            process = subprocess.run(['bash', str(ROOT / 'hack/prototype/vm/guest-supervisor.sh')],
                                     env=env, capture_output=True, text=True, timeout=5)
            self.assertEqual(process.returncode, 0, process.stderr)
            lines = [line for line in process.stdout.splitlines() if line.startswith('BOOTC_VM_RESULT ')]
            self.assertEqual(len(lines), 1, process.stdout)
            result = json.loads(lines[0].split(' ', 1)[1])
            self.assertEqual(result, dict(schemaVersion=1, runId='test-run', source='test-source',
                                         worker='test-worker', exitCode=expected_exit,
                                         **(success if expected_exit == 0 else dict(bytes=0, sha256=None))))
            self.assertEqual(actions.read_text().splitlines(), ['sync ', 'systemctl poweroff'])

    def test_converter_failure_ignores_stale_success(self):
        self.run_supervisor('exit 42', 42, dict(bytes=1048576, sha256='a' * 64))

    def test_real_timeout_emits_failure_and_powers_off(self):
        self.run_supervisor('exec sleep 10', 124, duration='0.1')

    def test_zero_exit_without_success_evidence_fails(self):
        self.run_supervisor('exit 0', 1)

    def test_success_emits_verified_evidence(self):
        self.run_supervisor('exit 0', 0, dict(bytes=1048576, sha256='a' * 64))


if __name__ == '__main__':
    unittest.main()
