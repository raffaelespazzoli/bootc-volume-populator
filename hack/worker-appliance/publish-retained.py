#!/usr/bin/env python3
"""Publish a retained, successful bootstrap OS through a readonly nonroot packager."""
import argparse
import base64
import gzip
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess
import sys
import tarfile
import time

ROOT = Path(__file__).resolve().parents[2]
sys.path.insert(0, str(ROOT/'hack/prototype/vm'))
import experiment
import bootstrap

REPOSITORY = 'quay.io/raffaelespazzoli/bootc-volume-upload-worker'
NS = 'bootc-volume-upload'


def bootstrap_writer_evidence(directory, vm_uid):
    """Read previously observed identities; live API matching remains mandatory."""
    if (directory/'recovery.json').exists():
        return json.loads((directory/'recovery.json').read_text())
    vmi = json.loads((directory/'vmi-observed.json').read_text())
    launcher = json.loads((directory/'launcher-observed.json').read_text())
    if vmi['status']['phase'] != 'Succeeded' or launcher['status']['phase'] != 'Succeeded':
        raise ValueError('successful bootstrap observation required')
    return dict(vmUid=vm_uid, vmiUid=vmi['metadata']['uid'], launcherUid=launcher['metadata']['uid'])


def main():
    raise SystemExit("retired publication path; use hack/worker-appliance/cloud-release.py")
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--bootstrap', type=Path, required=True)
    parser.add_argument('--evidence', type=Path, required=True)
    parser.add_argument('--authfile', type=Path, required=True)
    parser.add_argument('--tool-image', required=True)
    parser.add_argument('--defer-anonymous-pull-to-composer', action='store_true',
                        help='Require the following composer to perform full anonymous input verification')
    args = parser.parse_args()
    if args.authfile.stat().st_mode & 0o077 or not re.fullmatch(re.escape(REPOSITORY)+r'@sha256:[a-f0-9]{64}', args.tool_image):
        raise ValueError('private auth and pinned worker tooling required')
    args.evidence.mkdir(parents=True, exist_ok=False)
    inputs = argparse.Namespace(**json.loads((args.bootstrap/'inputs.json').read_text()))
    if not re.fullmatch(re.escape(REPOSITORY)+r'@sha256:[a-f0-9]{64}', inputs.source):
        raise ValueError('only reusable worker OS publication is allowed')
    # Regenerate the bootstrap's inputs, rather than trusting arbitrary PVC names
    # or a caller-provided checksum record alone.
    checked = argparse.Namespace(**vars(inputs))
    checked.source = inputs.source.replace('/bootc-volume-upload-worker@', '/bootc-volume-upload-test@')
    experiment.validate(checked)
    experiment.validate = bootstrap.validate
    desired = experiment.manifests(inputs)
    inventory = json.loads((args.bootstrap/'inventory.json').read_text())
    if {(x['kind'], x['name']) for x in inventory} != {(x['kind'], x['metadata']['name']) for x in desired}:
        raise ValueError('bootstrap inventory mismatch')
    base = ['kubectl', '--context', 'etl7', '--request-timeout=20s', '-n', NS]
    journal = []

    def command(argv, data=None, timeout=30):
        result = subprocess.run(argv, input=data, capture_output=True, timeout=timeout)
        journal.append(dict(command=argv, exit=result.returncode))
        (args.evidence/'commands.json').write_text(json.dumps(journal, indent=2))
        if result.returncode:
            # Do not serialize API/subprocess diagnostics that might echo auth.
            raise RuntimeError('bounded tooling operation failed')
        return result.stdout

    def get(kind, name=None):
        return json.loads(command(base+['get', kind]+([name] if name else [])+['-o', 'json']))

    def save(name, value):
        (args.evidence/name).write_text(json.dumps(value, indent=2)+'\n')

    def create(obj):
        value = json.loads(command(base+['create', '-f', '-', '-o', 'json'], json.dumps(obj).encode()))
        if obj['kind'] == 'Secret':
            save('auth-identity.json', {key: value['metadata'][key] for key in ('name', 'uid', 'resourceVersion')})
        else:
            save(obj['kind']+'-created.json', value)
        return value

    for expected in desired:
        identity = next(x for x in inventory if x['kind'] == expected['kind'] and x['name'] == expected['metadata']['name'])
        actual = get(identity['kind'], identity['name'])
        constraints = {k: expected[k] for k in ('spec', 'data', 'type', 'immutable') if k in expected}
        if expected['kind'] == 'VirtualMachine' and actual['spec'].get('runStrategy') == 'Halted':
            constraints['spec']['runStrategy'] = 'Halted'
        if actual['metadata']['uid'] != identity['uid'] or not experiment.contains(actual, constraints):
            raise ValueError('retained bootstrap identity or input changed')
    result = json.loads((args.bootstrap/'result.json').read_text())
    # The retained console result must agree with the frozen public OS request.
    result = experiment.result_from_console('BOOTC_VM_RESULT '+json.dumps(result), inputs)
    vm_id = next(x for x in inventory if x['kind'] == 'VirtualMachine')
    recovery = bootstrap_writer_evidence(args.bootstrap, vm_id['uid'])
    vm = get('vm', vm_id['name'])
    vmi = get('vmi', vm_id['name'])
    pods = get('pods')['items']
    launchers = [p for p in pods if p['metadata'].get('labels', {}).get('kubevirt.io/created-by') == vmi['metadata']['uid']]
    if vmi['metadata']['uid'] != recovery['vmiUid'] or vm_id['uid'] != recovery['vmUid'] or not any(o['uid'] == vm_id['uid'] for o in vmi['metadata'].get('ownerReferences', [])) or vmi['status']['phase'] != 'Succeeded' or len(launchers) != 1 or launchers[0]['metadata']['uid'] != recovery['launcherUid'] or launchers[0]['status']['phase'] != 'Succeeded':
        raise ValueError('exact successful bootstrap cessation missing')
    experiment.validate_runtime(vm, vmi, launchers[0])
    output = next(x for x in inventory if x['kind'] == 'PersistentVolumeClaim' and x['name'] == vm_id['name']+'-output')
    export = json.loads((args.bootstrap/'export-pod.json').read_text()) if (args.bootstrap/'export-pod.json').exists() else None
    selected_node = export['spec']['nodeName'] if export else launchers[0]['spec']['nodeName']
    for obj in pods+get('vmi')['items']:
        if obj['status'].get('phase') in ('Succeeded', 'Failed'):
            continue
        users = [v for v in obj['spec'].get('volumes', []) if v.get('persistentVolumeClaim', {}).get('claimName') == output['name']]
        if users and not (export and obj['kind'] == 'Pod' and obj['metadata']['uid'] == export['metadata']['uid'] and all(v['persistentVolumeClaim'].get('readOnly') is True for v in users)):
            raise ValueError('competing output user')
    name = 'story113-os-package-'+inputs.run_id[:8]
    destination = REPOSITORY+':story113-'+inputs.run_id[:8]+'-cluster-disk'
    cfg = dict(source=inputs.source, builder=inputs.worker, expectedBytes=result['bytes'], expectedSHA256=result['sha256'], destination=destination, runId=inputs.run_id)
    metadata = dict(name=name, namespace=NS, labels={'bootc-volume-populator.redhat-cop.com/appliance-package': inputs.run_id})
    create(dict(apiVersion='v1', kind='ServiceAccount', metadata=metadata, automountServiceAccountToken=False))
    config = create(dict(apiVersion='v1', kind='ConfigMap', metadata=metadata, immutable=True, data={'request.json': json.dumps(cfg)}))
    selected = json.loads(args.authfile.read_text())['auths']['quay.io']
    auth = create(dict(apiVersion='v1', kind='Secret', metadata=metadata, immutable=True, type='Opaque', data={'auth.json': base64.b64encode(json.dumps({'auths': {'quay.io': selected}}).encode()).decode()}))
    pod = dict(apiVersion='v1', kind='Pod', metadata={**metadata, 'annotations': {'openshift.io/required-scc': 'restricted-v2'}}, spec=dict(serviceAccountName=name, automountServiceAccountToken=False, restartPolicy='Never', activeDeadlineSeconds=3600, terminationGracePeriodSeconds=30, affinity=dict(nodeAffinity=dict(requiredDuringSchedulingIgnoredDuringExecution=dict(nodeSelectorTerms=[dict(matchFields=[dict(key='metadata.name', operator='In', values=[selected_node])])]))), securityContext=dict(runAsNonRoot=True, seccompProfile=dict(type='RuntimeDefault')), volumes=[dict(name='output', persistentVolumeClaim=dict(claimName=output['name'], readOnly=True)), dict(name='work', emptyDir=dict(sizeLimit='24Gi')), dict(name='config', configMap=dict(name=name, defaultMode=0o444)), dict(name='auth', secret=dict(secretName=name, defaultMode=0o440, items=[dict(key='auth.json', path='auth.json')]))], containers=[dict(name='packager', image=args.tool_image, imagePullPolicy='IfNotPresent', securityContext=dict(allowPrivilegeEscalation=False, readOnlyRootFilesystem=True, capabilities=dict(drop=['ALL'])), volumeDevices=[dict(name='output', devicePath='/dev/output')], volumeMounts=[dict(name='work', mountPath='/work'), dict(name='config', mountPath='/config', readOnly=True), dict(name='auth', mountPath='/credentials', readOnly=True)], resources=dict(requests={'cpu': '1', 'memory': '256Mi', 'ephemeral-storage': '20Gi'}, limits={'cpu': '2', 'memory': '512Mi', 'ephemeral-storage': '24Gi'}), terminationMessagePolicy='File')]))
    created = create(pod)
    deadline = time.monotonic()+3750
    while time.monotonic() < deadline:
        observed = get('pod', name)
        if observed['metadata']['uid'] != created['metadata']['uid'] or get('pvc', output['name'])['metadata']['uid'] != output['uid'] or get('configmap', name)['metadata']['uid'] != config['metadata']['uid']:
            raise ValueError('packaging resource replaced')
        save('Pod-observed.json', observed)
        if observed['status'].get('phase') in ('Succeeded', 'Failed'):
            break
        time.sleep(5)
    else:
        raise TimeoutError('packager deadline; retain exact identities')
    # The terminal Pod is retained as sanitized evidence, then removed before its
    # own auth Secret. No source/default credential or output PVC is deleted.
    for kind, obj in [('pods', observed), ('secrets', auth)]:
        current = get(kind, name)
        if current['metadata']['uid'] != obj['metadata']['uid']:
            raise ValueError('cleanup identity mismatch')
        options = dict(apiVersion='v1', kind='DeleteOptions', preconditions=dict(uid=current['metadata']['uid'], resourceVersion=current['metadata']['resourceVersion']))
        command(base+['delete', '--raw', '/api/v1/namespaces/'+NS+'/'+kind+'/'+name, '-f', '-'], json.dumps(options).encode())
    for kind in ('pods', 'secrets'):
        command(base+['wait', '--for=delete', kind+'/'+name, '--timeout=60s'], timeout=70)
    save('auth-cleanup.json', dict(podUID=observed['metadata']['uid'], secretUID=auth['metadata']['uid'], removed=True))
    if observed['metadata']['annotations'].get('openshift.io/scc') != 'restricted-v2' or observed['status']['phase'] != 'Succeeded' or len(observed['status'].get('containerStatuses', [])) != 1:
        raise ValueError('packager did not succeed under required profile')
    terminal = observed['status']['containerStatuses'][0]['state']['terminated']
    if terminal['exitCode'] != 0 or len(terminal.get('message', '').encode()) > 2048:
        raise ValueError('invalid packager termination')
    packed = json.loads(terminal['message'])
    if any(packed.get(k) != result[k] for k in ('runId', 'source', 'bytes', 'sha256')) or packed.get('builder') != inputs.worker or packed.get('image') != REPOSITORY+'@sha256:'+packed.get('manifestSHA256', ''):
        raise ValueError('packaged OS lineage mismatch')
    save('published.json', packed)
    digest = command(['skopeo', 'inspect', '--no-creds', '--format', '{{.Digest}}', 'docker://'+packed['image']], timeout=60).decode().strip()
    if digest != 'sha256:'+packed['manifestSHA256']:
        raise ValueError('anonymous publication digest mismatch')
    if args.defer_anonymous_pull_to_composer:
        save('verification-pending.json', dict(anonymousInspect=True, anonymousPull=False, anonymousRawHashVerified=False, requiredNextStep='compose-retained.py'))
        print('Published reusable OS; full anonymous verification remains required by composer', packed['image'])
        return
    downloaded = ROOT/'bin'/('story113-'+inputs.run_id[:8]+'-cluster-anonymous')
    command(['skopeo', 'copy', '--src-no-creds', '--preserve-digests', 'docker://'+packed['image'], 'dir:'+str(downloaded)], timeout=1800)
    manifest_raw = (downloaded/'manifest.json').read_bytes()
    if hashlib.sha256(manifest_raw).hexdigest() != packed['manifestSHA256']:
        raise ValueError('downloaded manifest mismatch')
    manifest = json.loads(manifest_raw)
    if len(manifest['layers']) != 1 or manifest['layers'][0]['digest'] != 'sha256:'+packed['layerSHA256'] or manifest['config']['digest'] != 'sha256:'+packed['configSHA256']:
        raise ValueError('unexpected published image shape')
    layer = downloaded/packed['layerSHA256']
    config_raw = (downloaded/packed['configSHA256']).read_bytes()
    if hashlib.sha256(config_raw).hexdigest() != packed['configSHA256']:
        raise ValueError('downloaded config mismatch')
    with layer.open('rb') as stream:
        if hashlib.file_digest(stream, 'sha256').hexdigest() != packed['layerSHA256']:
            raise ValueError('downloaded layer mismatch')
    with gzip.open(layer, 'rb') as stream:
        diff_id = hashlib.file_digest(stream, 'sha256').hexdigest()
    if json.loads(config_raw)['rootfs']['diff_ids'] != ['sha256:'+diff_id]:
        raise ValueError('uncompressed layer mismatch')
    with tarfile.open(layer, 'r:gz') as archive:
        if archive.getnames() != ['disk', 'disk/disk.img']:
            raise ValueError('unexpected containerDisk contents')
        disk = archive.getmember('disk/disk.img')
        if not disk.isfile() or (disk.size, disk.mode, disk.uid, disk.gid) != (result['bytes'], 0o440, 107, 107) or hashlib.file_digest(archive.extractfile(disk), 'sha256').hexdigest() != result['sha256']:
            raise ValueError('anonymous raw OS verification failed')
    save('lineage.json', dict(bootcImage=inputs.source, builderImage=inputs.worker, diskBytes=result['bytes'], diskSHA256=result['sha256'], containerDisk=packed['image'], packagerImage=args.tool_image, podUID=created['metadata']['uid'], outputPVCUID=output['uid'], anonymousInspect=True, anonymousPull=True, anonymousRawHashVerified=True, method='nonroot readonly retained-bootstrap OCI packaging'))
    print('Verified anonymous reusable OS publication', packed['image'])


if __name__ == '__main__':
    main()
