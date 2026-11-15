"""Check the same-request credential-correction evidence gate without running a cluster."""
import ast
import copy
from pathlib import Path
import unittest

source = Path(__file__).parent.parent/'integration/credentials.py'
tree = ast.parse(source.read_text())
functions = [n for n in tree.body if isinstance(n, ast.FunctionDef) and n.name in ('assert_corrected_credential', 'assert_credential_duplicate')]
namespace = {}
exec(compile(ast.Module(body=functions, type_ignores=[]), str(source), 'exec'), namespace)
check = namespace['assert_corrected_credential']
duplicate = namespace['assert_credential_duplicate']


class CredentialCorrectionEvidenceTests(unittest.TestCase):
    def setUp(self):
        self.before = dict(request=dict(uid='original'), prime=dict(uid='prime'), cycle=dict(number=1), attempt=dict(sequence=1), inputObservation=dict(credential=dict(uid='selected-secret', changeToken='old')))
        self.after = copy.deepcopy(self.before)
        self.after.update(cycle=dict(number=2, attemptsStarted=1), attempt=dict(sequence=2), phase='succeeded', result=dict(verified=True))
        self.after['inputObservation']['credential']['changeToken'] = 'corrected'

    def test_same_request_selected_content_correction(self):
        check(self.before, self.after)

    def test_metadata_only_new_request_and_duplicate_budget_rejected(self):
        for mutation in ('metadata-only', 'different-request', 'different-prime', 'duplicate-cycle', 'extra-attempt', 'different-secret'):
            with self.subTest(mutation=mutation):
                bad = copy.deepcopy(self.after)
                if mutation == 'metadata-only':
                    bad['inputObservation']['credential'].update(changeToken='old', resourceVersion='2')
                elif mutation == 'different-request':
                    bad['request']['uid'] = 'new'
                elif mutation == 'different-prime':
                    bad['prime']['uid'] = 'new'
                elif mutation == 'duplicate-cycle':
                    bad['cycle']['number'] = 3
                elif mutation == 'extra-attempt':
                    bad['cycle']['attemptsStarted'] = 2
                else:
                    bad['inputObservation']['credential']['uid'] = 'new'
                with self.assertRaises(AssertionError):
                    check(self.before, bad)


class CredentialDuplicateEvidenceTests(unittest.TestCase):
    def setUp(self):
        self.before = dict(request=dict(namespace='tenant', name='claim', uid='original'),
                           prime=dict(namespace='control', name='prime', uid='prime'),
                           cycle=dict(number=2, attemptsStarted=1),
                           attempt=dict(sequence=2, worker=dict(uid='worker')), phase='succeeded',
                           result=dict(verified=True, workerUID='worker', bytes=1024))

    def test_unchanged_or_new_cessation_is_accepted(self):
        duplicate(self.before, copy.deepcopy(self.before))
        after = copy.deepcopy(self.before)
        after['attempt']['writersStoppedAt'] = '2026-11-14T12:00:00Z'
        duplicate(self.before, after)
        duplicate(after, copy.deepcopy(after))
        self.assertNotIn('writersStoppedAt', self.before['attempt'])

    def test_identity_budget_result_and_existing_cessation_are_immutable(self):
        for mutation in ('request', 'prime', 'sequence', 'worker', 'result', 'cycle', 'phase', 'removed-cessation', 'changed-cessation', 'empty-cessation'):
            with self.subTest(mutation=mutation):
                before = copy.deepcopy(self.before)
                if mutation in ('removed-cessation', 'changed-cessation'):
                    before['attempt']['writersStoppedAt'] = '2026-11-14T12:00:00Z'
                after = copy.deepcopy(before)
                if mutation in ('request', 'prime'):
                    after[mutation]['uid'] = 'replacement'
                elif mutation == 'sequence':
                    after['attempt']['sequence'] = 3
                elif mutation == 'worker':
                    after['attempt']['worker']['uid'] = 'replacement'
                elif mutation == 'result':
                    after['result']['bytes'] = 2048
                elif mutation == 'cycle':
                    after['cycle']['number'] = 3
                elif mutation == 'phase':
                    after['phase'] = 'failed'
                elif mutation == 'removed-cessation':
                    del after['attempt']['writersStoppedAt']
                elif mutation == 'changed-cessation':
                    after['attempt']['writersStoppedAt'] = '2026-11-14T12:01:00Z'
                else:
                    after['attempt']['writersStoppedAt'] = ''
                with self.assertRaises(AssertionError):
                    duplicate(before, after)
