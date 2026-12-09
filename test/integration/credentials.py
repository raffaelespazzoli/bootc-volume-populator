#!/usr/bin/env python3
"""Isolated real-controller credential matrix; never print credential-bearing API errors."""
import base64
import json
import os
from pathlib import Path
import secrets
import subprocess
import socket
import urllib.request
import urllib.error
import sys
import time

state_dir, system, tenant = sys.argv[1:]
run = 'credentials-' + secrets.token_hex(5)
values = json.loads((Path(state_dir) / 'values.json').read_text())
prefix = 'bootc-volume-populator.redhat-cop.com/'
password = 'credential-canary-' + secrets.token_hex(24)
canaries = [password]
worker = values['worker']['image']
controller = 'system:serviceaccount:' + system + ':fixture-bootc'
worker_actor = controller + '-worker'
registry_name = run + '-registry'
registry = registry_name + '.' + system + '.svc.cluster.local:8080'
image = registry + '/fixture:v1'
created_claims = []
wait_seconds = int(os.environ.get('BOOTC_CREDENTIAL_TIMEOUT_SECONDS', '300'))
if not 30 <= wait_seconds <= 1800:
    raise ValueError('credential test wait must be between 30 and 1800 seconds')


def command(args, data=None, expect=True):
    result = subprocess.run(args, input=None if data is None else json.dumps(data), text=True, capture_output=True, timeout=200)
    if expect and result.returncode:
        raise RuntimeError('Command failed (credential-bearing diagnostics suppressed): ' + ' '.join(args[:3]))
    return result


def kube(*args, data=None, expect=True):
    return command(['kubectl', *args], data, expect)


def apply(obj):
    if obj['kind'] == 'Secret':
        kube('apply', '--server-side', '-f', '-', data=obj)
    else:
        kube('apply', '-f', '-', data=obj)


def get(kind, name, namespace=system):
    return json.loads(kube('-n', namespace, 'get', kind, name, '-o', 'json').stdout)


def wait(check, message, seconds=wait_seconds):
    deadline = time.monotonic() + seconds
    while time.monotonic() < deadline:
        value = check()
        if value:
            return value
        time.sleep(2)
    raise RuntimeError(message)


def secret(name, namespace, fmt='json', revision=1, valid=True):
    auth = {'username': 'fixture', 'password': password}
    content = {registry: auth}
    if fmt == 'json':
        content = {'auths': content}
    data = json.dumps(content, indent=revision) if valid else '{}'
    key = '.dockerconfigjson' if fmt == 'json' else '.dockercfg'
    obj = {'apiVersion': 'v1', 'kind': 'Secret', 'metadata': {'name': name, 'namespace': namespace},
           'type': 'kubernetes.io/dockerconfigjson' if fmt == 'json' else 'kubernetes.io/dockercfg',
           'data': {key: base64.b64encode(data.encode()).decode()}}
    apply(obj)


