#!/usr/bin/env python3
"""Real-controller diagnostics and complete-byte fixture readback; conversion is simulated."""
import base64
import json
import os
from pathlib import Path
import secrets
import subprocess
import sys
import time

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
from cleanup_helpers import deployed_helm_revision, restore_helm_revision
from diagnostic_helpers import diagnostic_run, capture_request


def configure(argv):
    global PREFIX, STATE, SYSTEM, TENANT, RUN, EVIDENCE, VALUES, WAIT, canary, needles, journal, requests
    STATE, SYSTEM, TENANT = argv
    PREFIX = 'bootc-volume-populator.redhat-cop.com/'
    RUN = 'diagnostics-' + secrets.token_hex(5)
    EVIDENCE = Path(STATE)/RUN
    EVIDENCE.mkdir()
    VALUES = json.loads((Path(STATE)/'values.json').read_text())
    WAIT = int(os.environ.get('BOOTC_FIXTURE_WAIT_SECONDS', '600'))
    assert 30 <= WAIT <= 1800
    canary = 'diagnostic-canary-' + secrets.token_hex(24)
    needles = [canary, base64.b64encode(canary.encode()).decode(), base64.b64encode(('diagnostic:'+canary).encode()).decode()]
    journal = []
    requests = []


def save(name, value):
    text = json.dumps(value, indent=2)
    assert not any(n in text for n in needles), 'credential canary leaked; unsafe evidence withheld'
    (EVIDENCE/name).write_text(text+'\n')


def command(args, obj=None):
    result = subprocess.run(args, input=None if obj is None else json.dumps(obj), text=True, capture_output=True, timeout=240)
    journal.append(dict(command=args, exit_code=result.returncode))
    save('commands.json', journal)
    if result.returncode:
        raise RuntimeError('diagnostics command failed; raw output withheld')
    return result.stdout


def kube(*args, obj=None):
    return command(['kubectl', '--request-timeout=30s', *args], obj)


def get(kind, name=None, ns=None):
    ns = SYSTEM if ns is None else ns
    return json.loads(kube('-n', ns, 'get', kind, *([name] if name else []), '-o', 'json'))


def create(obj):
    return json.loads(kube('create', '-f', '-', '-o', 'json', obj=obj))


def wait(check):
    deadline = time.monotonic()+WAIT
    while time.monotonic()<deadline:
        value=check()
        if value:return value
        time.sleep(2)
    raise TimeoutError('diagnostic deadline; resources retained')


def record(uid):
    found=[c for c in get('configmaps')['items'] if c['metadata'].get('labels',{}).get(PREFIX+'request-uid')==uid and c['metadata'].get('labels',{}).get(PREFIX+'component')=='request-state']
    assert len(found)<=1
    if found:
        r=json.loads(found[0]['data']['request.json']);save(uid+'-latest.json',r);return r


def request(suffix, _secret=None):
    name=RUN+'-'+suffix
    create(dict(apiVersion=PREFIX[:-1]+'/v1alpha1',kind='BootcImage',metadata=dict(name=name,namespace=TENANT),spec=dict(image=VALUES['source']['allowedImage'])))
    node=get('nodes')['items'][0]['metadata']['name']
    pvc=create(dict(apiVersion='v1',kind='PersistentVolumeClaim',metadata=dict(name=name,namespace=TENANT,annotations={'volume.kubernetes.io/selected-node':node,'diagnostics.example/preserve':'yes'}),spec=dict(storageClassName='bootc-fixture-csi',accessModes=['ReadWriteOnce'],resources=dict(requests=dict(storage='1Gi')),dataSourceRef=dict(apiGroup=PREFIX[:-1],kind='BootcImage',name=name))))
    requests.append((name,pvc['metadata']['uid']))
    return name,pvc['metadata']['uid']


def phase(uid, expected):
    r=record(uid)
    return r if r and r['phase']==expected else None


def projected(name,r):
    claim=get('pvc',name,TENANT);a=claim['metadata'].get('annotations',{})
    return claim if all(a.get(PREFIX+k)==r[k] for k in ('phase','stage','reason')) else None


def events(uid):
    return [e for e in get('events',ns=TENANT)['items'] if e['involvedObject'].get('uid')==uid and e.get('source',{}).get('component')=='bootc-volume-populator' and e.get('reason') not in ('CleanupPending','CleanupRequired')]


def population_snapshot(uid, expected, reason):
    # Intermediate stage events (Pending, Provisioning, …) are emitted on every
    # trusted ConfigMap revision; this gate counts only the named terminal reason.
    observed=[e for e in events(uid) if e.get('reason')==reason]
    assert len(observed)<=expected, 'extra population transition event'
    assert all(e.get('count')==1 for e in observed), 'unexpected population transition or repeated event'
    if len(observed)!=expected:
        return None
    return sorted((e['metadata']['uid'],e['count']) for e in observed)


def assert_population_events_stable(uid, expected, reason):
    # PVC repair and its event are separate API writes. Wait for that known
    # transition's notification before measuring unchanged observations.
    before=wait(lambda:population_snapshot(uid,expected,reason))
    time.sleep(12)
    after=population_snapshot(uid,expected,reason)
    assert before==after, 'unchanged provider population event spam'


