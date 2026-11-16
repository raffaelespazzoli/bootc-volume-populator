#!/usr/bin/env python3
"""Sequential etl7 stage-specific failure acceptance; never claim live guest progress.

Fresh requests, pinned candidate controller and measured VM/appliance profiles.
Restores the exact original Helm revision and verifies protected Secret identity.
"""
import argparse
import base64
import secrets
import copy
import importlib.util
import json
from pathlib import Path
import re
import subprocess
import sys
import time

ROOT=Path(__file__).resolve().parents[3]
sys.path.insert(0,str(ROOT/'test'))
from diagnostic_helpers import diagnostic_run, capture_request
from cleanup_helpers import protected_secrets, assert_secrets_unchanged, deployed_helm_revision, restore_helm_revision, rotating_pull_secret_identities, secret_inventory, selected_credential_names
spec=importlib.util.spec_from_file_location('story16_retry',ROOT/'test/prototype/story16/retries.py')
s16=importlib.util.module_from_spec(spec);spec.loader.exec_module(s16)
m=s16.m


def case_values(base, runtime, case):
    if runtime not in ('appliance','vm') or case not in ('preflight','pulling','capacity','conversion'):
        raise ValueError('unsupported diagnostic case')
    values=copy.deepcopy(base)
    values['worker']['mode']=runtime
    values['retryLimit']=0
    values['worker']['candidate']['enabled']=case!='preflight'
    return values


def pulling_credentials(config, source, builder, invalid_auth):
    """Keep valid source/registry auth; override only the measured builder repo.

    Controller preflight selects the registry key. Guest Podman resolves the
    most-specific repository key, so this well-formed but rejected credential
    targets the builder pull without changing admission's pinned builder image.
    """
    if not all(re.fullmatch(r'quay.io/[^\s@]+@sha256:[a-f0-9]{64}', image) for image in (source,builder)):
        raise ValueError('digest-pinned source and builder required')
    source_repo=source.split('@',1)[0]
    builder_repo=builder.split('@',1)[0]
    if source_repo==builder_repo or source_repo.startswith(builder_repo+'/'):
        raise ValueError('builder credential scope would include source')
    if not config.get('auths',{}).get('quay.io'):
        raise ValueError('valid registry-level source credential required')
    result=copy.deepcopy(config)
    result['auths'][builder_repo]={'auth':invalid_auth}
    return result


def case_request(values, case):
    # Storage-v2 admits positive aligned capacities without a registry-size
    # allowlist. 1Gi reaches guest manifest capacity checks; the scratch-built
    # controller image is valid OCI but not bootc, reaching guest planning.
    return (values['controller']['image'] if case=='conversion' else m.SOURCE,
            '1Gi' if case=='capacity' else '20Gi')


def assert_projection(metadata, record):
    annotations=metadata.get('annotations',{})
    attempt=record.get('attempt') or {}
    expected={key:record[key] for key in ('phase','stage','reason')}
    expected.update({'attempt':(attempt.get('worker') or {}).get('uid'),
                     'attempt-number':str(attempt['ordinal']) if attempt else None,
                     'retryable':'true' if record['cycle'].get('nextRetryAt') else 'false',
                     'next-retry-at':record['cycle'].get('nextRetryAt') or None})
    for key,value in expected.items():
        actual=annotations.get(m.PREFIX+key)
        if actual!=value or value is None and m.PREFIX+key in annotations:
            raise AssertionError('projection differs from trusted '+key)


