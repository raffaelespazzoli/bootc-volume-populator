#!/usr/bin/env python3
"""Isolated target experiment; no production controller or automatic reclamation."""
import argparse
import copy
import json
import re
import subprocess
import sys
import time
import uuid
from pathlib import Path
import yaml

NS = 'bootc-volume-upload'
TENANT = 'bootc-volume-upload-test'
LABEL = 'bootc-volume-populator.redhat-cop.com/prototype-run'
CREATE_TOKEN = LABEL + '-create-token'
HERE = Path(__file__).resolve().parent


def require(value, message):
    if not value:
        raise ValueError(message)


def command(args, *, data=None, timeout=60):
    result = subprocess.run(args, input=data, text=True, capture_output=True, timeout=timeout)
    if result.returncode:
        # Inputs are restricted to public images; never include client credentials.
        raise RuntimeError(f'{args[0]} {args[1]} exited {result.returncode}: {result.stderr[-2000:]}')
    return result.stdout


def kubectl(args, *words, obj=None):
    text = command(['kubectl', '--context', args.context, '--request-timeout=30s', *words],
                   data=json.dumps(obj) if obj is not None else None)
    return json.loads(text) if text.strip() else None


def validate(args):
    require(args.context == 'etl7', 'explicit context must be etl7')
    for value, name in [(args.source, 'test'), (args.worker, 'worker')]:
        require(re.fullmatch(r'quay\.io/raffaelespazzoli/bootc-volume-upload-' + name + r'@sha256:[a-f0-9]{64}', value or ''),
                f'{name} image must be the approved Quay repository pinned by sha256')
    require(1 <= args.timeout <= 7200, 'timeout must be between 1 and 7200 seconds')
    require(str(uuid.UUID(args.run_id)) == args.run_id, 'run-id must be canonical UUID')


def preflight(args):
    validate(args)
    cv = kubectl(args, 'get', 'clusterversion', 'version', '-o', 'json')
    version = cv['status']['desired']['version']
    require(version.startswith('4.22.'), 'OpenShift 4.22 required')
    history = cv['status'].get('history', [])
    require(history and history[0].get('state') == 'Completed' and history[0].get('version') == version, 'cluster version rollout is incomplete')
    hco = kubectl(args, 'get', 'hyperconverged', '-A', '-o', 'json')['items']
    versions = [v['version'] for h in hco for v in h.get('status', {}).get('versions', []) if v['name'] == 'operator']
    require(versions and all(v.startswith('4.22.') for v in versions), 'Virtualization 4.22 evidence required')
    nodes = kubectl(args, 'get', 'nodes', '-o', 'json')['items']
    require(any(n['status']['nodeInfo']['architecture'] == 'amd64' for n in nodes), 'amd64 node required')
    storage = kubectl(args, 'get', 'storageclass', 'ontap-san', '-o', 'json')
    require(storage['provisioner'] == 'csi.trident.netapp.io', 'unexpected ontap-san provisioner')
    for image in [args.source, args.worker]:
        info = json.loads(command(['skopeo', 'inspect', '--no-creds', '--override-arch', 'amd64', 'docker://' + image], timeout=180))
        require(info['Architecture'] == 'amd64', 'image must support amd64')
        if image == args.source:
            require(info.get('Labels', {}).get('containers.bootc') == '1', 'source lacks bootc image metadata')
    return {'openshift': version, 'virtualization': versions, 'storageClass': storage,
            'nodes': [{'name': n['metadata']['name'], 'info': n['status']['nodeInfo']} for n in nodes],
            'source': args.source, 'worker': args.worker, 'context': args.context}


def namespace_mcs(namespace):
    value = namespace.get('metadata', {}).get('annotations', {}).get('openshift.io/sa.scc.mcs', '')
    require(re.fullmatch(r's0:c[0-9]+,c[0-9]+', value), 'namespace MCS missing or invalid')
    return value


