#!/usr/bin/env python3
"""Sequential etl7 candidate acceptance; retain every identity and failed gate."""
import argparse
from contextlib import contextmanager
import copy
import json
import os
import re
from pathlib import Path
import subprocess
import time

ROOT = Path(__file__).resolve().parents[3]
BASE = ['oc', '--context', 'etl7', '--request-timeout=20s']
SYSTEM = 'bootc-volume-upload'
USER = 'bootc-volume-upload-test'
PREFIX = 'bootc-volume-populator.redhat-cop.com/'
DEFAULT_SOURCE = 'quay.io/raffaelespazzoli/bootc-populator-private-story14@sha256:2e897a67e6abe2d5084e864968d174e535e487b5baa0c028795949aaa9aa8606'

SOURCE = os.environ.get('BOOTC_STORY113_SOURCE', DEFAULT_SOURCE)
SIZING_SOURCE = 'quay.io/raffaelespazzoli/bootc-volume-upload-test@sha256:e6128d8e600ec466eab3f4fa684067bb49fecbaf560e36f450d5ef2f46cd59aa'


def get(kind, name=None, namespace=SYSTEM):
    command = BASE + ['-n', namespace, 'get', kind] + ([name] if name else []) + ['-o', 'json']
    for attempt in range(3):
        try:
            return json.loads(subprocess.check_output(command, timeout=30))
        except (subprocess.TimeoutExpired, subprocess.CalledProcessError):
            if attempt == 2:
                raise
            time.sleep(2)


def save(path, value):
    path.write_text(json.dumps(value, indent=2) + '\n')


def create(obj, directory):
    result = subprocess.run(BASE + ['create', '-f', '-', '-o', 'json'], input=json.dumps(obj).encode(), capture_output=True, check=True, timeout=30)
    value = json.loads(result.stdout)
    save(directory / (value['kind'] + '-' + value['metadata']['name'] + '.json'), value)
    return value


def prepare_classes(prefix, directory):
    names = []
    for source in ('ontap-san', 'ontap-nas'):
        original = get('storageclass', source)
        obj = {k: v for k, v in original.items() if k not in ('metadata', 'status')}
        obj['metadata'] = dict(name=prefix + '-' + source + '-wffc', labels={PREFIX + 'story113': prefix})
        obj['volumeBindingMode'] = 'WaitForFirstConsumer'
        create(obj, directory)
        names.append(obj['metadata']['name'])
    return names


def placement(name, mode, image, directory):
    container = dict(name='placement', image=image, command=['/usr/bin/python3', '-c', 'import time; time.sleep(4500)'], resources=dict(requests=dict(cpu='10m', memory='32Mi'), limits=dict(cpu='100m', memory='64Mi')), securityContext=dict(allowPrivilegeEscalation=False, capabilities=dict(drop=['ALL']), runAsNonRoot=True))
    if mode == 'Block':
        container['volumeDevices'] = [dict(name='output', devicePath='/dev/output')]
    else:
        container['volumeMounts'] = [dict(name='output', mountPath='/output', readOnly=True)]
    return create(dict(apiVersion='v1', kind='Pod', metadata=dict(name=name+'-placement', namespace=USER, labels={PREFIX+'story113': name}), spec=dict(automountServiceAccountToken=False, restartPolicy='Never', activeDeadlineSeconds=4500, securityContext=dict(runAsNonRoot=True, seccompProfile=dict(type='RuntimeDefault')), containers=[container], volumes=[dict(name='output', persistentVolumeClaim=dict(claimName=name, readOnly=True))])), directory)


def stop_placement(pod, directory):
    current = get('pod', pod['metadata']['name'], USER)
    if current['metadata']['uid'] != pod['metadata']['uid']:
        raise ValueError('placement Pod replaced')
    # Delete with UID/resourceVersion preconditions via the raw API, never by name alone.
    body = dict(apiVersion='v1', kind='DeleteOptions', preconditions=dict(uid=current['metadata']['uid'], resourceVersion=current['metadata']['resourceVersion']))
    body_path = directory / 'placement-delete-options.json'
    save(body_path, body)
    subprocess.run(BASE + ['delete', '--raw', '/api/v1/namespaces/'+USER+'/pods/'+current['metadata']['name'], '-f', str(body_path)], check=True, timeout=30, stdout=subprocess.DEVNULL)
    deadline = time.monotonic()+180
    while time.monotonic() < deadline:
        matches = [p for p in get('pods', namespace=USER)['items'] if p['metadata']['name'] == current['metadata']['name']]
        if not matches:
            save(directory/'placement-stopped.json', dict(uid=current['metadata']['uid'], removed=True))
            return
        if matches[0]['metadata']['uid'] != current['metadata']['uid']:
            raise ValueError('placement Pod replaced during stop')
        time.sleep(3)
    raise TimeoutError('placement Pod stop deadline')


