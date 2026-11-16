import copy
import json
from pathlib import Path
import sys
import unittest
from types import SimpleNamespace

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
from cleanup_helpers import delete_path, protected_secrets, assert_secrets_unchanged, finish_cleanup, harmless_replacement_pod, retry_conditional_delete, deployed_helm_revision, restore_helm_revision, rotating_pull_secret_identities, secret_inventory, selected_credential_names


class CleanupHelpersTest(unittest.TestCase):
    def test_paths_follow_object_api(self):
        for api, resource, expected in [('v1','pods','/api/v1/namespaces/n/pods/a'),('bootc-volume-populator.redhat-cop.com/v1alpha1','bootcimages','/apis/bootc-volume-populator.redhat-cop.com/v1alpha1/namespaces/n/bootcimages/a')]:
            self.assertEqual(delete_path(resource,dict(apiVersion=api,metadata=dict(namespace='n',name='a'))),expected)

    def test_restoration_survives_each_failure(self):
        for failing in ('diagnostics','one','two',None):
            calls=[]
            def operation(name):
                def run():
                    calls.append(name)
                    if name==failing:raise RuntimeError('injected')
                return run
            try:finish_cleanup(operation('diagnostics'),[operation('one'),operation('two')],operation('restore'))
            except RuntimeError:pass
            self.assertEqual(calls,['diagnostics','one','two','restore'])

    def test_payload_mutation_and_exact_disposable_ownership(self):
        def secret(ns,name,uid,payload='original'):
            return dict(metadata=dict(namespace=ns,name=name,uid=uid),type='Opaque',data=dict(key=payload))
        records=[dict(prime=dict(namespace='system'),attempt=dict(credentialCopy=dict(namespace='system',name='copy',uid='owned')))]
        secrets=[secret('system','copy','owned'),secret('tenant','credentials-user','user'),secret('system','payload-default','default'),secret('system','copy','replacement')]
        expected=protected_secrets(secrets,records)
        self.assertEqual(set(expected),{('tenant','credentials-user'),('system','payload-default'),('system','copy')})
        assert_secrets_unchanged(expected,secrets)
        for index in (1,2,3):
            changed=[dict(s, data=dict(s['data'])) for s in secrets];changed[index]['data']['key']='mutated'
            with self.assertRaisesRegex(AssertionError,'payload changed'):
                assert_secrets_unchanged(expected,changed)


    def test_only_exact_installation_helm_storage_is_excluded(self):
        bookkeeping = dict(metadata=dict(namespace='system', name='sh.helm.release.v1.fixture.v3', uid='helm-uid',
            labels=dict(owner='helm', name='fixture', version='3', status='deployed')),
            type='helm.sh/release.v1', data=dict(release='in-memory-bookkeeping'))
        expected = protected_secrets([bookkeeping], [], helm_release=('system', 'fixture'))
        self.assertEqual(expected, {})
        changed = copy.deepcopy(bookkeeping)
        changed['metadata']['labels']['status'] = 'superseded'
        changed['data']['release'] = 'updated-bookkeeping'
        assert_secrets_unchanged(expected, [changed])
        # Each marker independently prevents excluding a similarly named Secret.
        for field, value in [('namespace', 'tenant'), ('type', 'Opaque'), ('owner', 'user'), ('release', 'other'), ('name', 'similar-credential')]:
            with self.subTest(field=field):
                credential = copy.deepcopy(bookkeeping)
                credential['metadata']['uid'] = field + '-uid'
                if field == 'type':
                    credential['type'] = value
                elif field == 'owner':
                    credential['metadata']['labels']['owner'] = value
                elif field == 'release':
                    credential['metadata']['labels']['name'] = value
                else:
                    credential['metadata'][field] = value
                protected = protected_secrets([credential], [], helm_release=('system', 'fixture'))
                self.assertEqual(len(protected), 1)
                mutated = copy.deepcopy(credential)
                mutated['data']['release'] = 'credential-mutation'
                with self.assertRaisesRegex(AssertionError, 'payload changed'):
                    assert_secrets_unchanged(protected, [mutated])


    def test_replacement_has_no_storage_or_write_path(self):
        old = dict(metadata=dict(name='worker', namespace='system', uid='old'),
            spec=dict(volumes=[dict(name='output'), dict(name='scratch'), dict(name='credentials')],
                initContainers=[dict(name='old-init')], containers=[dict(name='fixture', image='fixture@sha256:pin',
                    volumeMounts=[dict(name='output', mountPath='/output')],
                    volumeDevices=[dict(name='scratch', devicePath='/dev/scratch')])]))
        replacement = harmless_replacement_pod(old)
        self.assertEqual(replacement['metadata'], dict(name='worker', namespace='system'))
        spec = replacement['spec']
        self.assertEqual(spec['volumes'], [])
        self.assertNotIn('initContainers', spec)
        self.assertFalse(spec['automountServiceAccountToken'])
        self.assertEqual(len(spec['containers']), 1)
        container = spec['containers'][0]
        self.assertEqual(container['volumeMounts'], [])
        self.assertEqual(container['volumeDevices'], [])
        self.assertTrue(container['securityContext']['readOnlyRootFilesystem'])
        self.assertFalse(container['securityContext']['allowPrivilegeEscalation'])
        self.assertEqual(container['command'], ['/fixture-worker'])
        self.assertEqual(container['args'], ['--verify-only', '--output', '/bootc-cleanup-intentionally-absent/disk.raw'])
        self.assertEqual(len(old['spec']['volumes']), 3)