def security(pod, *, converter=True):
    spec = pod['spec']
    require(spec.get('hostUsers') is False, 'pod user namespace required')
    require(spec.get('automountServiceAccountToken') is False, 'worker token forbidden')
    require(not any(spec.get(k) for k in ['hostNetwork', 'hostPID', 'hostIPC', 'shareProcessNamespace']), 'host namespace forbidden')
    require(spec.get('restartPolicy') == 'Never', 'restart policy must be Never')
    require(not spec.get('initContainers') and not spec.get('ephemeralContainers'), 'extra containers forbidden')
    require(len(spec['containers']) == 1, 'exactly one worker required')
    sec = spec['securityContext']
    require(set(sec) <= {'runAsNonRoot', 'runAsUser', 'runAsGroup', 'fsGroup', 'supplementalGroups',
                         'seLinuxOptions', 'seccompProfile', 'supplementalGroupsPolicy', 'fsGroupChangePolicy'}, 'unknown pod security setting')
    require(sec.get('supplementalGroupsPolicy', 'Merge') in ['Merge', 'Strict'], 'unapproved group policy')
    require(sec.get('fsGroupChangePolicy', 'Always') in ['Always', 'OnRootMismatch'], 'unapproved fsGroup policy')
    require(sec.get('runAsNonRoot') is True and sec.get('runAsUser') == 1000, 'only approved UID1000 allowed')
    require(sec.get('runAsGroup') == 1000 and sec.get('fsGroup') == 1000 and sec.get('supplementalGroups') == [1000], 'unapproved groups')
    require(not sec.get('sysctls') and not sec.get('windowsOptions'), 'unapproved pod security setting')
    seccomp = {'type': 'Unconfined' if converter else 'RuntimeDefault'}
    require(sec.get('seccompProfile') == seccomp, 'unapproved seccomp')
    selinux = sec.get('seLinuxOptions', {})
    require(set(selinux) == {'type', 'level'} and selinux['type'] == ('container_engine_t' if converter else 'container_t')
            and re.fullmatch(r's0:c[0-9]+,c[0-9]+', selinux['level']), 'unapproved SELinux profile')
    for vol in spec['volumes']:
        require(set(vol) == {'name', 'persistentVolumeClaim'}, 'only request PVC volumes allowed')
    c = spec['containers'][0]
    require(not c.get('volumeDevices') and not c.get('ports'), 'devices or ports not approved')
    require(not c.get('restartPolicy'), 'container restart forbidden')
    cs = c['securityContext']
    require(set(cs) <= {'privileged', 'allowPrivilegeEscalation', 'readOnlyRootFilesystem', 'capabilities',
                        'procMount', 'runAsUser', 'runAsGroup', 'runAsNonRoot', 'seccompProfile', 'seLinuxOptions'}, 'unknown container security setting')
    require(cs.get('privileged') is False and cs.get('allowPrivilegeEscalation') is converter, 'unsafe privilege profile')
    require(cs.get('readOnlyRootFilesystem') is True, 'root filesystem must be read only')
    caps = {'drop': ['ALL'], 'add': ['SETUID', 'SETGID']} if converter else {'drop': ['ALL']}
    require(cs.get('capabilities') == caps, 'additional capabilities not approved')
    for key in ['runAsUser', 'runAsGroup', 'runAsNonRoot', 'seccompProfile', 'seLinuxOptions']:
        require(cs.get(key, sec[key]) == sec[key], 'container security override is not approved')
    require(cs.get('procMount', 'Default') == ('Unmasked' if converter else 'Default'), 'unapproved proc mount')
    require(not cs.get('windowsOptions'), 'unapproved container security setting')
    for mount in c.get('volumeMounts', []):
        require(mount.get('mountPropagation', 'None') == 'None', 'mount propagation forbidden')


