"""Guest stage handoff is closed, bounded and independent of subprocess text."""
import importlib.util
import json
from pathlib import Path
import sys
import tempfile
import unittest
from unittest.mock import patch

ROOT=Path(__file__).resolve().parents[2]
sys.path.insert(0,str(ROOT/'internal/worker/payload'))
import convert
spec=importlib.util.spec_from_file_location('diagnostic_supervisor',ROOT/'internal/worker/payload/supervisor.py')
supervisor=importlib.util.module_from_spec(spec);spec.loader.exec_module(supervisor)

class StageTests(unittest.TestCase):
    def test_execution_boundaries(self):
        for name,want in [('source-pull','pulling'),('builder-pull','pulling'),('planning','converting'),('build','converting'),('capacity-rejected','converting'),('artifact-verify','verifying'),('output-write','verifying')]:
            with tempfile.TemporaryDirectory() as directory:
                path=Path(directory)/'stage.json'
                with patch.object(convert,'Path',return_value=path),patch('builtins.open',side_effect=OSError):
                    convert.stage(name)
                self.assertEqual(supervisor.failure_stage(path),want)

    def test_hostile_or_unavailable_stage(self):
        with tempfile.TemporaryDirectory() as directory:
            path=Path(directory)/'stage.json'
            self.assertEqual(supervisor.failure_stage(path),'converting')
            for raw in ('SECRET','"SECRET"','"pulling"'*100,'{"stage":"pulling"}','[]','null','"pulling" extra'):
                path.write_text(raw)
                self.assertEqual(supervisor.failure_stage(path),'converting')

if __name__=='__main__':unittest.main()