class ConditionalDeleteTest(unittest.TestCase):
    def test_admission_then_conflict_refreshes_resource_version(self):
        objects = [dict(metadata=dict(namespace='n', name='worker', uid='old', resourceVersion=str(i))) for i in range(3)]
        responses = iter([SimpleNamespace(returncode=1, stdout='', stderr='(Forbidden) isolated cleanup test delete failure'),
            SimpleNamespace(returncode=1, stdout='', stderr='(Conflict) secret-text'),
            SimpleNamespace(returncode=0, stdout='', stderr='')])
        reads = iter(objects)
        deletes, outcomes, pauses = [], [], []
        def remove(obj):
            deletes.append((obj['metadata']['uid'], obj['metadata']['resourceVersion']))
            return next(responses)
        retry_conditional_delete(objects[0], lambda: next(reads), remove, lambda: pauses.append(True), outcomes.append)
        self.assertEqual(deletes, [('old','0'), ('old','1'), ('old','2')])
        self.assertEqual(outcomes, ['isolated-admission-denial', 'conflict', 'deleted'])
        self.assertEqual(len(pauses), 2)

    def test_replacement_unexpected_error_and_retry_limit_are_safe(self):
        original = dict(metadata=dict(namespace='n', name='worker', uid='old', resourceVersion='1'))
        replacement = copy.deepcopy(original)
        replacement['metadata']['uid'] = 'foreign'
        deletes = []
        with self.assertRaisesRegex(RuntimeError, 'identity mismatch'):
            retry_conditional_delete(original, lambda: replacement, deletes.append, lambda: None, lambda x: None)
        self.assertEqual(deletes, [])
        for output, expected, count in [('(Forbidden) unrelated secret-text', 'unexpected API error', 1),
                ('(Forbidden) isolated cleanup test delete failure secret-text', 'retry limit', 3)]:
            outcomes = []
            with self.assertRaisesRegex(RuntimeError, expected) as caught:
                retry_conditional_delete(original, lambda: original,
                    lambda obj: SimpleNamespace(returncode=1, stdout='', stderr=output),
                    lambda: None, outcomes.append, attempts=3)
            self.assertEqual(len(outcomes), count)
            self.assertNotIn('secret-text', str(caught.exception) + str(outcomes))
        outcomes = []
        retry_conditional_delete(original, lambda: None, deletes.append, lambda: None, outcomes.append)
        self.assertEqual(outcomes, ['absent'])
        self.assertEqual(deletes, [])


    def test_real_admission_response_and_structured_status(self):
        original = dict(metadata=dict(namespace='n', name='worker', uid='old', resourceVersion='1'))
        denial = 'The pods "worker" is invalid: : ValidatingAdmissionPolicy \'diagnostic\' with binding \'diagnostic\' denied request: isolated cleanup test delete failure'
        for stdout, stderr, category in [('', denial, 'isolated-admission-denial'),
                (json.dumps(dict(kind='Status', reason='Conflict', code=409)), '', 'conflict'),
                (json.dumps(dict(kind='Status', reason='Invalid', code=422, message=denial)), '', 'isolated-admission-denial')]:
            outcomes = []
            with self.assertRaisesRegex(RuntimeError, 'retry limit'):
                retry_conditional_delete(original, lambda: original,
                    lambda obj: SimpleNamespace(returncode=1, stdout=stdout, stderr=stderr),
                    lambda: None, outcomes.append, attempts=1)
            self.assertEqual(outcomes, [category])