def main():
    parser=argparse.ArgumentParser(description=__doc__)
    for name in ('values','vm-values','evidence'):parser.add_argument('--'+name,required=True,type=Path)
    parser.add_argument('--prefix',required=True)
    args=parser.parse_args()
    if not re.fullmatch(r'story18-[a-z0-9-]{1,20}',args.prefix):raise ValueError('fresh story18 prefix required')
    values=json.loads(args.values.read_text());vm_values=json.loads(args.vm_values.read_text())
    for v in (values,vm_values):
        if not re.fullmatch(r'quay.io/[^\s@]+@sha256:[a-f0-9]{64}',v['controller']['image']):raise ValueError('published pinned candidate required')
    if values['worker']['builderImage']!=vm_values['worker']['builderImage']:
        raise ValueError('runtime profiles must share the measured builder image')
    if values['controller']['image']!=vm_values['controller']['image'] or values['installationId']!=vm_values['installationId']:raise ValueError('candidate and installation must match')
    args.evidence.mkdir(parents=True,exist_ok=False)
    helm=['helm','--kube-context','etl7']
    snapshot=deployed_helm_revision(json.loads(subprocess.check_output(helm+['history','story14','-n',m.SYSTEM,'-o','json'],timeout=30)))
    original=json.loads(subprocess.check_output(helm+['get','values','story14','-n',m.SYSTEM,'--revision',str(snapshot['revision']),'-o','json'],timeout=30))
    if original['installationId']!=values['installationId']:raise ValueError('installation identity changed')
    m.save(args.evidence/'original-release.json',snapshot);m.save(args.evidence/'original-values.json',original)
    journal=[]
    def command(cmd,timeout=240,obj=None):
        r=subprocess.run(cmd,input=None if obj is None else json.dumps(obj).encode(),capture_output=True,timeout=timeout)
        journal.append(dict(command=cmd,exit_code=r.returncode));m.save(args.evidence/'commands.json',journal)
        # Do not retain raw arbitrary API output or command errors.
        if r.returncode:raise RuntimeError('target diagnostic command failed; output withheld')
        return r
    records=[json.loads(c['data']['request.json']) for c in m.get('configmaps')['items'] if c['metadata'].get('labels',{}).get(m.PREFIX+'component')=='request-state']
    protected_names=selected_credential_names(records)
    for v in (original,values,vm_values):
        for key in ('sourcePullSecretName','credentialRevisionKeySecretName'):
            if v.get(key):protected_names.add((m.SYSTEM,v[key]))
    protected_names.add((m.USER,'story14-source-auth'))
    def secrets_snapshot():
        secrets=[s for ns in (m.SYSTEM,m.USER) for s in json.loads(subprocess.check_output(m.BASE+['-n',ns,'get','secrets','--show-managed-fields=true','-o','json'],timeout=30))['items']]
        accounts=[a for ns in (m.SYSTEM,m.USER) for a in m.get('serviceaccounts',namespace=ns)['items']]
        return secrets,rotating_pull_secret_identities(secrets,accounts,protected_names)
    initial,rotating=secrets_snapshot()
    protected=protected_secrets(initial,records,helm_release=(m.SYSTEM,'story14'),rotating=rotating)
    m.save(args.evidence/'protected-secret-inventory.json',secret_inventory(protected))
    canary='story18-canary-'+secrets.token_hex(24)
    auth=base64.b64encode(('diagnostic:'+canary).encode()).decode()
    needles=[canary,base64.b64encode(canary.encode()).decode(),auth]
    def scan(value):
        text=value if isinstance(value,str) else json.dumps(value)
        if any(n in text for n in needles):raise ValueError('credential canary leaked; unsafe evidence withheld')
    original_save=m.save
    def safe_save(path,value):
        scan(value);original_save(path,value)
    m.save=safe_save
    canary_secret=args.prefix+'-auth'
    source_secret=next(x for x in initial if x['metadata']['namespace']==m.USER and x['metadata']['name']=='story14-source-auth')
    if source_secret['type']!='kubernetes.io/dockerconfigjson':raise ValueError('measured source credential must be dockerconfigjson')
    config=json.loads(base64.b64decode(source_secret['data']['.dockerconfigjson']))
    config.setdefault('auths',{})['story18-canary.invalid']={'auth':auth}
    pulling_secret=canary_secret+'-pulling'
    pulling_config=pulling_credentials(config,m.SOURCE,values['worker']['builderImage'],auth)
    results=[]
    requests=[]
    def capture():
        failed=False
        for name,uid,directory in requests:
            try:
                capture_request(m.get, lambda file,value:m.save(directory/('final-'+file),value), m.PREFIX,m.SYSTEM,m.USER,name,uid)
            except Exception:
                failed=True
        if failed:raise RuntimeError('scoped diagnostic capture incomplete')
    def restore():
        restore_helm_revision(command,helm,'story14',m.SYSTEM,snapshot,original)
        final,rotating=secrets_snapshot()
        assert_secrets_unchanged(protected,final,rotating=rotating,report=lambda failures:m.save(args.evidence/'protected-secret-mismatches.json',failures))
        m.save(args.evidence/'restoration.json',dict(passed=True,sourceRevision=snapshot['revision'],valuesEqual=True,protectedSecretsUnchanged=True))
    with diagnostic_run(capture,restore,lambda result:m.save(args.evidence/'finalization.json',result)):
        command(m.BASE+['create','-f','-'],obj=dict(apiVersion='v1',kind='Secret',metadata=dict(name=canary_secret,namespace=m.USER),type='kubernetes.io/dockerconfigjson',stringData={'.dockerconfigjson':json.dumps(config)}))
        command(m.BASE+['create','-f','-'],obj=dict(apiVersion='v1',kind='Secret',metadata=dict(name=pulling_secret,namespace=m.USER),type='kubernetes.io/dockerconfigjson',stringData={'.dockerconfigjson':json.dumps(pulling_config)}))
        command(m.BASE+['create','-f','-'],obj=dict(apiVersion='rbac.authorization.k8s.io/v1',kind='Role',metadata=dict(name=canary_secret,namespace=m.USER),rules=[dict(apiGroups=[''],resources=['secrets'],resourceNames=[canary_secret,pulling_secret],verbs=['get'])]))
        command(m.BASE+['create','-f','-'],obj=dict(apiVersion='rbac.authorization.k8s.io/v1',kind='RoleBinding',metadata=dict(name=canary_secret,namespace=m.USER),roleRef=dict(apiGroup='rbac.authorization.k8s.io',kind='Role',name=canary_secret),subjects=[dict(kind='ServiceAccount',name='story14-bootc',namespace=m.SYSTEM)]))
        for runtime in ('appliance','vm'):
            for case in ('preflight','pulling','capacity','conversion'):
                v=case_values(values if runtime=='appliance' else vm_values,runtime,case)
                path=args.evidence/(runtime+'-'+case+'-values.json');m.save(path,v)
                command(helm+['upgrade','--install','story14',str(ROOT/'charts/bootc-volume-populator'),'-n',m.SYSTEM,'-f',str(path),'--wait','--timeout','180s'])
                directory=args.evidence/(runtime+'-'+case);directory.mkdir()
                source,size=case_request(v,case)
                selected_secret=pulling_secret if case=='pulling' else canary_secret
                name=args.prefix+'-'+runtime+'-'+case
                meta=dict(name=name,namespace=m.USER)
                m.create(dict(apiVersion=m.PREFIX[:-1]+'/v1alpha1',kind='BootcImage',metadata=meta,spec=dict(image=source,pullSecretRef=dict(name=selected_secret))),directory)
                pvc=m.create(dict(apiVersion='v1',kind='PersistentVolumeClaim',metadata=meta,spec=dict(storageClassName='ontap-san',volumeMode='Block',accessModes=['ReadWriteOnce'],resources=dict(requests=dict(storage=size)),dataSourceRef=dict(apiGroup=m.PREFIX[:-1],kind='BootcImage',name=name))),directory)
                requests.append((name,pvc['metadata']['uid'],directory))
                uid=pvc['metadata']['uid'];deadline=time.monotonic()+3600;history=[]
                while time.monotonic()<deadline:
                    r=s16.record(uid)
                    if r:
                        metadata=m.get('pvc',name,m.USER)['metadata']
                        m.save(directory/'original-metadata.json',metadata)
                        a=metadata.get('annotations',{})
                        current={k:a.get(m.PREFIX+k) for k in ('phase','stage','reason','attempt','attempt-number','next-retry-at')}
                        if not history or history[-1]!=current:history.append(current);m.save(directory/'transitions.json',history)
                        m.save(directory/'latest-record.json',r)
                        if r.get('result') or r['phase']=='succeeded':raise ValueError('negative request unexpectedly succeeded')
                        if r['phase']=='failed' and all(current[k]==r[k] for k in ('phase','stage','reason')):break
                    time.sleep(3)
                else:raise TimeoutError('target diagnostic failure deadline')
                assert_projection(metadata,r)
                capture_request(m.get,lambda file,value:m.save(directory/file,value),m.PREFIX,m.SYSTEM,m.USER,name,uid)
                expected_stage='preflight' if case=='preflight' else 'pulling' if case=='pulling' else 'converting'
                assert r['stage']==expected_stage and r['failure']['stage']==expected_stage,(case,r['stage'],r['reason'])
                assert r['attempt']['ordinal']==1 and not r['cycle'].get('nextRetryAt')
                if case!='preflight':
                    assert r['input']['credential']['name']==selected_secret and r['input']['credential']['mode']=='explicit'
                    assert r['attempt'][runtime]['invocation']['builderImage']==v['worker']['builderImage']
                if case=='preflight':assert r['reason']=='UnsupportedConfiguration' and not r['attempt'].get('worker')
                else:
                    assert r['attempt'].get('worker') and r['failure'].get('category')
                    if case=='capacity':assert r['reason']=='InsufficientCapacity'
                    if case=='conversion':assert r['reason'] in ('ConversionFailed','UnsupportedConfiguration')
                logs=command(m.BASE+['-n',m.SYSTEM,'logs','deployment/story14-bootc','--since=60m']).stdout.decode()
                scan(logs)
                events=[e for e in m.get('events',namespace=m.USER)['items'] if e['involvedObject'].get('uid')==uid]
                m.save(directory/'events.json',events)
                assert any(e.get('source',{}).get('component')=='bootc-volume-populator' and e['reason']==r['reason'] for e in events)
                s16.wait_record(uid,lambda x:all(x['cleanup'][k] in ('complete','not-created') for k in ('worker','credentials','scratch')),directory,900)
                results.append(dict(runtime=runtime,case=case,stage=r['stage'],reason=r['reason'],passed=True))
                print('Passed target diagnostics:',runtime,case,flush=True)
        m.save(args.evidence/'result.json',dict(passed=True,simulated=False,cases=results,credentialCanaries='plaintext and base64 in projected metadata, records, events and controller logs',pullingInjection='Well-formed invalid auth scoped to the measured builder repository; valid source registry credentials retained. Live guest failure must still be observed; public-registry rejection is not proven by offline lookup.',outputScope='No target disk-canary proof: partial target output is not independently scanned for this canary; prior target suites do not prove its absence. Kind complete-byte fixture readback is separate simulated evidence.'))


if __name__=='__main__':main()
