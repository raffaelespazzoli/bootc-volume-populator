"""Offline restoration and failure-path tests for diagnostic harnesses."""
import importlib.util
import json
from pathlib import Path
import sys
import unittest
from unittest.mock import Mock, patch

ROOT=Path(__file__).resolve().parents[2]
sys.path.insert(0,str(ROOT/'test'))
from diagnostic_helpers import diagnostic_run, capture_request

def load(name,path):
    spec=importlib.util.spec_from_file_location(name,path)
    module=importlib.util.module_from_spec(spec);spec.loader.exec_module(module)
    return module

kind=load('kind_diagnostics',ROOT/'test/integration/diagnostics.py')
target=load('target_diagnostics',ROOT/'test/prototype/story18/diagnostics.py')


class RestorationTests(unittest.TestCase):
    def test_kind_restores_saved_chart_and_values(self):
        snapshot={'revision':17,'chart':'bootc-volume-populator-0.1.0'}
        original={'installationId':'stable'}
        for values in (original,{'installationId':'changed'}):
            with self.subTest(values=values), patch.object(kind,'SYSTEM','system',create=True), patch.object(kind,'save') as save:
                command=Mock(side_effect=['',json.dumps(values),json.dumps([dict(revision=19,chart=snapshot['chart'],status='deployed')])])
                with patch.object(kind,'command',command):
                    if values==original:
                        kind.restore(snapshot,original)
                        save.assert_called_once()
                    else:
                        with self.assertRaisesRegex(ValueError,'restoration mismatch'):kind.restore(snapshot,original)
                        save.assert_not_called()
                self.assertEqual(command.call_args_list[0].args[0],['helm','rollback','fixture','17','-n','system','--wait','--timeout','180s'])
                self.assertFalse(any('upgrade' in call.args[0] for call in command.call_args_list))

    def test_primary_failure_survives_capture_and_restore_failures(self):
        for primary in (TimeoutError('primary timeout'),AssertionError('primary assertion')):
            for capture_fails in (False,True):
                for restore_fails in (False,True):
                    order=[];report=Mock()
                    def capture():
                        order.append('capture')
                        if capture_fails:raise ValueError('DO NOT SAVE RAW CAPTURE ERROR')
                    def restore():
                        order.append('restore')
                        if restore_fails:raise ValueError('DO NOT SAVE RAW RESTORE ERROR')
                    with self.assertRaises(type(primary)) as raised:
                        with diagnostic_run(capture,restore,report):raise primary
                    self.assertIs(raised.exception,primary)
                    self.assertEqual(order,['capture','restore'])
                    if capture_fails or restore_fails:
                        report.assert_called_once_with({'passed':False,'reason':'DiagnosticFinalizationFailed'})
                    else:report.assert_not_called()

    def test_restoration_failure_fails_successful_run(self):
        with self.assertRaisesRegex(RuntimeError,'capture or restoration failed'):
            with diagnostic_run(Mock(),Mock(side_effect=ValueError('unsafe')),Mock()):pass

    def test_kind_timeout_captures_before_rollback(self):
        order=[]
        with patch.object(kind,'SYSTEM','system',create=True),patch.object(kind,'STATE','/tmp/test',create=True),patch.object(kind,'save'),patch.object(kind,'capture',side_effect=lambda:order.append('capture')),patch.object(kind,'restore',side_effect=lambda *a:order.append('restore')):
            with patch.object(kind,'command',side_effect=[json.dumps([dict(revision=17,chart='chart',status='deployed')]),'{}',TimeoutError('primary timeout')]):
                with self.assertRaises(TimeoutError):kind.run()
        self.assertEqual(order,['capture','restore'])


