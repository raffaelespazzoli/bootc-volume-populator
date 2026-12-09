#!/usr/bin/env python3
"""Real-controller kind cleanup, isolated admission faults and operator recovery.

Simulated fixture bytes only. All destructive operator actions use exact UIDs;
no production fault switch, unrelated resource mutation or force deletion.
"""
import copy
import json
import os
from pathlib import Path
import secrets
import subprocess
import sys
import time

PREFIX = 'bootc-volume-populator.redhat-cop.com/'
STATE, SYSTEM, TENANT = sys.argv[1:]
ROOT = Path(__file__).resolve().parents[2]
sys.path.insert(0,str(ROOT/"test"))
from cleanup_helpers import protected_secrets, assert_secrets_unchanged, finish_cleanup, harmless_replacement_pod, retry_conditional_delete, delete_path, secret_inventory
RUN = 'cleanup-' + secrets.token_hex(5)
EVIDENCE = Path(STATE) / RUN
EVIDENCE.mkdir()
VALUES = json.loads((Path(STATE)/'values.json').read_text())
WAIT = int(os.environ.get('BOOTC_FIXTURE_WAIT_SECONDS', '600'))
assert 30 <= WAIT <= 1800
journal = []
policies = []


def save(name, value):
    (EVIDENCE/name).write_text(json.dumps(value, indent=2)+'\n')


def command(args, obj=None, check=True):
    result = subprocess.run(args, input=None if obj is None else json.dumps(obj), text=True,
                            capture_output=True, timeout=240)
    journal.append(dict(command=args, exit_code=result.returncode))
    save('commands.json', journal)
    if check and result.returncode:
        raise RuntimeError('command failed: '+' '.join(args[:5]))
    return result


def kube(*args, obj=None, check=True):
    return command(['kubectl', '--request-timeout=30s', *args], obj, check)


def get(kind, name=None, ns=SYSTEM):
    return json.loads(kube('-n', ns, 'get', kind, *([name] if name else []), '-o', 'json').stdout)


def create(obj):
    return json.loads(kube('create', '-f', '-', '-o', 'json', obj=obj).stdout)


def delete_exact(kind, obj):
    meta = obj['metadata']; ns = meta.get('namespace')
    path = '/api/v1/'+('namespaces/'+ns+'/' if ns else '')+kind+'/'+meta['name']
    kube('delete', '--raw', path, '-f', '-', obj=dict(apiVersion='v1', kind='DeleteOptions',
         preconditions=dict(uid=meta['uid'], resourceVersion=meta['resourceVersion'])))


def delete_after_fault_removal(kind, original):
    outcomes = []
    meta = original['metadata']
    def report(category):
        outcomes.append(category)
        save('conditional-delete-outcomes.json', outcomes)
    def read():
        result = kube('-n', meta['namespace'], 'get', kind, meta['name'], '--ignore-not-found', '-o', 'json')
        return json.loads(result.stdout) if result.stdout.strip() else None
    def remove(current):
        fresh = current['metadata']
        return kube('delete', '--raw', delete_path(kind, current), '-f', '-', check=False,
            obj=dict(apiVersion='v1', kind='DeleteOptions',
                preconditions=dict(uid=fresh['uid'], resourceVersion=fresh['resourceVersion'])))
    retry_conditional_delete(original, read, remove, lambda: time.sleep(2), report)


def wait(check):
    until = time.monotonic()+WAIT
    while time.monotonic() < until:
        value = check()
        if value:
            return value
        time.sleep(2)
    raise TimeoutError('cleanup observation deadline; resources retained')


def record(uid):
    found = [cm for cm in get('configmaps')['items'] if cm['metadata'].get('labels', {}).get(PREFIX+'request-uid') == uid and cm['metadata'].get('labels', {}).get(PREFIX+'component') == 'request-state']
    assert len(found) <= 1
    if not found:
        return None
    r = json.loads(found[0]['data']['request.json'])
    save(uid+'-latest.json', r)
    return r