def wait_registry_password():
    with socket.socket() as probe:
        probe.bind(('127.0.0.1', 0))
        port = probe.getsockname()[1]
    forward = subprocess.Popen(['kubectl', '-n', system, 'port-forward', '--address=127.0.0.1',
                                'service/'+registry_name, str(port)+':8080'],
                               stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    opener = urllib.request.build_opener(urllib.request.ProxyHandler({}))
    def accepted():
        if forward.poll() is not None:
            raise RuntimeError('Fixture registry port-forward stopped')
        req = urllib.request.Request('http://127.0.0.1:'+str(port)+'/v2/fixture/manifests/v1')
        req.add_header('Authorization', 'Basic '+base64.b64encode(('fixture:'+password).encode()).decode())
        try:
            with opener.open(req, timeout=5) as response:
                return response.status == 200
        except (urllib.error.URLError, TimeoutError):
            return False
    try:
        wait(accepted, 'Registry did not consume rotated password', seconds=150)
    finally:
        forward.terminate()
        try:
            forward.wait(timeout=10)
        except subprocess.TimeoutExpired:
            forward.kill()
            forward.wait(timeout=10)


def deploy(default=''):
    command(['helm', 'upgrade', '--install', 'fixture', 'charts/bootc-volume-populator', '--namespace', system,
             '-f', str(Path(state_dir) / 'values.json'), '--set', 'source.allowedImage=' + image,
             '--set', 'sourcePullSecretName=' + default, '--wait', '--timeout', '180s'])


def record(claim):
    uid = get('pvc', claim, tenant)['metadata']['uid']
    items = json.loads(kube('-n', system, 'get', 'configmaps', '-l', prefix+'request-uid='+uid, '-o', 'json').stdout)['items']
    return json.loads(items[0]['data']['request.json']) if items else None


def request(suffix, expected='succeeded'):
    name = run + '-' + suffix
    apply({'apiVersion': prefix[:-1]+'/v1alpha1', 'kind': 'BootcImage', 'metadata': {'name': name, 'namespace': tenant}, 'spec': {'image': image}})
    node = json.loads(kube('get', 'nodes', '-o', 'json').stdout)['items'][0]['metadata']['name']
    apply({'apiVersion':'v1','kind':'PersistentVolumeClaim','metadata':{'name':name,'namespace':tenant,'annotations':{'volume.kubernetes.io/selected-node':node}},'spec':{'storageClassName':'bootc-fixture-csi','accessModes':['ReadWriteOnce'],'resources':{'requests':{'storage':'1Gi'}},'dataSourceRef':{'apiGroup':prefix[:-1],'kind':'BootcImage','name':name}}})
    created_claims.append(name)
    def finished():
        r = record(name)
        if r and r['phase'] == 'failed' and expected == 'succeeded':
            raise RuntimeError(suffix + ' failed: ' + r['reason'])
        return r if r and r['phase'] == expected else None
    r = wait(finished, suffix + ' did not finish')
    assert r['cycle']['attemptsStarted'] == 1
    if expected == 'failed':
        assert not r['attempt'].get('worker')
    else:
        assert r['result']['verified'] and r['input']['resolvedDigest'].startswith(registry+'/fixture@sha256:')
        pv = get('pv', r['prime']['pv']['name'])
        assert pv['spec']['claimRef']['uid'] == r['request']['uid']
        apply({'apiVersion':'v1','kind':'Pod','metadata':{'name':name+'-reader','namespace':tenant},'spec':{'restartPolicy':'Never','automountServiceAccountToken':False,'securityContext':{'runAsNonRoot':True,'runAsUser':65532,'runAsGroup':65532,'seccompProfile':{'type':'RuntimeDefault'}},'containers':[{'name':'reader','image':worker,'args':['--verify-only','--output','/output/disk.raw'],'securityContext':{'allowPrivilegeEscalation':False,'readOnlyRootFilesystem':True,'capabilities':{'drop':['ALL']}},'volumeMounts':[{'name':'output','mountPath':'/output','readOnly':True}]}],'volumes':[{'name':'output','persistentVolumeClaim':{'claimName':name,'readOnly':True}}]}})
        kube('-n',tenant,'wait','--for=jsonpath={.status.phase}=Succeeded','pod/'+name+'-reader','--timeout=180s')
    print('Verified credential case: ' + suffix + ' (' + expected + ')', flush=True)
    return r


try:
    apply({'apiVersion':'v1','kind':'Secret','metadata':{'name':registry_name,'namespace':system},'data':{'password':base64.b64encode(password.encode()).decode()}})
    apply({'apiVersion':'v1','kind':'Pod','metadata':{'name':registry_name,'namespace':system,'labels':{'credential-test':run}},'spec':{'automountServiceAccountToken':False,'serviceAccountName':'fixture-bootc-worker','securityContext':{'runAsNonRoot':True,'runAsUser':65532,'runAsGroup':65532,'fsGroup':65532,'seccompProfile':{'type':'RuntimeDefault'}},'containers':[{'name':'registry','image':worker,'args':['--test-registry-listen',':8080','--credentials-directory','/auth'],'securityContext':{'allowPrivilegeEscalation':False,'readOnlyRootFilesystem':True,'capabilities':{'drop':['ALL']}},'readinessProbe':{'httpGet':{'path':'/healthz','port':8080}},'volumeMounts':[{'name':'auth','mountPath':'/auth','readOnly':True}]}],'volumes':[{'name':'auth','secret':{'secretName':registry_name}}]}})
    apply({'apiVersion':'v1','kind':'Service','metadata':{'name':registry_name,'namespace':system},'spec':{'selector':{'credential-test':run},'ports':[{'port':8080,'targetPort':8080}]}})
    kube('-n',system,'wait','--for=condition=Ready','pod/'+registry_name,'--timeout=180s')
    secret(run+'-default', system)
    secret(run+'-invalid', system, valid=False)
    deploy()
    request('anonymous-private', expected='failed')
    deploy(run+'-default')
    request('default-json')
    deploy(run+'-missing')
    missing = request('default-missing', expected='failed')
    assert missing['reason'] in ('CredentialUnavailable', 'CredentialRejected')
    deploy(run+'-invalid')
    invalid = request('default-invalid', expected='failed')
    assert invalid['reason'] == 'CredentialUnavailable'
    password = 'credential-canary-' + secrets.token_hex(24)
    canaries.append(password)
    apply({'apiVersion':'v1','kind':'Secret','metadata':{'name':registry_name,'namespace':system},'data':{'password':base64.b64encode(password.encode()).decode()}})
    wait_registry_password()
    print('Registry requires the rotated password; new PVCs must consume updated credentials.', flush=True)
    secret(run+'-default', system, revision=2)
    kube('-n',system,'rollout','restart','deployment/fixture-bootc')
    kube('-n',system,'rollout','status','deployment/fixture-bootc','--timeout=180s')
    deploy(run+'-default')
    request('rotated-default')
    secret(run+'-default-legacy', system, 'legacy')
    deploy(run+'-default-legacy')
    request('default-legacy')
    for actor in [controller, worker_actor]:
        denied = kube('--as='+actor, '-n', tenant, 'get', 'secret', run+'-default', expect=False)
        assert denied.returncode
    assert kube('--as='+controller, '-n', system, 'get', 'secrets', expect=False).returncode
    get('secret', run+'-default')
    for args in [('-n',system,'get','configmaps','-o','json'),('-n',tenant,'get','pvc','-o','json'),('get','events','-A','-o','json'),('-n',system,'logs','deployment/fixture-bootc')]:
        output = kube(*args).stdout
        for canary in canaries:
            assert canary not in output and base64.b64encode(canary.encode()).decode() not in output
    print('Credential matrix passed: anonymous/default formats, missing/invalid default, rotation/restart, frozen digests and canary checks.')

finally:
    command(['helm','upgrade','--install','fixture','charts/bootc-volume-populator','--namespace',system,'-f',str(Path(state_dir)/'values.json'),'--wait','--timeout','180s'])
