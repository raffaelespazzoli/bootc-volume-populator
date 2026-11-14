"""The packaged unit must not turn uncommitted guest failure into clean QEMU exit."""
import configparser
from pathlib import Path
import unittest


class GuestShutdownContract(unittest.TestCase):
    def test_only_committed_results_authorize_poweroff(self):
        unit = configparser.ConfigParser(interpolation=None)
        unit.read(Path(__file__).resolve().parents[2] / 'build/appliance/appliance-worker.service')
        service = unit['Service']
        self.assertEqual(service['Type'], 'oneshot')
        self.assertEqual(service['ExecStart'], '/usr/local/bin/appliance-worker')
        self.assertEqual(service['SuccessExitStatus'].split(), ['2'])
        self.assertEqual(service['ExecStartPost'], '/usr/bin/systemctl --no-block poweroff')
        self.assertNotIn('ExecStopPost', service)
        self.assertNotIn('FailureAction', unit['Unit'])
        self.assertEqual(service['KillMode'], 'control-group')
        self.assertGreater(int(service['TimeoutStartSec']), 0)


if __name__ == '__main__':
    unittest.main()