def security_resources(meta, mcs, *, converter):
    name = meta['name']
    selinux = {'type': 'container_engine_t' if converter else 'container_t', 'level': mcs}
    scc = {'apiVersion': 'security.openshift.io/v1', 'kind': 'SecurityContextConstraints',
           'metadata': {k: v for k, v in meta.items() if k != 'namespace'},
           'allowHostDirVolumePlugin': False, 'allowHostIPC': False, 'allowHostNetwork': False,
           'allowHostPID': False, 'allowHostPorts': False, 'allowPrivilegedContainer': False,
           'allowPrivilegeEscalation': converter, 'defaultAllowPrivilegeEscalation': converter,
           'allowedCapabilities': ['SETUID', 'SETGID'] if converter else [],
           'defaultAddCapabilities': [], 'requiredDropCapabilities': ['ALL'],
           'readOnlyRootFilesystem': True, 'userNamespaceLevel': 'RequirePodLevel',
           'runAsUser': {'type': 'MustRunAs', 'uid': 1000},
           'fsGroup': {'type': 'MustRunAs', 'ranges': [{'min': 1000, 'max': 1000}]},
           'supplementalGroups': {'type': 'MustRunAs', 'ranges': [{'min': 1000, 'max': 1000}]},
           'seLinuxContext': {'type': 'MustRunAs', 'seLinuxOptions': selinux},
           'seccompProfiles': ['unconfined'] if converter else ['runtime/default'],
           'volumes': ['persistentVolumeClaim'], 'users': [], 'groups': []}
    sa = {'apiVersion': 'v1', 'kind': 'ServiceAccount', 'metadata': copy.deepcopy(meta), 'automountServiceAccountToken': False}
    role = {'apiVersion': 'rbac.authorization.k8s.io/v1', 'kind': 'Role', 'metadata': copy.deepcopy(meta),
            'rules': [{'apiGroups': ['security.openshift.io'], 'resources': ['securitycontextconstraints'],
                       'resourceNames': [name], 'verbs': ['use']}]}
    binding = {'apiVersion': 'rbac.authorization.k8s.io/v1', 'kind': 'RoleBinding', 'metadata': copy.deepcopy(meta),
               'roleRef': {'apiGroup': 'rbac.authorization.k8s.io', 'kind': 'Role', 'name': name},
               'subjects': [{'kind': 'ServiceAccount', 'name': name, 'namespace': NS}]}
    return [scc, sa, role, binding]


def manifests(args):
    mcs = args.mcs
    namespace_mcs({"metadata": {"annotations": {"openshift.io/sa.scc.mcs": mcs}}})
    short = args.run_id[:8]
    base = 'converter-' + short
    meta = lambda name: {'name': name, 'namespace': NS, 'labels': {LABEL: args.run_id}}
    resources = security_resources(meta(base), mcs, converter=True)
    resources += security_resources(meta(base + '-verify'), mcs, converter=False)
    claims = []
    for role, size in [('scratch', '40Gi'), ('output', '20Gi')]:
        claims.append({'apiVersion': 'v1', 'kind': 'PersistentVolumeClaim', 'metadata': meta(base + '-' + role),
                       'spec': {'accessModes': ['ReadWriteOnce'], 'volumeMode': 'Filesystem', 'storageClassName': 'ontap-san',
                                'resources': {'requests': {'storage': size}}}})
    pod = yaml.safe_load((HERE / 'converter-worker.yaml').read_text())
    pod['metadata'] = meta(base)
    pod['metadata']['annotations'] = {'openshift.io/required-scc': base}
    spec = pod['spec']; spec['serviceAccountName'] = base; spec['activeDeadlineSeconds'] = args.timeout
    spec['securityContext']['seLinuxOptions']['level'] = mcs
    spec['containers'][0]['image'] = args.worker
    spec['containers'][0]['env'] = [{'name': 'SOURCE_IMAGE', 'value': args.source}, {'name': 'RUN_ID', 'value': args.run_id}]
    for vol in spec['volumes']:
        vol['persistentVolumeClaim']['claimName'] = base + '-' + vol['name']
    security(pod)
    return [*resources, *claims, pod]


def admitted_matches(actual, expected, *, converter=True):
    security(actual, converter=converter)
    annotations = actual['metadata'].get('annotations', {})
    required = expected['metadata']['annotations']['openshift.io/required-scc']
    require(annotations.get('openshift.io/scc') == required and annotations.get('openshift.io/required-scc') == required,
            'unexpected admitted SCC')
    require(actual['spec']['securityContext']['seLinuxOptions'] == expected['spec']['securityContext']['seLinuxOptions'],
            'admission changed namespace SELinux MCS')
    for key in ['volumes', 'serviceAccountName', 'hostUsers', 'activeDeadlineSeconds']:
        require(actual['spec'][key] == expected['spec'][key], 'admission changed storage or identity')
    a, e = actual['spec']['containers'][0], expected['spec']['containers'][0]
    for key in ['args', 'envFrom', 'lifecycle', 'workingDir']:
        require(a.get(key) == e.get(key), 'admission changed worker execution')
    for key in ['image', 'command', 'env', 'volumeMounts', 'resources', 'terminationMessagePath', 'terminationMessagePolicy']:
        require(a[key] == e[key], 'admission changed worker invocation')