def ready(uid, predicate):
    r = record(uid)
    return r if r and predicate(r) else None


def clean(r):
    return all(r['cleanup'][key] in ('complete', 'not-created') for key in ('worker', 'scratch', 'credentials'))


def request(suffix, image=None):
    name = RUN+'-'+suffix
    create(dict(apiVersion=PREFIX[:-1]+'/v1alpha1', kind='BootcImage', metadata=dict(name=name, namespace=TENANT), spec=dict(image=image or VALUES['source']['allowedImage'])))
    node = get('nodes')['items'][0]['metadata']['name']
    pvc = create(dict(apiVersion='v1', kind='PersistentVolumeClaim', metadata=dict(name=name, namespace=TENANT, annotations={'volume.kubernetes.io/selected-node':node}), spec=dict(storageClassName='bootc-fixture-csi', accessModes=['ReadWriteOnce'], resources=dict(requests=dict(storage='1Gi')), dataSourceRef=dict(apiGroup=PREFIX[:-1], kind='BootcImage', name=name))))
    return name, pvc['metadata']['uid']


def fault(name, request_name):
    # DELETE denial is limited to provider worker Pods for one unique request.
    policy = dict(apiVersion='admissionregistration.k8s.io/v1', kind='ValidatingAdmissionPolicy', metadata=dict(name=name), spec=dict(failurePolicy='Fail', matchConstraints=dict(resourceRules=[dict(apiGroups=[''], apiVersions=['v1'], operations=['DELETE'], resources=['pods'])]), matchConditions=[dict(name='exact-test-request', expression='request.namespace == '+json.dumps(SYSTEM)+' && has(oldObject.metadata.annotations) && '+json.dumps(PREFIX+'request-name')+' in oldObject.metadata.annotations && oldObject.metadata.annotations['+json.dumps(PREFIX+'request-name')+'] == '+json.dumps(request_name))], validations=[dict(expression='false', message='isolated cleanup test delete failure')]))
    create(policy)
    policies.append(name)
    create(dict(apiVersion='admissionregistration.k8s.io/v1', kind='ValidatingAdmissionPolicyBinding', metadata=dict(name=name), spec=dict(policyName=name, validationActions=['Deny'])))
    # Let admission watches converge before creating the selected request.
    time.sleep(3)


def release_fault(name):
    try:
        kube('delete', 'validatingadmissionpolicybinding', name, '--ignore-not-found')
    finally:
        kube('delete', 'validatingadmissionpolicy', name, '--ignore-not-found')
    if name in policies:
        policies.remove(name)


def restart():
    kube('-n', SYSTEM, 'rollout', 'restart', 'deployment/fixture-bootc')
    kube('-n', SYSTEM, 'rollout', 'status', 'deployment/fixture-bootc', '--timeout=180s')


def verify_output(name):
    reader = RUN+'-reader-'+secrets.token_hex(3)
    create(dict(apiVersion='v1', kind='Pod', metadata=dict(name=reader, namespace=TENANT), spec=dict(restartPolicy='Never', automountServiceAccountToken=False, securityContext=dict(runAsNonRoot=True, runAsUser=65532, runAsGroup=65532, seccompProfile=dict(type='RuntimeDefault')), containers=[dict(name='verify', image=VALUES['worker']['image'], args=['--verify-only','--output','/output/disk.raw'], securityContext=dict(allowPrivilegeEscalation=False, readOnlyRootFilesystem=True, capabilities=dict(drop=['ALL'])), volumeMounts=[dict(name='output', mountPath='/output', readOnly=True)])], volumes=[dict(name='output', persistentVolumeClaim=dict(claimName=name, readOnly=True))])))
    terminal = wait(lambda: (lambda p: p if p.get('status', {}).get('phase') in ('Succeeded','Failed') else None)(get('pod', reader, TENANT)))
    assert terminal['status']['phase'] == 'Succeeded'
    save(reader+'.json', terminal)
    delete_exact('pods', terminal)


