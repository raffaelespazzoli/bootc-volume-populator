"""Offline compilation provenance and cross-build finalization regressions."""
import copy
import importlib.util
import json
import os
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

DIRECTORY = Path(__file__).resolve().parents[2] / 'hack/worker-appliance'


def load(name):
    spec = importlib.util.spec_from_file_location(name.replace('-', '_'), DIRECTORY / (name + '.py'))
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


BUILD = load('build-go')
FINAL = load('finalize-composed')
REPO = BUILD.REPOSITORY


class FinalizationTests(unittest.TestCase):
    def test_retired_publication_entries_fail_closed(self):
        modules = [BUILD, FINAL, load('package'), load('publish-retained'), load('compose-retained')]
        for module in modules:
            with self.subTest(module=module.__name__):
                with self.assertRaises(SystemExit) as raised:
                    module.main()
                self.assertIn('cloud-release.py', str(raised.exception))

    def test_original_source_is_required_and_cannot_be_rewritten(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            with self.assertRaises(FileNotFoundError):
                FINAL.original_provenance(root, 'a' * 64, BUILD.COMPILATION_TARGET)
            BUILD.record_initial_provenance(root, 'a' * 64)
            self.assertEqual(FINAL.original_provenance(root, 'a' * 64, BUILD.COMPILATION_TARGET), 'a' * 64)
            with self.assertRaises(ValueError):
                FINAL.original_provenance(root, 'b' * 64, BUILD.COMPILATION_TARGET)
            with self.assertRaises(FileExistsError):
                BUILD.record_initial_provenance(root, 'b' * 64)
            self.assertEqual((root / 'initial-source-sha256.txt').read_text().strip(), 'a' * 64)
            (root / 'compilation-target.json').write_text(json.dumps(dict(GOOS='darwin', GOARCH='arm64')))
            with self.assertRaises(ValueError):
                FINAL.original_provenance(root, 'a' * 64, BUILD.COMPILATION_TARGET)
            (root / 'compilation-target.json').unlink()
            with self.assertRaises(FileNotFoundError):
                FINAL.original_provenance(root, 'a' * 64, BUILD.COMPILATION_TARGET)

    def test_host_cross_compilation_settings_are_overridden_and_verified(self):
        with patch.dict(os.environ, GOOS='darwin', GOARCH='arm64', GOAMD64='v4', CGO_ENABLED='1'):
            env = BUILD.build_environment()
        for key, value in BUILD.COMPILATION_TARGET.items():
            self.assertEqual(env[key], value)
        info = '\n'.join('\tbuild\t' + key + '=' + value for key, value in BUILD.COMPILATION_TARGET.items())
        BUILD.verify_compilation_target(info)
        for bad in (info.replace('GOOS=linux', 'GOOS=darwin'), info.replace('GOARCH=amd64', 'GOARCH=arm64'), ''):
            with self.assertRaises(ValueError):
                BUILD.verify_compilation_target(bad)

    def test_composition_must_belong_to_this_bootstrap_and_binary(self):
        source = REPO + '@sha256:' + 'a' * 64
        disk = REPO + '@sha256:' + 'b' * 64
        run = '11111111-1111-4111-8111-111111111111'
        records = {
            'bootstrap/inputs.json': dict(run_id=run, source=source),
            'bootstrap/result.json': dict(runId=run, source=source, bytes=10737418240, sha256='c' * 64, exitCode=0),
            'cluster-package/published.json': dict(runId=run, source=source, bytes=10737418240, sha256='c' * 64, image=disk, manifestSHA256='b' * 64),
            'cluster-composition/lineage.json': dict(runId=run, diskBytes=10737418240, diskSHA256='c' * 64, containerDisk=disk, launcherSHA256='d' * 64, applianceImage=REPO + '@sha256:' + 'e' * 64),
        }
        mutations = [(None, None)] + [(file, key) for file, keys in {
            'bootstrap/inputs.json': ['run_id', 'source'],
            'bootstrap/result.json': ['runId', 'source', 'bytes', 'sha256', 'exitCode'],
            'cluster-package/published.json': ['runId', 'source', 'bytes', 'sha256', 'image', 'manifestSHA256'],
            'cluster-composition/lineage.json': ['runId', 'diskBytes', 'diskSHA256', 'containerDisk', 'launcherSHA256'],
        }.items() for key in keys]
        for file, key in mutations:
            with self.subTest(file=file, key=key), tempfile.TemporaryDirectory() as directory:
                root = Path(directory)
                data = copy.deepcopy(records)
                if file:
                    value = data[file][key]
                    data[file][key] = value + 1 if isinstance(value, int) else 'different-build'
                for name, record in data.items():
                    path = root / name
                    path.parent.mkdir(parents=True, exist_ok=True)
                    path.write_text(json.dumps(record))
                (root / 'guest-digest.txt').write_text('sha256:' + 'a' * 64)
                # No registry/build command may run while validating provenance.
                with patch.object(FINAL.subprocess, 'Popen', side_effect=AssertionError('unexpected publication')):
                    if file:
                        with self.assertRaises(ValueError):
                            FINAL.verified_composition(root, {'appliance-launcher': 'd' * 64})
                    else:
                        self.assertEqual(FINAL.verified_composition(root, {'appliance-launcher': 'd' * 64}), data['cluster-composition/lineage.json'])


if __name__ == '__main__':
    unittest.main()