def save(directory, name, obj):
    (directory / name).write_text(json.dumps(obj, indent=2) + '\n')


def wait_terminal(fetch, timeout, sleep=time.sleep, clock=time.monotonic):
    deadline = clock() + timeout
    while clock() < deadline:
        pod = fetch()
        if pod.get('status', {}).get('phase') in ['Succeeded', 'Failed']:
            return pod
        sleep(min(3, max(0, deadline - clock())))
    raise TimeoutError('bounded worker observation expired; output remains unaccepted')


def unique_object(pairs):
    obj = {}
    for key, value in pairs:
        require(key not in obj, 'duplicate result key')
        obj[key] = value
    return obj


def accepted(pod):
    require(pod['status']['phase'] == 'Succeeded', 'worker did not succeed')
    states = pod['status'].get('containerStatuses', [])
    require(len(states) == 1, 'missing worker termination evidence')
    term = states[0].get('state', {}).get('terminated', {})
    require(term.get('exitCode') == 0, 'worker exit was not zero')
    msg = term.get('message', '')
    require(len(msg.encode()) <= 2048, 'oversized worker result')
    require(json.loads(msg, object_pairs_hook=unique_object) == {'schemaVersion': 1, 'outcome': 'succeeded', 'stage': 'verifying', 'category': 'Success'}, 'unverified worker result')


def diagnostic_errors(directory, name, errors):
    """Persist only safe error types; evidence failures never mask the operation."""
    if errors:
        try:
            save(directory, name + '-diagnostic-errors.json', errors)
        except OSError:
            print('Diagnostic persistence failed', file=sys.stderr)


def observe(args, directory, name, *, converter=True):
    fetch = lambda: kubectl(args, '-n', NS, 'get', 'pod', name, '-o', 'json')
    try:
        pod = wait_terminal(fetch, args.timeout + 60)
    finally:
        # Independent captures: a failed endpoint must not suppress the others.
        # Keep the terminal observation and primary exception, never read Secrets.
        captures = [
            ('pod', lambda: save(directory, name + '-admitted.json', fetch())),
            ('events', lambda: save(directory, name + '-events.json', kubectl(
                args, '-n', NS, 'get', 'events', '--field-selector',
                'involvedObject.name=' + name, '-o', 'json'))),
            ('logs', lambda: (directory / (name + '.log')).write_text(command([
                'kubectl', '--context', args.context, '--request-timeout=30s',
                '-n', NS, 'logs', name, '--tail=-1', '--limit-bytes=1048576']))),
        ]
        errors = []
        for operation, capture in captures:
            try:
                capture()
            except Exception as error:
                errors.append(dict(operation=operation, errorType=type(error).__name__))
        diagnostic_errors(directory, name, errors)
    security(pod, converter=converter)
    return pod


def create_tracked(args, directory, obj, inventory):
    """Recover lost create replies only with fresh invocation ownership proof."""
    submitted = copy.deepcopy(obj)
    token = str(uuid.uuid4())
    submitted['metadata'].setdefault('annotations', {})[CREATE_TOKEN] = token
    scope = ['-n', obj['metadata']['namespace']] if obj['metadata'].get('namespace') else []
    lookup = [*scope, 'get', obj['kind'], obj['metadata']['name'], '-o', 'json']
    require(not kubectl(args, *lookup, '--ignore-not-found'),
            'create target already exists; refusing adoption')

    def remember(actual):
        metadata = actual['metadata']
        require(metadata.get('annotations', {}).get(CREATE_TOKEN) == token and metadata.get('uid'),
                'ambiguous create ownership not established')
        owned(actual, obj, metadata['uid'])
        inventory.append({'expected': obj, 'uid': metadata['uid']})
        save(directory, 'inventory.json', inventory)
        save(directory, obj['metadata']['name'] + '-created.json', actual)

    try:
        actual = kubectl(args, 'create', '-f', '-', '-o', 'json', obj=submitted)
    except Exception:
        try:
            remember(kubectl(args, *lookup))
        except Exception as error:
            diagnostic_errors(directory, obj['metadata']['name'], [
                dict(operation='recover-create', errorType=type(error).__name__)])
        raise
    remember(actual)
    return actual