original = json.loads(command(['helm','get','values','fixture','-n',SYSTEM,'-o','json']).stdout)
save('original-values.json', original)
records=[json.loads(cm['data']['request.json']) for cm in get('configmaps')['items']
         if cm['metadata'].get('labels',{}).get(PREFIX+'component')=='request-state'
         and cm['metadata'].get('labels',{}).get(PREFIX+'installation-id')==original['installationId']]
protected=protected_secrets([secret for ns in (SYSTEM,TENANT) for secret in get('secrets',ns=ns)['items']],records,helm_release=(SYSTEM,'fixture'))
save('protected-secret-inventory.json',secret_inventory(protected))
try:
    command(['helm','upgrade','--install','fixture',str(ROOT/'charts/bootc-volume-populator'),'-n',SYSTEM,'-f',str(Path(STATE)/'values.json'),'--wait','--timeout','180s'])
    # Verified output is preserved through repeated DELETE denial and restart.
    fault(RUN+'-deny', RUN+'-verified')
    name, uid = request('verified')
    verified = wait(lambda: ready(uid, lambda r: (r.get('result') or {}).get('verified')))
    writer = get('pod', verified['attempt']['worker']['name'])
    denied = kube('-n',SYSTEM,'delete','pod',writer['metadata']['name'],'--wait=false',check=False)
    assert denied.returncode != 0 and 'isolated cleanup test delete failure' in denied.stderr, 'isolated admission fault was not effective'
    save('verified-before-restart.json', verified)
    restart()
    current = wait(lambda: ready(uid, lambda r:r.get('result') == verified['result']))
    assert current['attempt']['sequence'] == verified['attempt']['sequence']
    release_fault(RUN+'-deny')
    completed = wait(lambda: ready(uid, lambda r:r['phase']=='succeeded' and clean(r)))
    assert completed['result'] == verified['result']
    verify_output(name)
    restart()
    verify_output(name)
    save('completed-preserved.json', record(uid))

    # Isolated fixture entrypoint waits before executing the unchanged fixture
    # binary. It never writes output before the real controller stops it.
    build = EVIDENCE/'hold-image'; build.mkdir()
    # Hold longer than the maximum 1800-second cleanup observation window so
    # abandonment must exercise SIGTERM rather than natural fixture completion.
    (build/'main.go').write_text('package main\nimport("os";"os/signal";"syscall";"time")\nfunc main(){c:=make(chan os.Signal,1);signal.Notify(c,syscall.SIGTERM,syscall.SIGINT);select{case <-c:os.Exit(143);case <-time.After(3600*time.Second):};if syscall.Exec("/fixture-worker",append([]string{"/fixture-worker"},os.Args[1:]...),os.Environ())!=nil{os.Exit(1)}}\n')
    command(['env','CGO_ENABLED=0','go','build','-trimpath','-o',str(build/'hold'),str(build/'main.go')])
    (build/'Dockerfile').write_text('FROM '+VALUES['worker']['image']+'\nCOPY --chmod=0555 hold /hold\nENTRYPOINT ["/hold"]\n')
    tag='localhost:5001/cleanup-fixture:'+RUN
    command(['podman','build','--tls-verify=false','-t',tag,str(build)])
    command(['podman','push','--tls-verify=false','--digestfile',str(build/'digest'),tag])
    slow=copy.deepcopy(VALUES);slow['worker']['image']='localhost:5001/cleanup-fixture@'+(build/'digest').read_text().strip()
    save('slow-values.json',slow)
    command(['helm','upgrade','--install','fixture',str(ROOT/'charts/bootc-volume-populator'),'-n',SYSTEM,'-f',str(EVIDENCE/'slow-values.json'),'--wait','--timeout','180s'])
    live_name,live_uid=request('running')
    live=wait(lambda:ready(live_uid,lambda r:bool(r.get('attempt',{}).get('worker'))))
    writer=wait(lambda:(lambda p:p if p.get('status',{}).get('phase')=='Running' else None)(get('pod',live['attempt']['worker']['name'])))
    source=get('bootcimage',live_name,TENANT)
    kube('delete','--raw','/apis/'+PREFIX[:-1]+'/v1alpha1/namespaces/'+TENANT+'/bootcimages/'+live_name,'-f','-',obj=dict(apiVersion='v1',kind='DeleteOptions',preconditions=dict(uid=source['metadata']['uid'],resourceVersion=source['metadata']['resourceVersion'])))
    time.sleep(8)
    still=record(live_uid)
    assert still['attempt']['worker']==live['attempt']['worker'] and not still['attempt'].get('stopRequestedAt'), 'source deletion cancelled admitted work'
    delete_exact('persistentvolumeclaims',get('pvc',live_name,TENANT))
    restart()
    stopped=wait(lambda:ready(live_uid,lambda r:clean(r)))
    assert stopped['attempt'].get('stopRequestedAt') and stopped['attempt'].get('writersStoppedAt')
    assert stopped['attempt']['sequence']==live['attempt']['sequence'] and not stopped.get('result')
    save('running-abandoned.json',stopped)
    command(['helm','upgrade','--install','fixture',str(ROOT/'charts/bootc-volume-populator'),'-n',SYSTEM,'-f',str(Path(STATE)/'values.json'),'--wait','--timeout','180s'])

    # The same-name replacement verifies an absent path with no storage mounts.
    # The prime may already be Lost after handoff; disk readback is covered above.
    fault(RUN+'-stale',RUN+'-stale')
    stale_name,stale_uid=request('stale')
    stale=wait(lambda:ready(stale_uid,lambda r:bool(r.get('result')) and bool(r['attempt'].get('writersStoppedAt'))))
    wait(lambda:PREFIX+'retain-writer' not in get('pod',stale['attempt']['worker']['name'])['metadata'].get('finalizers',[]))
    command(['kubectl','-n',SYSTEM,'scale','deployment/fixture-bootc','--replicas=0'])
    try:
        wait(lambda:all(p['metadata'].get('labels',{}).get('app.kubernetes.io/name')!='bootc-volume-populator' for p in get('pods')['items']))
        release_fault(RUN+'-stale')
        old=get('pod',stale['attempt']['worker']['name'])
        delete_after_fault_removal('pods',old)
        wait(lambda:all(p['metadata']['uid']!=old['metadata']['uid'] for p in get('pods')['items']))
        foreign=harmless_replacement_pod(old)
        foreign=create(foreign)
        assert foreign['metadata']['uid']!=old['metadata']['uid']
    finally:
        kube('-n',SYSTEM,'scale','deployment/fixture-bootc','--replicas=1')
        kube('-n',SYSTEM,'rollout','status','deployment/fixture-bootc','--timeout=180s')
    diagnosed=wait(lambda:ready(stale_uid,lambda r:(r.get('cleanupDiagnostic') or {}).get('reason')=='ResourceIdentityMismatch' and (r['cleanupDiagnostic'].get('resource') or {}).get('uid')==foreign['metadata']['uid']))
    assert diagnosed['result']==stale['result'] and diagnosed['cleanup']['scratch']!='complete'
    assert get('pvc',stale['attempt']['scratch']['name'])['metadata']['uid']==stale['attempt']['scratch']['uid']
    assert get('pod',foreign['metadata']['name'])['metadata']['uid']==foreign['metadata']['uid']
    save('stale-preserved.json',diagnosed)
    terminal=wait(lambda:(lambda p:p if p.get('status',{}).get('phase') in ('Succeeded','Failed') else None)(get('pod',foreign['metadata']['name'])))
    assert terminal['status']['phase']=='Failed', 'absent-path verifier must fail harmlessly'
    delete_exact('pods',terminal)
    wait(lambda:ready(stale_uid,lambda r:r['phase']=='succeeded' and clean(r)))

    # Missing source blocks the library's normal failed cleanup; the observer
    # retains exact storage obligations independently of provider completion.
    failed_name, failed_uid = request('failed', 'registry.invalid/unsupported:v1')
    failed = wait(lambda: ready(failed_uid, lambda r:r['phase']=='failed' and clean(r)))
    source = get('bootcimage', failed_name, TENANT)
    kube('delete','--raw','/apis/'+PREFIX[:-1]+'/v1alpha1/namespaces/'+TENANT+'/bootcimages/'+failed_name,'-f','-',obj=dict(apiVersion='v1',kind='DeleteOptions',preconditions=dict(uid=source['metadata']['uid'],resourceVersion=source['metadata']['resourceVersion'])))
    delete_exact('persistentvolumeclaims', get('pvc', failed_name, TENANT))
    retained = wait(lambda: ready(failed_uid, lambda r:r.get('cleanupDiagnostic',{}).get('reason') in ('LibraryPrimeRetained','LibraryFinalizerRetained')))
    save('operator-before.json', retained)
    # Operator procedure is intentionally confined to this failed isolated PVC.
    prime = get('pvc', retained['prime']['name'])
    assert prime['metadata']['uid'] == retained['prime']['uid'] and not retained.get('result')
    assert clean(retained)
    delete_exact('persistentvolumeclaims', prime)
    wait(lambda: all(p['metadata']['uid'] != prime['metadata']['uid'] for p in get('pvc')['items']))
    claim = get('pvc', failed_name, TENANT)
    assert claim['metadata']['uid'] == failed_uid and claim['metadata'].get('deletionTimestamp')
    finalizers = [f for f in claim['metadata'].get('finalizers', []) if f != PREFIX+'populate-target-protection']
    kube('-n',TENANT,'patch','pvc',failed_name,'--type=json','-p',json.dumps([dict(op='test',path='/metadata/uid',value=failed_uid),dict(op='test',path='/metadata/resourceVersion',value=claim['metadata']['resourceVersion']),dict(op='replace',path='/metadata/finalizers',value=finalizers)]))
    wait(lambda: record(failed_uid) is None)
    # Assert Kubernetes PV object absence; this does not prove backend deletion.
    remaining_volumes = [{'name':p['metadata']['name'],'uid':p['metadata']['uid'],'reclaimPolicy':p['spec'].get('persistentVolumeReclaimPolicy')} for p in get('pv')['items'] if p['spec'].get('claimRef',{}).get('uid') in (failed_uid,prime['metadata']['uid'])]
    save('remaining-volumes.json', remaining_volumes)
    assert not remaining_volumes, 'Request retired while linked PV objects remain'
    assert_secrets_unchanged(protected,[secret for ns in (SYSTEM,TENANT) for secret in get('secrets',ns=ns)['items']],report=lambda failures:save('protected-secret-mismatches.json',failures))
    save('result.json',dict(passed=True,scope='kind simulated fixture',cases=['verified-delete-error-restart-readback','running-abandonment','source-deletion-preserves-admitted-work','stale-identity-readonly-replacement','failed-source-deletion','operator-library-recovery-retirement'],protectedSecretCount=len(protected)))
    print('Cleanup evidence:',EVIDENCE,flush=True)
finally:
    def diagnostics():
        for kind in ('pods','pvc','configmaps'):
            result=kube('-n',SYSTEM,'get',kind,'-o','json',check=False)
            if result.returncode==0:
                save('final-'+kind+'.json',json.loads(result.stdout))
    def restore():
        command(['helm','upgrade','--install','fixture',str(ROOT/'charts/bootc-volume-populator'),'-n',SYSTEM,'-f',str(EVIDENCE/'original-values.json'),'--wait','--timeout','180s'])
    finish_cleanup(diagnostics,[lambda name=name:release_fault(name) for name in list(policies)],restore)