def capture(record, directory):
    attempt=record.get('attempt') or {}
    runtime=attempt.get('appliance') or {}
    for identity,kind,file in ((attempt.get('worker'),'pod','worker.json'),(attempt.get('scratch'),'pvc','scratch.json'),(runtime.get('verifier'),'pod','verifier.json'),(runtime.get('configMap'),'configmap','configuration.json')):
        if not identity:
            continue
        matches=[o for o in get(kind)['items'] if o['metadata']['name']==identity['name']]
        if not matches:
            continue
        obj=matches[0]
        if obj['metadata']['uid']!=identity['uid']:
            raise ValueError('attempt resource replaced')
        save(directory/file,obj)
        if file=='worker.json':
            command=BASE+['-n',SYSTEM,'logs',identity['name'],'--limit-bytes=16384']
            result=subprocess.run(command,capture_output=True,timeout=30)
            if result.returncode==0:
                lines=[line for line in result.stdout.decode(errors='replace').splitlines() if line.startswith(('bootc-appliance ','BOOTC_APPLIANCE_MEASUREMENT '))]
                if lines:
                    (directory/'measurements.txt').write_text('\n'.join(lines)+'\n')


def observe(name, uid, mode, storage_class, directory, failure=None, guest_failure=False):
    deadline = time.monotonic() + (300 if failure and not guest_failure else 7800)
    while time.monotonic() < deadline:
        pvc = get('pvc', name, USER)
        save(directory/'pvc.json', pvc)
        if pvc['metadata']['uid'] != uid:
            raise ValueError('original PVC replaced')
        records = [cm for cm in get('configmaps')['items'] if cm['metadata'].get('labels', {}).get(PREFIX+'request-uid') == uid and cm['metadata'].get('labels', {}).get(PREFIX+'component') == 'request-state']
        if len(records) > 1:
            raise ValueError('ambiguous trusted state')
        if records:
            cm = records[0]
            save(directory/'record.json', cm)
            r = json.loads(cm['data']['request.json'])
            if r['phase'] != 'succeeded':
                capture(r, directory)
            if r['phase'] == 'failed':
                if not failure or r['reason'] != failure:
                    raise ValueError('population failed: '+r['reason'])
                if guest_failure:
                    audit_guest_rejection(r, directory)
                    return r
                a = r['attempt']
                if any(a.get(k) for k in ('worker', 'scratch', 'credentialCopy')) or a['appliance'].get('configMap') or r.get('input'):
                    raise ValueError('rejected admission created worker resources')
                if a['appliance']['invocation']['storage']['failure']['reason'] != failure:
                    raise ValueError('missing persisted admission failure')
                return r
            if r['phase'] == 'succeeded':
                if failure:
                    raise ValueError('negative request unexpectedly succeeded')
                pvc = get('pvc', name, USER)
                result = r['result']
                pv = get('pv', result['pv']['name'])
                save(directory/'pv.json', pv)
                profile = r['attempt']['appliance']['invocation']['storage']['profile']
                if r['schemaVersion'] != 3 or r['request']['uid'] != uid or pvc['metadata']['uid'] != uid or not result.get('verified') or result['appliance']['converterExitCode'] != 0 or result['appliance']['verifierExitCode'] != 0 or pvc['status']['phase'] != 'Bound' or pvc['spec']['volumeName'] != pv['metadata']['name'] or pv['metadata']['uid'] != result['pv']['uid'] or pv['spec']['claimRef']['uid'] != uid or profile['outputMode'] != mode or profile['outputClass'] != storage_class or not verified_size(r):
                    raise ValueError('trusted handoff/profile mismatch')
                if profile['bindingMode'] == 'WaitForFirstConsumer':
                    node = profile.get('selectedNode')
                    if node != pvc['metadata'].get('annotations', {}).get('volume.kubernetes.io/selected-node'):
                        raise ValueError('selected-node witness changed')
                    for file in ('worker.json', 'verifier.json'):
                        observed = json.loads((directory/file).read_text())
                        if observed['spec'].get('nodeName') != node:
                            raise ValueError('retained placement evidence disagrees')
                    scratch = json.loads((directory/'scratch.json').read_text())
                    if scratch['metadata'].get('annotations', {}).get('volume.kubernetes.io/selected-node') != node:
                        raise ValueError('scratch placement witness changed')
                return r
        time.sleep(5)
    raise TimeoutError('population deadline; evidence and resources retained')


