"""Check all runtime/case overrides without cluster access or source mutation."""
import copy
import base64
import json
import subprocess
import tempfile
import importlib.util
from pathlib import Path
import unittest

spec=importlib.util.spec_from_file_location('story18_diagnostics',Path(__file__).with_name('diagnostics.py'))
m=importlib.util.module_from_spec(spec);spec.loader.exec_module(m)

class SetupTests(unittest.TestCase):
    def test_all_case_profiles_preserve_inputs(self):
        base={'installationId':'stable','controller':{'image':'quay.io/test/controller@sha256:'+'a'*64},'worker':{'mode':'appliance','builderImage':'quay.io/test/builder@sha256:'+'b'*64,'candidate':{'enabled':True,'scratchBytes':42}},'retryLimit':3}
        before=copy.deepcopy(base)
        for runtime in ('vm','appliance'):
            for case in ('preflight','pulling','capacity','conversion'):
                v=m.case_values(base,runtime,case)
                self.assertEqual(v['worker']['mode'],runtime)
                self.assertEqual(v['worker']['candidate']['enabled'],case!='preflight')
                self.assertEqual(v['retryLimit'],0)
                self.assertEqual(v['installationId'],base['installationId'])
                self.assertEqual(v['controller'],base['controller'])
                self.assertEqual(v['worker']['candidate']['scratchBytes'],42)
                self.assertEqual(v['worker']['builderImage'],base['worker']['builderImage'])
                source,size=m.case_request(v,case)
                self.assertEqual(source,base['controller']['image'] if case=='conversion' else m.m.SOURCE)
                self.assertEqual(size,'1Gi' if case=='capacity' else '20Gi')
        self.assertEqual(base,before)

    def test_scoped_builder_auth_preserves_source_and_original(self):
        source='quay.io/raffaelespazzoli/bootc-populator-private-story14@sha256:'+'a'*64
        builder='quay.io/raffaelespazzoli/bootc-volume-upload-worker@sha256:'+'b'*64
        encoded=lambda text:base64.b64encode(text.encode()).decode()
        config={'auths':{'quay.io':{'auth':encoded('source-user:source-password')},
                         source.split('@')[0]:{'auth':encoded('private-source-user:source-password')},
                         'unrelated.invalid':{'auth':encoded('unrelated:password')}}}
        before=copy.deepcopy(config)
        invalid=encoded('diagnostic:invalid-canary-password')
        selected=m.pulling_credentials(config,source,builder,invalid)
        self.assertEqual(config,before)
        self.assertEqual(selected['auths']['quay.io'],before['auths']['quay.io'])
        self.assertEqual(selected['auths'][source.split('@')[0]],before['auths'][source.split('@')[0]])
        self.assertEqual(set(selected['auths'])-set(before['auths']),{builder.split('@')[0]})
        # --get-login reads the local auth file only; no registry or container.
        with tempfile.TemporaryDirectory() as directory:
            path=Path(directory)/'auth.json';path.write_text(json.dumps(selected))
            for repository,expected in [(source.split('@')[0],'private-source-user'),(builder.split('@')[0],'diagnostic'),('quay.io/other/repo','source-user')]:
                result=subprocess.run(['skopeo','login','--get-login','--authfile',str(path),repository],capture_output=True,text=True,timeout=15,check=True)
                self.assertEqual(result.stdout.strip(),expected)

    def test_injection_rejects_source_overlap_or_missing_registry_auth(self):
        source='quay.io/team/source@sha256:'+'a'*64
        config={'auths':{'quay.io':{'auth':base64.b64encode(b'valid:password').decode()}}}
        with self.assertRaisesRegex(ValueError,'include source'):
            m.pulling_credentials(config,source,source,'invalid')
        with self.assertRaisesRegex(ValueError,'registry-level'):
            m.pulling_credentials({'auths':{}},source,'quay.io/team/builder@sha256:'+'b'*64,'invalid')
        with self.assertRaisesRegex(ValueError,'digest-pinned'):
            m.pulling_credentials(config,source,'quay.io/team/builder:mutable','invalid')

if __name__=='__main__':unittest.main()