class HelmRestorationTest(unittest.TestCase):
    def test_rollback_uses_captured_revision_and_checks_values_and_chart(self):
        snapshot = deployed_helm_revision([dict(revision=42, status='deployed', chart='bootc-0.1'),
            dict(revision=41, status='superseded', chart='bootc-0.0')])
        original = dict(installationId='unchanged', worker=dict(image='old-pin'))
        for mismatch in (None, 'values', 'chart'):
            calls = []
            def command(args):
                calls.append(args)
                value = {}
                if 'values' in args: value = {} if mismatch == 'values' else original
                if 'history' in args: value = [dict(revision=45, status='deployed', chart='wrong' if mismatch == 'chart' else snapshot['chart'])]
                return SimpleNamespace(stdout=json.dumps(value))
            if mismatch:
                with self.assertRaisesRegex(ValueError, 'restoration mismatch'):
                    restore_helm_revision(command, ['helm'], 'release', 'system', snapshot, original)
            else:
                restore_helm_revision(command, ['helm'], 'release', 'system', snapshot, original)
            self.assertEqual(calls[0], ['helm','rollback','release','42','-n','system','--wait','--timeout','180s'])
            self.assertFalse(any('upgrade' in args for args in calls))


class SecretDiagnosticsTest(unittest.TestCase):
    def test_verified_platform_rotation_only_and_input_override(self):
        account=dict(metadata=dict(namespace='n',name='sa',uid='sa-uid'),imagePullSecrets=[dict(name='pull')])
        secret=dict(metadata=dict(namespace='n',name='pull',uid='secret-uid',
            ownerReferences=[dict(apiVersion='v1',kind='ServiceAccount',name='sa',uid='sa-uid')],
            annotations={'openshift.io/internal-registry-auth-token.binding':'bound',
                         'openshift.io/internal-registry-auth-token.service-account':'sa'},
            managedFields=[dict(manager='openshift.io/image-registry-pull-secrets_image-pull-secret-controller',
                fieldsV1={'f:data':{'f:.dockercfg':{}}})]),type='kubernetes.io/dockercfg',data={'.dockercfg':'never-print'})
        rotating=rotating_pull_secret_identities([secret],[account],set())
        self.assertEqual(rotating,{('n','pull','secret-uid'):dict(name='sa',uid='sa-uid')})
        expected=protected_secrets([secret],[],rotating=rotating)
        changed=copy.deepcopy(secret);changed['data']={'.dockercfg':'rotated-private'}
        assert_secrets_unchanged(expected,[changed],rotating=rotating)
        extra=copy.deepcopy(changed);extra['data']['unrelated']='private-extra'
        with self.assertRaisesRegex(AssertionError,'payload-changed'):
            assert_secrets_unchanged(expected,[extra],rotating=rotating)
        for field in ('uid','owner','annotation','reference','manager','type','selected-input'):
            obj=copy.deepcopy(secret);sa=copy.deepcopy(account);protected=set()
            if field=='uid':sa['metadata']['uid']='new-sa'
            if field=='owner':obj['metadata']['ownerReferences']=[]
            if field=='annotation':obj['metadata']['annotations']={}
            if field=='reference':sa['imagePullSecrets']=[]
            if field=='manager':obj['metadata']['managedFields']=[]
            if field=='type':obj['type']='Opaque'
            if field=='selected-input':protected={('n','pull')}
            self.assertEqual(rotating_pull_secret_identities([obj],[sa],protected),{},field)
        with self.assertRaisesRegex(AssertionError,'rotation-ownership-changed'):
            assert_secrets_unchanged(expected,[changed],rotating=set())
        # Even a fully valid new owner cannot inherit the old rotation allowance.
        for name, uid in [('other-sa','other-uid'), ('sa','replacement-sa-uid')]:
            reassigned=copy.deepcopy(changed);new_account=copy.deepcopy(account)
            new_account['metadata'].update(name=name,uid=uid)
            reassigned['metadata']['ownerReferences'][0].update(name=name,uid=uid)
            reassigned['metadata']['annotations']['openshift.io/internal-registry-auth-token.service-account']=name
            eligible=rotating_pull_secret_identities([reassigned],[new_account],set())
            self.assertTrue(eligible)
            with self.assertRaisesRegex(AssertionError,'rotation-ownership-changed'):
                assert_secrets_unchanged(expected,[reassigned],rotating=eligible)
        self.assertEqual(secret_inventory(expected)[0]['serviceAccount'],dict(name='sa',uid='sa-uid'))

        # Explicit input override keeps payload checks even on a valid platform Secret.
        with self.assertRaisesRegex(AssertionError,'payload-changed'):
            assert_secrets_unchanged(protected_secrets([secret],[]),[changed],rotating=rotating)
        self.assertNotIn('never-print',json.dumps(secret_inventory(expected)))

    def test_safe_mismatch_categories_and_inventory(self):
        secret=dict(metadata=dict(namespace='n',name='credential',uid='expected'),type='Opaque',data={'private':'never-print'})
        expected=protected_secrets([secret],[])
        for field,category in [('missing','missing'),('uid','uid-changed'),('type','type-changed'),('immutable','immutable-changed'),('data','payload-changed')]:
            changed=copy.deepcopy(secret)
            if field=='uid':changed['metadata']['uid']='actual'
            elif field=='type':changed['type']='another'
            elif field=='immutable':changed['immutable']=True
            elif field=='data':changed['data']={'private':'also-never-print'}
            reports=[]
            with self.assertRaises(AssertionError) as caught:
                assert_secrets_unchanged(expected,[] if field=='missing' else [changed],report=reports.append)
            self.assertEqual(reports[0][0]['category'],category)
            self.assertEqual(reports[0][0]['expectedUID'],'expected')
            self.assertEqual(reports[0][0]['namespace'],'n')
            output=str(caught.exception)+json.dumps(reports)+json.dumps(secret_inventory(expected))
            for sensitive in ('never-print','private','data','sha256'):
                self.assertNotIn(sensitive,output)


    def test_retained_selections_remain_payload_protected(self):
        def credential(name):return dict(namespace='n',name=name)
        record=dict(input=None,inputObservation=dict(credential=credential('current-observed')),
            retry=dict(previous=dict(input=dict(credential=credential('prior-input')),
                                     observation=dict(credential=credential('prior-observed'))),
                       outputOwner=dict(input=dict(credential=credential('output-input')),
                                        observation=dict(credential=credential('output-observed'))),
                       correction=dict(credential=credential('correction'))))
        names=selected_credential_names([record,dict(input=None,retry=None,inputObservation=None)])
        self.assertEqual(names,{('n',name) for name in ('current-observed','prior-input','prior-observed','output-input','output-observed','correction')})
        for ns,name in names:
            secret=dict(metadata=dict(namespace=ns,name=name,uid='secret-uid',
                ownerReferences=[dict(apiVersion='v1',kind='ServiceAccount',name='sa',uid='sa-uid')],
                annotations={'openshift.io/internal-registry-auth-token.binding':'bound',
                    'openshift.io/internal-registry-auth-token.service-account':'sa'},
                managedFields=[dict(manager='openshift.io/image-registry-pull-secrets_image-pull-secret-controller',
                    fieldsV1={'f:data':{'f:.dockercfg':{}}})]),type='kubernetes.io/dockercfg',data={'.dockercfg':'private'})
            sa=dict(metadata=dict(namespace=ns,name='sa',uid='sa-uid'),imagePullSecrets=[dict(name=name)])
            eligible=rotating_pull_secret_identities([secret],[sa],names)
            self.assertEqual(eligible,{})
            expected=protected_secrets([secret],[],rotating=eligible)
            changed=copy.deepcopy(secret);changed['data']['.dockercfg']='changed'
            with self.assertRaisesRegex(AssertionError,'payload-changed'):
                assert_secrets_unchanged(expected,[changed],rotating=eligible)