def restore(snapshot, original):
    # Shared helper consumes CompletedProcess-like .stdout, while this script's
    # command API intentionally returns only stdout.
    from types import SimpleNamespace
    restore_helm_revision(lambda args: SimpleNamespace(stdout=command(args)), ['helm'], 'fixture', SYSTEM, snapshot, original)
    save('restoration.json',dict(passed=True,sourceRevision=snapshot['revision'],chart=snapshot['chart'],valuesEqual=True))


def capture():
    failed = False
    for name, uid in requests:
        try:
            capture_request(get, lambda file,value: save(name+'-'+file,value), PREFIX, SYSTEM, TENANT, name, uid)
        except Exception:
            failed = True
    if failed:
        raise RuntimeError('scoped diagnostic capture incomplete')


def run():
    snapshot=deployed_helm_revision(json.loads(command(['helm','history','fixture','-n',SYSTEM,'-o','json'])))
    original=json.loads(command(['helm','get','values','fixture','-n',SYSTEM,'--revision',str(snapshot['revision']),'-o','json']))
    save('original-release.json',snapshot)
    save('original-values.json',original)
    with diagnostic_run(capture, lambda: restore(snapshot, original), lambda result: save('finalization.json', result)):
        command(['helm','upgrade','--install','fixture','charts/bootc-volume-populator','-n',SYSTEM,'-f',str(Path(STATE)/'values.json'),'--wait','--timeout','180s'])
        name,uid=request('missing',RUN+'-absent')
        failed=wait(lambda:phase(uid,'failed'))
        assert failed['stage']=='preflight' and failed['reason']=='CredentialUnavailable'
        assert failed['failure']['stage']=='preflight' and failed['attempt']['ordinal']==1 and not failed['attempt'].get('worker')
        wait(lambda:projected(name,failed))
        wait(lambda:population_snapshot(uid,1,'CredentialUnavailable'))
        # Tenant-forged readiness must be repaired from protected state.
        kube('-n',TENANT,'annotate','pvc',name,PREFIX+'phase=succeeded',PREFIX+'next-retry-at=forged','--overwrite')
        claim=wait(lambda:projected(name,failed))
        assert PREFIX+'next-retry-at' not in claim['metadata']['annotations']
        assert claim['metadata']['annotations']['diagnostics.example/preserve']=='yes'
        assert_population_events_stable(uid,2,'CredentialUnavailable')
        registry=VALUES['source']['allowedImage'].split('/')[0]
        create(dict(apiVersion='v1',kind='Secret',metadata=dict(name=RUN,namespace=TENANT),type='kubernetes.io/dockerconfigjson',stringData={'.dockerconfigjson':json.dumps({'auths':{registry:{'auth':needles[2]}}})}))
        create(dict(apiVersion='rbac.authorization.k8s.io/v1',kind='Role',metadata=dict(name=RUN,namespace=TENANT),rules=[dict(apiGroups=[''],resources=['secrets'],resourceNames=[RUN],verbs=['get'])]))
        create(dict(apiVersion='rbac.authorization.k8s.io/v1',kind='RoleBinding',metadata=dict(name=RUN,namespace=TENANT),roleRef=dict(apiGroup='rbac.authorization.k8s.io',kind='Role',name=RUN),subjects=[dict(kind='ServiceAccount',name='fixture-bootc',namespace=SYSTEM)]))
        time.sleep(3)
        good,guid=request('success',RUN)
        succeeded=wait(lambda:phase(guid,'succeeded'));wait(lambda:projected(good,succeeded))
        assert succeeded['input']['credential']['mode']=='explicit' and succeeded['input']['credential']['name']==RUN
        assert succeeded['stage']=='complete' and succeeded['reason']=='Succeeded' and succeeded['result']['verified']
        # A separate restricted Pod reads every persisted byte and checks the exact
        # deterministic length/hash, including trailing bytes. Exact equality also
        # proves plaintext/base64 canaries are absent from this simulated disk.
        reader=good+'-readback'
        create(dict(apiVersion='v1',kind='Pod',metadata=dict(name=reader,namespace=TENANT),spec=dict(restartPolicy='Never',activeDeadlineSeconds=WAIT,automountServiceAccountToken=False,securityContext=dict(runAsNonRoot=True,runAsUser=65532,runAsGroup=65532,seccompProfile=dict(type='RuntimeDefault')),containers=[dict(name='reader',image=VALUES['worker']['image'],args=['--verify-only','--output','/output/disk.raw'],securityContext=dict(allowPrivilegeEscalation=False,readOnlyRootFilesystem=True,capabilities=dict(drop=['ALL'])),volumeMounts=[dict(name='output',mountPath='/output',readOnly=True)])],volumes=[dict(name='output',persistentVolumeClaim=dict(claimName=good,readOnly=True))])))
        readback=wait(lambda:(lambda p:p if p.get('status',{}).get('phase') in ('Succeeded','Failed') else None)(get('pod',reader,TENANT)))
        assert readback['status']['phase']=='Succeeded'
        save('independent-complete-byte-readback.json',readback)
        capture()
        logs=kube('-n',SYSTEM,'logs','deployment/fixture-bootc','--since=30m')
        assert not any(n in logs for n in needles), 'controller log canary leak'
        save('result.json',dict(passed=True,simulated=True,cases=['preflight','forged-readiness','stale-field-removal','event-idempotency','verified-binding','credential-canaries','independent-complete-byte-readback']))
        print('Simulated diagnostic matrix passed; evidence:',EVIDENCE)


if __name__=='__main__':
    configure(sys.argv[1:])
    run()