def verified_size(record):
    profile = record['attempt']['appliance']['invocation']['storage']['profile']
    result = record['result']['appliance']
    if profile.get('sizingVersion') != 2:
        return result['bytes'] == profile['rawBytes']
    return 1048576 <= result['bytes'] == result['plannedBytes'] <= min(profile['outputBytes'], result['outputBytes'])


def audit_guest_rejection(record, directory):
    if record.get('result') or record['phase'] != 'failed' or record['reason'] != 'InsufficientCapacity':
        raise ValueError('guest capacity rejection missing')
    attempt = record['attempt']; runtime = attempt['appliance']
    if not runtime.get('writersStoppedAt') or not runtime.get('verifier'):
        raise ValueError('guest rejection lacks cessation/verifier')
    verifier = json.loads((directory/'verifier.json').read_text())
    if verifier['metadata']['uid'] != runtime['verifier']['uid']:
        raise ValueError('guest rejection verifier replaced')
    statuses = verifier['status'].get('containerStatuses', [])
    result = json.loads(statuses[0]['state']['terminated']['message'])
    if result.get('schemaVersion') != 4 or result.get('invocationId') != runtime['invocationId'] or result.get('outcome') != 'failed' or result.get('category') != 'InsufficientCapacity' or result.get('bytes') != 0:
        raise ValueError('guest rejection outcome mismatch')
    markers = (directory/'measurements.txt').read_text()
    if 'stage=planning' not in markers or 'stage=capacity-rejected' not in markers or 'stage=build-started' in markers or 'stage=artifact-verify' in markers or 'stage=output-write' in markers:
        raise ValueError('undersized request reached conversion output')
    claim = get('pvc', record['request']['name'], record['request']['namespace'])
    if claim['metadata']['uid'] != record['request']['uid'] or claim.get('status',{}).get('phase') == 'Bound' or claim['spec'].get('volumeName'):
        raise ValueError('undersized request bound')
    save(directory/'negative-audit.json',dict(passed=True,guestPrebuildCapacityFailure=True,invocationId=runtime['invocationId'],originalPVCUID=record['request']['uid']))


def audit_rejection(record, directory):
    """Retain bounded negative evidence without reading any Secret values."""
    uid = record['request']['uid']
    attempt = record['attempt']
    admission = attempt['appliance']['invocation']['storage']
    if not admission.get('failure') or admission['failure']['reason'] != record['reason'] or record.get('input') or any(attempt.get(k) for k in ('worker', 'scratch', 'credentialCopy')) or attempt['appliance'].get('configMap'):
        raise ValueError('negative record retained worker authority')
    secrets = secret_metadata(uid)
    save(directory/'negative-secret-metadata.json', secrets)
    if secrets:
        raise ValueError('rejected admission created scoped Secrets')
    selected = []
    for kind in ('vm', 'pods', 'pvc'):
        for obj in get(kind)['items']:
            if obj['metadata'].get('labels', {}).get(PREFIX+'request-uid') == uid:
                selected.append(dict(kind=obj['kind'], name=obj['metadata']['name'], uid=obj['metadata']['uid'], component=obj['metadata'].get('labels', {}).get(PREFIX+'component')))
    if any(o['kind'] in ('VirtualMachine', 'Pod') or o['component'] == 'scratch' or o['name'].startswith('scratch-') for o in selected):
        raise ValueError('rejected admission launched worker or scratch resources')
    if record['phase'] != 'failed' or record['cycle']['attemptsStarted'] != 1 or record.get('result'):
        raise ValueError('negative admission budget/outcome mismatch')
    claim = get('pvc', record['request']['name'], record['request']['namespace'])
    if claim['metadata']['uid'] != uid or claim.get('status', {}).get('phase') == 'Bound' or claim['spec'].get('volumeName'):
        raise ValueError('negative original claim was bound or replaced')
    save(directory/'negative-claim.json', claim)
    save(directory/'negative-audit.json', dict(passed=True, originalPVCUID=uid, reason=record['reason'], admission=record['attempt']['appliance']['invocation']['storage'], cycle=record['cycle'], scopedResources=selected, proof='one charged admission, no completion/binding, no scoped VM/Pod/scratch PVC/Secret; no Secret values logged or retained'))


