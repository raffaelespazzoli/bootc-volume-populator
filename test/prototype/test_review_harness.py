"""Offline regression tests for review fixes; no Kubernetes access."""
import argparse
import importlib.util
from pathlib import Path
import unittest
from unittest import mock

spec = importlib.util.spec_from_file_location('review_pod_harness', Path(__file__).resolve().parents[2] / 'hack/prototype/harness.py')
h = importlib.util.module_from_spec(spec)
spec.loader.exec_module(h)


class ReviewHarness(unittest.TestCase):
    def test_registry_is_literal(self):
        args = argparse.Namespace(context='etl7', timeout=300,
            run_id='12345678-1234-1234-1234-123456789abc',
            source='quay.io/raffaelespazzoli/bootc-volume-upload-test@sha256:' + 'a'*64,
            worker='quay.io/raffaelespazzoli/bootc-volume-upload-worker@sha256:' + 'b'*64)
        h.validate(args)
        for field in ('source', 'worker'):
            original = getattr(args, field)
            setattr(args, field, original.replace('quay.io', 'quayxio'))
            with self.assertRaises(ValueError):
                h.validate(args)
            setattr(args, field, original)

    def test_missing_namespace_created_before_mcs_read(self):
        allocated = {'metadata': {'annotations': {'openshift.io/sa.scc.mcs': 's0:c1,c2'}}}
        with mock.patch.object(h, 'kubectl', side_effect=[None, {}, {'metadata': {}}, allocated]) as api:
            self.assertEqual(h.prepare_namespaces(object()), 's0:c1,c2')
        self.assertEqual(api.call_args_list[1].args[1:3], ('create', '-f'))
        self.assertEqual(api.call_args_list[1].kwargs['obj']['metadata']['name'], h.NS)

    def test_existing_namespaces_not_modified(self):
        allocated = {'metadata': {'annotations': {'openshift.io/sa.scc.mcs': 's0:c1,c2'}}}
        with mock.patch.object(h, 'kubectl', side_effect=[allocated, allocated, allocated]) as api:
            self.assertEqual(h.prepare_namespaces(object()), 's0:c1,c2')
        self.assertTrue(all(c.args[1] == 'get' for c in api.call_args_list))

    def test_allocation_wait_is_bounded(self):
        with mock.patch.object(h, 'kubectl', return_value={'metadata': {}}), \
             mock.patch.object(h.time, 'monotonic', side_effect=[0, 31]):
            with self.assertRaisesRegex(ValueError, 'after 30 seconds'):
                h.prepare_namespaces(object())


if __name__ == '__main__':
    unittest.main()
