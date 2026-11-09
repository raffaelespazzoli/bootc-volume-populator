"""Pod create and diagnostic failure injection without Kubernetes access."""
import argparse
import copy
import importlib.util
import json
from pathlib import Path
import subprocess
import tempfile
import unittest
from unittest import mock

spec = importlib.util.spec_from_file_location('pod_recovery', Path(__file__).resolve().parents[2] / 'hack/prototype/harness.py')
h = importlib.util.module_from_spec(spec)
spec.loader.exec_module(h)


class PodRecovery(unittest.TestCase):
    def setUp(self):
        self.args = argparse.Namespace(context='etl7', timeout=30)
        self.obj = dict(apiVersion='v1', kind='Pod', metadata=dict(
            name='worker', namespace=h.NS, labels={h.LABEL: 'run'}), spec={})

    def test_lost_create_reply_recovers_uid_and_preserves_error(self):
        original = subprocess.TimeoutExpired('kubectl', 30)
        created = None
        def api(args, *words, obj=None):
            nonlocal created
            if 'create' in words:
                created = copy.deepcopy(obj)
                created['metadata']['uid'] = 'server-uid'
                raise original
            return created
        with tempfile.TemporaryDirectory() as tmp, mock.patch.object(h, 'kubectl', side_effect=api):
            inventory = []
            with self.assertRaises(subprocess.TimeoutExpired) as failure:
                h.create_tracked(self.args, Path(tmp), self.obj, inventory)
            self.assertIs(failure.exception, original)
            self.assertEqual(inventory, [{'expected': self.obj, 'uid': 'server-uid'}])
            self.assertEqual(json.loads((Path(tmp) / 'inventory.json').read_text()), inventory)
            self.assertNotIn('annotations', self.obj['metadata'])

    def test_preexisting_object_is_not_adopted_or_created(self):
        with tempfile.TemporaryDirectory() as tmp, mock.patch.object(h, 'kubectl', return_value=self.obj) as api:
            inventory = []
            with self.assertRaisesRegex(ValueError, 'already exists'):
                h.create_tracked(self.args, Path(tmp), self.obj, inventory)
            self.assertEqual(api.call_count, 1)
            self.assertEqual(inventory, [])

    def test_foreign_recovery_is_not_recorded(self):
        for field in ('token', 'uid', 'name', 'namespace', 'labels', 'kind'):
            with self.subTest(field=field), tempfile.TemporaryDirectory() as tmp:
                original = RuntimeError('lost response')
                created = None
                def api(args, *words, obj=None):
                    nonlocal created
                    if 'create' in words:
                        created = copy.deepcopy(obj)
                        created['metadata']['uid'] = 'uid'
                        if field == 'token':
                            created['metadata']['annotations'][h.CREATE_TOKEN] = 'foreign'
                        elif field == 'kind':
                            created['kind'] = 'Secret'
                        else:
                            created['metadata'][field] = {} if field == 'labels' else ''
                        raise original
                    return created
                inventory = []
                with mock.patch.object(h, 'kubectl', side_effect=api), self.assertRaises(RuntimeError) as failure:
                    h.create_tracked(self.args, Path(tmp), self.obj, inventory)
                self.assertIs(failure.exception, original)
                self.assertEqual(inventory, [])
                self.assertFalse((Path(tmp) / 'inventory.json').exists())

    def test_recovery_read_failure_preserves_primary(self):
        original = RuntimeError('primary')
        with tempfile.TemporaryDirectory() as tmp, mock.patch.object(h, 'kubectl', side_effect=[None, original, ValueError('private detail')]):
            with self.assertRaises(RuntimeError) as failure:
                h.create_tracked(self.args, Path(tmp), self.obj, [])
            self.assertIs(failure.exception, original)
            errors = (Path(tmp) / 'worker-diagnostic-errors.json').read_text()
            self.assertNotIn('private detail', errors)
            self.assertIn('ValueError', errors)

    def test_diagnostics_continue_and_preserve_observation_error(self):
        for failed in ('pod', 'events'):
            with self.subTest(failed=failed), tempfile.TemporaryDirectory() as tmp:
                original = TimeoutError('observation failed')
                responses = [RuntimeError('private detail'), {'items': []}] if failed == 'pod' else [self.obj, RuntimeError('private detail')]
                with mock.patch.object(h, 'wait_terminal', side_effect=original), \
                     mock.patch.object(h, 'kubectl', side_effect=responses) as api, \
                     mock.patch.object(h, 'command', return_value='conversion log') as logs:
                    with self.assertRaises(TimeoutError) as failure:
                        h.observe(self.args, Path(tmp), 'worker')
                self.assertIs(failure.exception, original)
                self.assertEqual(api.call_count, 2)
                logs.assert_called_once()
                self.assertEqual((Path(tmp) / 'worker.log').read_text(), 'conversion log')
                errors = json.loads((Path(tmp) / 'worker-diagnostic-errors.json').read_text())
                self.assertEqual(errors, [dict(operation=failed, errorType='RuntimeError')])

    def test_evidence_write_failures_do_not_mask_primary(self):
        original = TimeoutError('observation failed')
        with tempfile.TemporaryDirectory() as tmp, \
             mock.patch.object(h, 'wait_terminal', side_effect=original), \
             mock.patch.object(h, 'kubectl', return_value=self.obj), \
             mock.patch.object(h, 'save', side_effect=OSError('disk full')), \
             mock.patch.object(h, 'command', return_value='log') as logs:
            with self.assertRaises(TimeoutError) as failure:
                h.observe(self.args, Path(tmp), 'worker')
            self.assertIs(failure.exception, original)
            logs.assert_called_once()

    def test_diagnostic_failure_does_not_replace_terminal_observation(self):
        terminal = copy.deepcopy(self.obj)
        terminal['status'] = {'phase': 'Succeeded'}
        with tempfile.TemporaryDirectory() as tmp, \
             mock.patch.object(h, 'wait_terminal', return_value=terminal), \
             mock.patch.object(h, 'kubectl', side_effect=RuntimeError('api down')), \
             mock.patch.object(h, 'command', side_effect=RuntimeError('logs down')), \
             mock.patch.object(h, 'security'):
            self.assertIs(h.observe(self.args, Path(tmp), 'worker'), terminal)
            self.assertEqual(len(json.loads((Path(tmp) / 'worker-diagnostic-errors.json').read_text())), 3)


if __name__ == '__main__':
    unittest.main()