def secret_metadata(uid):
    # Only metadata is emitted by oc; Secret values are never logged or retained.
    cmd = BASE + ['-n', SYSTEM, 'get', 'secrets', '-l', PREFIX+'request-uid='+uid,
                  '-o', r'jsonpath={range .items[*]}{.metadata.namespace}{"\t"}{.metadata.name}{"\t"}{.metadata.uid}{"\n"}{end}']
    output = subprocess.check_output(cmd, timeout=30).decode()
    return [dict(namespace=ns, name=name, uid=identity) for ns, name, identity in
            (line.split('\t') for line in output.splitlines())]


@contextmanager
def restore_candidate(values, deploy, directory):
    accepted = copy.deepcopy(values['worker']['candidate'])
    outcome = dict(original=dict(passed=False), restoration=dict(passed=False))
    original = None
    try:
        yield
        outcome['original'] = dict(passed=True)
    except BaseException as exc:
        original = exc
        outcome['original'] = dict(passed=False, errorType=type(exc).__name__)
        raise
    finally:
        values['worker']['candidate'] = accepted
        try:
            deploy('restored-candidate')
            outcome['restoration'] = dict(passed=True)
        except BaseException as exc:
            outcome['restoration'] = dict(passed=False, errorType=type(exc).__name__)
            if original is None:
                raise
        finally:
            save(directory/'negative-restoration.json', outcome)