def owned(actual, expected, uid):
    require(actual['metadata']['uid'] == uid, 'resource UID changed')
    for key in ['name', 'namespace', 'labels']:
        require(actual['metadata'].get(key) == expected['metadata'].get(key), 'resource ownership mismatch')
    require(actual.get('kind') == expected['kind'], 'resource kind changed')
    if expected['kind'] in ['SecurityContextConstraints', 'Role', 'RoleBinding', 'ServiceAccount']:
        keys = (set(actual) | set(expected)) - {'apiVersion', 'kind', 'metadata'}
        # Admission may attach default imagePullSecrets or API legacy secrets to SA;
        # they cannot grant token mounts, and the submitted pod forbids projected volumes.
        if expected['kind'] == 'ServiceAccount':
            keys -= {'imagePullSecrets', 'secrets'}
        for key in keys:
            require(actual.get(key) == expected.get(key) or
                    (actual.get(key) in (None, []) and expected.get(key) in (None, [])),
                    'security resource specification changed: ' + key)
    if expected['kind'] == 'PersistentVolumeClaim':
        for key in ['accessModes', 'volumeMode', 'storageClassName', 'resources']:
            require(actual['spec'].get(key) == expected['spec'].get(key), 'claim specification changed')


def no_active_users(pods, claims):
    for other in pods:
        mounts = {v.get('persistentVolumeClaim', {}).get('claimName') for v in other['spec'].get('volumes', [])}
        require(not mounts.intersection(claims) or other.get('status', {}).get('phase') in ['Succeeded', 'Failed'], 'active or terminating writer/reader; reset and verification refused')


def reset_guard(pod, pods, claims):
    no_active_users(pods, claims)
    require(pod.get('status', {}).get('phase') == 'Failed', 'never reset successful or uncertain output')


def verifier_manifest(worker):
    verify = copy.deepcopy(worker); verify['metadata']['name'] += '-verify'
    verify['metadata']['annotations']['openshift.io/required-scc'] += '-verify'
    verify['spec']['serviceAccountName'] += '-verify'
    # The CPU-limit removal applies only to conversion, not read-only verification.
    verify['spec']['containers'][0]['resources']['limits']['cpu'] = '4'
    verify['spec']['securityContext']['seccompProfile'] = {'type': 'RuntimeDefault'}
    verify['spec']['securityContext']['seLinuxOptions']['type'] = 'container_t'
    c = verify['spec']['containers'][0]
    c['securityContext'] = {'privileged': False, 'allowPrivilegeEscalation': False,
                            'readOnlyRootFilesystem': True, 'capabilities': {'drop': ['ALL']}}
    c['command'] = ['bash', '-c', 'python3 /usr/local/lib/prototype/verify-disk.py read /output/attempt "$RUN_ID" "$SOURCE_IMAGE" && printf \'{"schemaVersion":1,"outcome":"succeeded","stage":"verifying","category":"Success"}\' > /dev/termination-log']
    c['volumeMounts'] = [{'name': 'output', 'mountPath': '/output', 'readOnly': True}]
    verify['spec']['volumes'] = [copy.deepcopy(worker['spec']['volumes'][1])]
    verify['spec']['volumes'][0]['persistentVolumeClaim']['readOnly'] = True
    security(verify, converter=False)
    return verify



