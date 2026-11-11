"""Measured manifest geometry is required before the expensive build."""
import importlib.util
import json
from pathlib import Path
import sys
import unittest
import tempfile
import builtins
from unittest.mock import patch

PAYLOAD=Path(__file__).resolve().parents[2]/'internal/worker/payload'
sys.path.insert(0,str(PAYLOAD))
import sizing
import convert


class Sizing(unittest.TestCase):
    def manifest(self):
        return dict(version='2',pipelines=[dict(name='image',stages=[dict(type='org.osbuild.truncate',options=dict(filename='disk.raw',size='10737418240'))])])

    def test_exact_raw_geometry(self):
        self.assertEqual(sizing.raw_bytes(json.dumps(self.manifest())),10737418240)

    def test_unknown_ambiguous_or_changed_schema_rejected(self):
        for kind in ('version','filename','integer','unaligned','duplicate-stage','extra-option'):
            m=self.manifest();options=m['pipelines'][0]['stages'][0]['options']
            if kind=='version':m['version']=2
            if kind=='filename':options['filename']='other.raw'
            if kind=='integer':options['size']=10737418240
            if kind=='unaligned':options['size']='10737418241'
            if kind=='duplicate-stage':m['pipelines'][0]['stages']*=2
            if kind=='extra-option':options['unmeasured']=True
            with self.subTest(kind=kind), self.assertRaises(ValueError):sizing.raw_bytes(json.dumps(m))
        for raw in ('','x'*(sizing.LIMIT+1),'{"version":"2","version":"2"}'):
            with self.assertRaises(ValueError):sizing.raw_bytes(raw)

    def test_planning_failure_never_starts_build(self):
        with patch.object(convert,'CFG',dict(storageVersion=1)), patch.object(convert,'check_build',side_effect=ValueError('unavailable')), patch.object(convert.subprocess,'run') as build, patch.object(convert,'failure_category'):
            with self.assertRaises(ValueError):convert.run('podman','run','builder','build','raw')
            build.assert_not_called()


    def command(self, code):
        return [sys.executable, '-c', code, 'build', '--cache', '/cache', '--rpmmd-cache', '/rpmmd', '--output-dir', '/output', 'raw']

    def config(self):
        return dict(deadlineSeconds=3600, artifactBytes=10737418240, outputBytes=21474836480)

    def test_real_planner_subprocess_preserves_planning_inputs(self):
        raw = json.dumps(self.manifest())
        code = "import sys; assert sys.argv[1:]==['manifest','--rpmmd-cache','/rpmmd','raw']; print("+repr(raw)+")"
        self.assertEqual(sizing.check_build(self.command(code), self.config()), 10737418240)

    def test_real_planner_nonzero_missing_and_malformed_output(self):
        for code in ("raise SystemExit(7)", "pass", "print('not-json')", "print('{}')"):
            with self.subTest(code=code), self.assertRaises((ValueError, KeyError)):
                sizing.check_build(self.command(code), self.config())

    def test_real_planner_output_cap_and_timeout_kill_child(self):
        with self.assertRaisesRegex(ValueError, 'bounded manifest'):
            sizing.check_build(self.command("import sys; sys.stdout.write('x'*"+str(sizing.LIMIT+1)+")"), self.config())
        # Advance only the planner's clock. The real sleeping child must be
        # killed and reaped by check_build's finally block immediately.
        with patch.object(sizing.time, 'monotonic', side_effect=[0, 901]), self.assertRaisesRegex(ValueError, 'planning deadline'):
            sizing.check_build(self.command("import time; time.sleep(60)"), self.config())

    def test_changed_planned_size_cannot_reach_build(self):
        manifest = self.manifest()
        manifest['pipelines'][0]['stages'][0]['options']['size'] = '21474836480'
        command = self.command('print('+repr(json.dumps(manifest))+')')
        real_check = sizing.check_build
        def planning(_args, cfg):
            return real_check(command, cfg)
        with patch.object(convert, 'CFG', dict(storageVersion=1, **self.config())), patch.object(convert, 'check_build', side_effect=planning), patch.object(convert.subprocess, 'run') as build, patch.object(convert, 'failure_category'):
            with self.assertRaisesRegex(ValueError, 'changed sizing'):
                convert.run('podman', 'run', 'builder', 'build', 'raw')
            build.assert_not_called()

    def test_dynamic_manifest_capacity_and_freeze(self):
        original_open = builtins.open
        for raw, requested, usable, fits in [(12<<30,20<<30,20<<30,True),(10<<30,30<<30,30<<30,True),(24<<30,30<<30,30<<30,True),(12<<30,12<<30,12<<30,True),(12<<30,(12<<30)-512,20<<30,False),(12<<30,20<<30,(12<<30)-512,False)]:
            with self.subTest(raw=raw,requested=requested,usable=usable), tempfile.TemporaryDirectory() as directory:
                manifest=self.manifest(); manifest['pipelines'][0]['stages'][0]['options']['size']=str(raw)
                cfg=dict(storageVersion=2,artifactBytes=0,outputBytes=usable,requestedBytes=requested,deadlineSeconds=3600)
                command=self.command('print('+repr(json.dumps(manifest))+')')
                def redirected(path,*args,**kwargs):
                    return original_open(str(Path(directory)/'plan.json') if path=='/run/bootc-plan.json' else path,*args,**kwargs)
                with patch('builtins.open',side_effect=redirected):
                    if fits:
                        self.assertEqual(sizing.check_build(command,cfg),raw)
                        self.assertEqual(cfg['artifactBytes'],raw)
                        self.assertEqual(json.loads((Path(directory)/'plan.json').read_text()),dict(plannedBytes=raw,outputBytes=usable))
                        with self.assertRaises(FileExistsError): sizing.check_build(command,cfg)
                    else:
                        with self.assertRaises(OverflowError): sizing.check_build(command,cfg)
                        self.assertEqual(json.loads((Path(directory)/'plan.json').read_text()), dict(plannedBytes=raw,outputBytes=usable))
        for size in ['0','9223372036854775808','18446744073709551616']:
            manifest=self.manifest(); manifest['pipelines'][0]['stages'][0]['options']['size']=size
            with self.assertRaises(ValueError): sizing.raw_bytes(json.dumps(manifest))


if __name__=='__main__':unittest.main()