def request(name, mode, storage_class, size, directory, source=SOURCE, access_mode='ReadWriteOnce'):
    meta = dict(name=name, namespace=USER, labels={PREFIX+'story113': name})
    create(dict(apiVersion=PREFIX.rstrip('/')+'/v1alpha1', kind='BootcImage', metadata=meta, spec=dict(image=source, pullSecretRef=dict(name='story14-source-auth'))), directory)
    return create(dict(apiVersion='v1', kind='PersistentVolumeClaim', metadata=meta, spec=dict(storageClassName=storage_class, volumeMode=mode, accessModes=[access_mode], resources=dict(requests=dict(storage=size)), dataSourceRef=dict(apiGroup=PREFIX.rstrip('/'), kind='BootcImage', name=name))), directory)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--values', type=Path, required=True)
    parser.add_argument('--prefix', required=True)
    parser.add_argument('--evidence', type=Path, required=True)
    args = parser.parse_args()
    if not re.fullmatch(r'story113-[a-z0-9](?:[-a-z0-9]*[a-z0-9])?', args.prefix) or len(args.prefix) > 30:
        raise ValueError('fresh scoped prefix required (max 30 characters)')
    values = json.loads(args.values.read_text())
    if values['worker'].get('mode')!='appliance' or not re.fullmatch(r'[a-f0-9]{64}',values['worker'].get('runtimeSHA256','')):
        raise ValueError('packaged appliance mode and runtime hash required')
    if values.get('retryLimit') != 0:
        raise ValueError('matrix requires retryLimit zero for one charged negative attempt')
    for image in [values['controller']['image'], values['worker']['verifierImage'], values['worker']['builderImage'], values['worker']['applianceImage']]:
        if not re.fullmatch(r'quay\.io/[^\s@]+@sha256:[a-f0-9]{64}', image):
            raise ValueError('Quay digest pins required')
    args.evidence.mkdir(parents=True, exist_ok=False)
    classes = prepare_classes(args.prefix, args.evidence)
    values['worker']['candidate'] = dict(enabled=True, blockClassName='ontap-san', filesystemClassName='ontap-nas', scratchClassName='ontap-san', allowedProvisioners=[], blockWffcClassName=classes[0], filesystemWffcClassName=classes[1], scratchBytes=42949672960)
    journal = []
    def deploy(label):
        path = args.evidence/(label+'-values.json')
        save(path, values)
        cmd = ['helm', '--kube-context', 'etl7', 'upgrade', '--install', 'story14', str(ROOT/'charts/bootc-volume-populator'), '--namespace', SYSTEM, '-f', str(path), '--wait', '--timeout', '180s']
        result = subprocess.run(cmd, capture_output=True, timeout=210)
        (args.evidence/(label+'-helm.log')).write_bytes(result.stdout+result.stderr)
        journal.append(dict(command=cmd, exit=result.returncode))
        save(args.evidence/'commands.json', journal)
        result.check_returncode()
    deploy('candidate')
    cases = [
        ('block-immediate', 'Block', 'ontap-san', 'ReadWriteOnce'),
        ('filesystem-immediate', 'Filesystem', 'ontap-nas', 'ReadWriteOnce'),
        ('block-wffc', 'Block', classes[0], 'ReadWriteOnce'),
        ('filesystem-wffc', 'Filesystem', classes[1], 'ReadWriteOnce'),
        ('block-rwx-immediate', 'Block', 'ontap-san', 'ReadWriteMany'),
    ]
    sizes=[]
    for suffix, mode, storage_class, access_mode in cases:
        name = args.prefix+'-'+suffix
        directory = args.evidence/suffix
        directory.mkdir()
        size = os.environ.get('BOOTC_STORY113_'+suffix.upper().replace('-','_')+'_SIZE', '30Gi' if mode == 'Filesystem' else '20Gi')
        source = os.environ.get('BOOTC_STORY113_'+suffix.upper().replace('-','_')+'_SOURCE', SIZING_SOURCE if suffix.endswith('wffc') else SOURCE)
        pvc = request(name, mode, storage_class, size, directory, source, access_mode)
        pod = placement(name, mode, values['worker']['builderImage'], directory) if suffix.endswith('wffc') else None
        completed = observe(name, pvc['metadata']['uid'], mode, storage_class, directory)
        sizes.append(completed['result']['appliance']['bytes'])
        if pod:
            stop_placement(pod, directory)
        cmd = ['python3', str(ROOT/'test/prototype/story113/consumer.py'), '--claim', name, '--evidence-dir', str(directory/'consumer')]
        result = subprocess.run(cmd, timeout=1200)
        journal.append(dict(command=cmd, exit=result.returncode))
        save(args.evidence/'commands.json', journal)
        result.check_returncode()
        audit_cmd = ['python3', str(ROOT/'test/prototype/story113/audit.py'), '--evidence', str(directory)]
        audit_result = subprocess.run(audit_cmd, timeout=30)
        journal.append(dict(command=audit_cmd, exit=audit_result.returncode))
        save(args.evidence/'commands.json', journal)
        audit_result.check_returncode()
        print('Passed candidate case:', suffix, flush=True)
    if len(set(sizes)) < 2:
        raise ValueError('matrix must verify at least two distinct planned raw sizes')
    with restore_candidate(values, deploy, args.evidence):
        for suffix, size, enabled, reason in [('small-output', os.environ.get('BOOTC_STORY113_SMALL_OUTPUT_SIZE', '1Gi'), True, 'InsufficientCapacity'), ('disabled-admission', '20Gi', False, 'UnsupportedConfiguration')]:
            values['worker']['candidate']['enabled'] = enabled
            deploy(suffix)
            directory = args.evidence/suffix
            directory.mkdir()
            pvc = request(args.prefix+'-'+suffix, 'Block', 'ontap-san', size, directory)
            rejected = observe(args.prefix+'-'+suffix, pvc['metadata']['uid'], 'Block', 'ontap-san', directory, reason, guest_failure=enabled)
            if not enabled:
                audit_rejection(rejected, directory)
            print('Passed candidate rejection:', suffix, flush=True)
    save(args.evidence/'result.json', dict(matrixPassed=True, cases=5, negativeCases=2, verifiedRawSizes=sizes, simulated=False, runtime='packaged-go-appliance', rwxBlockProven=True))


if __name__ == '__main__':
    main()