def prepare_namespaces(args):
    """Run-only bootstrap; preserve existing policy and await allocated MCS."""
    for name in (NS, TENANT):
        existing = kubectl(args, 'get', 'namespace', name, '--ignore-not-found', '-o', 'json')
        if not existing:
            kubectl(args, 'create', '-f', '-', '-o', 'json', obj={
                'apiVersion': 'v1', 'kind': 'Namespace', 'metadata': {'name': name}})
    deadline = time.monotonic() + 30
    while True:
        namespace = kubectl(args, 'get', 'namespace', NS, '-o', 'json')
        try:
            return namespace_mcs(namespace)
        except ValueError:
            if time.monotonic() >= deadline:
                raise ValueError('namespace MCS allocation unavailable after 30 seconds') from None
            time.sleep(1)


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument('mode', choices=['preflight', 'render', 'run', 'verify', 'reset-check'])
    p.add_argument('--context', required=True)
    p.add_argument('--source', required=True)
    p.add_argument('--worker', required=True)
    p.add_argument('--run-id', required=True)
    p.add_argument('--evidence', type=Path, required=True)
    p.add_argument('--timeout', type=int, default=1800)
    args = p.parse_args(); validate(args)
    directory = args.evidence
    # Validate target before run-mode namespace creation. Other modes stay read-only.
    initial_preflight = preflight(args) if args.mode == 'run' else None
    if args.mode == 'run':
        args.mcs = prepare_namespaces(args)
    else:
        args.mcs = namespace_mcs(kubectl(args, 'get', 'namespace', NS, '-o', 'json'))
    objs = manifests(args)
    if args.mode in ['render', 'preflight', 'run']:
        directory.mkdir(parents=True, exist_ok=True)
        submitted = {'apiVersion': 'v1', 'kind': 'List', 'items': objs}
        if (directory / 'submitted.json').exists():
            require(json.loads((directory / 'submitted.json').read_text()) == submitted, 'evidence directory belongs to a different invocation')
        save(directory, 'submitted.json', submitted)
    if args.mode == 'render':
        return
    if args.mode in ['preflight', 'run']:
        save(directory, 'preflight.json', initial_preflight if initial_preflight is not None else preflight(args))
    if args.mode == 'preflight':
        return
    inventory_path = directory / 'inventory.json'
    if args.mode == 'run':
        require(not inventory_path.exists(), 'run already started; use a fresh run ID and evidence directory')
        inventory = []
        for obj in objs:
            if obj['kind'] == 'Pod':
                admitted = kubectl(args, 'create', '--dry-run=server', '-f', '-', '-o', 'json', obj=obj)
                admitted_matches(admitted, obj)
                save(directory, 'dry-run-admitted.json', admitted)
            actual = create_tracked(args, directory, obj, inventory)
            if obj['kind'] == 'Pod':
                save(directory, 'created-admitted.json', actual)
                admitted_matches(actual, obj)
        pod = observe(args, directory, objs[-1]['metadata']['name'])
        owned(pod, objs[-1], inventory[-1]['uid'])
        admitted_matches(pod, objs[-1])
        accepted(pod)
        print('Worker succeeded; independent remount verification is still required.')
        return
    inventory = json.loads(inventory_path.read_text())
    require(len(inventory) == len(objs), 'incomplete creation record; manual investigation required')
    require([i['expected'] for i in inventory] == objs, 'invocation differs from recorded request')
    for item in inventory:
        obj = item['expected']
        scope = ['-n', NS] if obj['metadata'].get('namespace') else []
        current = kubectl(args, *scope, 'get', obj['kind'], obj['metadata']['name'], '-o', 'json')
        owned(current, obj, item['uid'])
    pod = kubectl(args, '-n', NS, 'get', 'pod', objs[-1]['metadata']['name'], '-o', 'json')
    owned(pod, inventory[-1]['expected'], inventory[-1]['uid'])
    admitted_matches(pod, inventory[-1]['expected'])
    pods = kubectl(args, '-n', NS, 'get', 'pods', '-o', 'json')['items']
    claims = {o['metadata']['name'] for o in objs if o['kind'] == 'PersistentVolumeClaim'}
    no_active_users(pods, claims)
    if args.mode == 'reset-check':
        reset_guard(pod, pods, claims)
        print('Failed writer stopped. Preserve these claims; retry ONLY with a fresh run ID and fresh claims. No storage was deleted.')
        return
    accepted(pod)
    verify = verifier_manifest(objs[-1])
    security(verify, converter=False); save(directory, 'verify-submitted.json', verify)
    admitted_matches(kubectl(args, 'create', '--dry-run=server', '-f', '-', '-o', 'json', obj=verify), verify, converter=False)
    created = kubectl(args, 'create', '-f', '-', '-o', 'json', obj=verify)
    admitted_matches(created, verify, converter=False)
    save(directory, 'verify-identity.json', {'uid': created['metadata']['uid']})
    completed = observe(args, directory, verify['metadata']['name'], converter=False)
    owned(completed, verify, created['metadata']['uid'])
    admitted_matches(completed, verify, converter=False)
    accepted(completed)
    print('Independent remount integrity check passed. VM boot and interruption gates remain separate.')

if __name__ == '__main__':
    try:
        main()
    except (ValueError, RuntimeError, TimeoutError, subprocess.TimeoutExpired, KeyError) as exc:
        print(f'UNPASSED: {exc}', file=sys.stderr)
        sys.exit(1)