class PopulationEventTests(unittest.TestCase):
    @staticmethod
    def event(uid,reason='CredentialUnavailable',count=1):
        return {'metadata':{'uid':uid},'involvedObject':{'uid':'request'},
                'source':{'component':'bootc-volume-populator'},'reason':reason,'count':count}

    def test_delayed_repair_event_and_cleanup_are_not_spam(self):
        initial=self.event('initial');repair=self.event('repair')
        cleanup=self.event('cleanup','CleanupRequired')
        replies=[{'items':[initial]}, {'items':[initial,cleanup]},
                 {'items':[initial,repair,cleanup]},
                 {'items':[self.event('cleanup-later','CleanupPending'),repair,initial,cleanup]}]
        with patch.object(kind,'TENANT','tenant',create=True),patch.object(kind,'WAIT',30,create=True),patch.object(kind,'get',side_effect=replies) as get,patch.object(kind.time,'sleep') as sleep:
            kind.assert_population_events_stable('request',2,'CredentialUnavailable')
            self.assertEqual(get.call_count,4)
            self.assertEqual([c.args[0] for c in sleep.call_args_list],[2,2,12])

    def test_duplicate_population_event_is_rejected(self):
        baseline=[self.event('initial'),self.event('repair')]
        for after in (baseline+[self.event('duplicate')],
                      [self.event('initial'),self.event('repair',count=2)]):
            with self.subTest(after=after),patch.object(kind,'TENANT','tenant',create=True),patch.object(kind,'WAIT',30,create=True),patch.object(kind,'get',side_effect=[{'items':baseline},{'items':after}]),patch.object(kind.time,'sleep'):
                with self.assertRaises(AssertionError):
                    kind.assert_population_events_stable('request',2,'CredentialUnavailable')


class ProjectionAndCaptureTests(unittest.TestCase):
    def test_target_attempt_deadline_projection(self):
        p=target.m.PREFIX
        record={'phase':'failed','stage':'pulling','reason':'ConversionFailed','attempt':{'ordinal':1,'worker':{'uid':'worker'}},'cycle':{}}
        annotations={p+'phase':'failed',p+'stage':'pulling',p+'reason':'ConversionFailed',p+'attempt':'worker',p+'attempt-number':'1',p+'retryable':'false'}
        target.assert_projection({'annotations':annotations},record)
        for key,value in [('attempt','stale'),('attempt-number','2'),('retryable','true'),('next-retry-at','forged')]:
            with self.subTest(key=key),self.assertRaises(AssertionError):
                target.assert_projection({'annotations':dict(annotations,**{p+key:value})},record)
        record['cycle']['nextRetryAt']='2026-11-16T12:00:30Z'
        target.assert_projection({'annotations':dict(annotations,**{p+'retryable':'true',p+'next-retry-at':record['cycle']['nextRetryAt']})},record)

    def test_capture_scans_full_metadata_without_secret_payload(self):
        prefix='example/'
        record={'prime':{'namespace':'system','name':'prime','uid':'prime'},'attempt':{'credentialCopy':{'namespace':'system','name':'copy','uid':'copy'},'worker':{'namespace':'system','name':'writer','uid':'writer'}}}
        objects={'pvc':{'metadata':{'name':'claim','uid':'request','labels':{'extra':'canary'}}},'configmaps':{'items':[{'metadata':{'labels':{prefix+'request-uid':'request',prefix+'component':'request-state'}},'data':{'request.json':json.dumps(record)}}]},'events':{'items':[]},'secret':{'items':[{'metadata':{'name':'copy','uid':'copy','annotations':{'extra':'canary'}},'data':{'password':'NEVER SAVE'}}]}}
        objects['pod']={'items':[{'metadata':{'name':'writer','uid':'writer'},'status':{'phase':'Pending','conditions':[{'type':'PodScheduled','status':'False'}]}}]}
        def get(kind,name,namespace):
            if kind=='pvc' and name is None:return {'items':[]}
            return objects[kind]
        saved={}
        capture_request(get,lambda name,value:saved.update({name:value}),prefix,'system','tenant','claim','request')
        self.assertEqual(saved['original-metadata.json']['labels']['extra'],'canary')
        self.assertEqual(saved['secret-copy-metadata.json'][0]['annotations']['extra'],'canary')
        self.assertEqual(saved['pod-writer-observation.json'][0]['status']['conditions'][0]['type'],'PodScheduled')
        self.assertEqual(saved['pod-writer-observation.json'][0]['metadata']['uid'],'writer')
        self.assertNotIn('NEVER SAVE',json.dumps(saved))
        scanned=[]
        def safe_save(name,value):
            scanned.append(name)
            if 'canary' in json.dumps(value):raise ValueError('unsafe evidence withheld')
        with self.assertRaisesRegex(RuntimeError,'capture incomplete'):
            capture_request(get,safe_save,prefix,'system','tenant','claim','request')
        self.assertIn('secret-copy-metadata.json',scanned)

if __name__=='__main__':unittest.main()
