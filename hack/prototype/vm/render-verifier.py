#!/usr/bin/env python3
"""Render a read-only remount verifier from successful converter evidence. Never creates resources."""
import argparse
import base64
import json
import re
from pathlib import Path
import subprocess
import uuid

import yaml
import experiment as converter

HERE = Path(__file__).resolve().parent


def verify_ownership(result, inputs, inventory, vm, vmis, pods, claims):
    args = argparse.Namespace(**inputs)
    converter.validate(args)
    converter.result_from_console('BOOTC_VM_RESULT ' + json.dumps(result), args)
    recorded_vm = next(i for i in inventory if i['kind'] == 'VirtualMachine')
    if vm['metadata']['uid'] != recorded_vm['uid'] or vm['metadata']['labels'].get(converter.LABEL) != args.run_id:
        raise ValueError('converter VM identity mismatch')
    expected_name = recorded_vm['name'] + '-output'
    recorded = [i for i in inventory if i['kind'] == 'PersistentVolumeClaim' and i['name'] == expected_name]
    outputs = [c for c in claims if c['metadata']['name'] == expected_name]
    if len(recorded) != 1 or len(outputs) != 1:
        raise ValueError('missing or ambiguous output PVC')
    claim = outputs[0]
    if (claim['metadata']['uid'] != recorded[0]['uid'] or
            claim['metadata']['namespace'] != converter.NAMESPACE or
            claim['metadata']['labels'].get(converter.LABEL) != args.run_id or
            claim.get('status', {}).get('phase') != 'Bound' or
            not converter.contains(claim['spec'], dict(volumeMode='Block', storageClassName='ontap-san',
                accessModes=['ReadWriteOnce'], resources=dict(requests=dict(storage='20Gi'))))):
        raise ValueError('output PVC identity, binding or constraints mismatch')
    owned_vmis = [v for v in vmis if any(o['uid'] == recorded_vm['uid'] for o in v['metadata'].get('ownerReferences', []))]
    if len(owned_vmis) != 1 or owned_vmis[0].get('status', {}).get('phase') != 'Succeeded':
        raise ValueError('converter VMI is not uniquely terminal-successful')
    vmi_uid = owned_vmis[0]['metadata']['uid']
    launchers = [p for p in pods if p['metadata'].get('labels', {}).get('kubevirt.io/created-by') == vmi_uid]
    if len(launchers) != 1 or launchers[0].get('status', {}).get('phase') != 'Succeeded':
        raise ValueError('converter launcher not terminal-successful')
    for obj in [*pods, *vmis]:
        refs = [v.get('persistentVolumeClaim', {}).get('claimName') for v in obj.get('spec', {}).get('volumes', [])]
        if expected_name in refs and obj.get('status', {}).get('phase') not in ('Succeeded', 'Failed'):
            raise ValueError('output PVC still has a potentially active user')
    return claim


def render(result, claim, verification_id):
    if str(uuid.UUID(verification_id)) != verification_id or verification_id == result['runId']:
        raise ValueError('fresh canonical verification UUID required')
    name = 'verify-vm-' + verification_id[:8]
    labels = {converter.LABEL: verification_id}
    expected = dict(result, verificationId=verification_id, outputPVCUid=claim['metadata']['uid'], serial='verify-' + verification_id[:8])
    unit = (HERE / 'bootc-converter.service').read_text()
    unit = unit.replace('Wants=network-online.target\nAfter=network-online.target\n', '')
    unit = unit.replace('ExecStart=/usr/local/bin/guest-supervisor.sh', 'ExecStart=/usr/bin/python3 /usr/local/lib/bootc/guest-verify.py')
    unit = unit.replace('@RUNTIME_SECONDS@', '900')
    cloud = dict(ssh_pwauth=False, disable_root=True, users=[],
        bootcmd=[['systemctl', 'mask', '--now', 'serial-getty@ttyS0.service']],
        write_files=[dict(path='/usr/local/lib/bootc/guest-verify.py', permissions='0644', content=(HERE / 'guest-verify.py').read_text()),
                     dict(path='/etc/bootc-verify.json', permissions='0644', content=json.dumps(expected)),
                     dict(path='/etc/systemd/system/bootc-verifier.service', permissions='0644', content=unit)],
        runcmd=[['systemctl', 'daemon-reload'], ['systemctl', 'start', '--no-block', 'bootc-verifier.service']])
    secret = dict(apiVersion='v1', kind='Secret', type='Opaque', immutable=True,
        metadata=dict(name=name+'-cloudinit', namespace=converter.NAMESPACE, labels=labels),
        data=dict(userdata=base64.b64encode(('#cloud-config\n'+yaml.safe_dump(cloud)).encode()).decode()))
    vm = dict(apiVersion='kubevirt.io/v1', kind='VirtualMachine',
        metadata=dict(name=name, namespace=converter.NAMESPACE, labels=labels,
                      annotations={'bootc-volume-populator.redhat-cop.com/output-pvc-uid': claim['metadata']['uid']}),
        spec=dict(runStrategy='Once', template=dict(metadata=dict(labels=labels), spec=dict(
            terminationGracePeriodSeconds=30,
            domain=dict(cpu=dict(cores=1), memory=dict(guest='1Gi'), resources=dict(requests=dict(memory='1Gi'), limits=dict(memory='2Gi')),
                devices=dict(autoattachPodInterface=False, autoattachSerialConsole=True, logSerialConsole=True,
                    disks=[dict(name='root', disk=dict(bus='virtio'), bootOrder=1), dict(name='cloudinit', disk=dict(bus='virtio')),
                           dict(name='output', disk=dict(bus='virtio', readonly=True), serial=expected['serial'])])),
            volumes=[dict(name='root', containerDisk=dict(image=converter.GUEST)),
                     dict(name='cloudinit', cloudInitNoCloud=dict(secretRef=dict(name=secret['metadata']['name']))),
                     dict(name='output', persistentVolumeClaim=dict(claimName=claim['metadata']['name'], readOnly=True))]))))
    return [secret, vm], expected


def result_from_console(console, expected):
    clean = re.sub(r'\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)', '', console)
    clean = re.sub(r'\x1b\[[0-?]*[ -/]*[@-~]', '', clean).replace('\r', '')
    records = [json.loads(line[len('BOOTC_VM_VERIFY_RESULT '):]) for line in clean.splitlines()
               if line.startswith('BOOTC_VM_VERIFY_RESULT ')]
    if len(records) != 1:
        raise ValueError('exactly one verifier result required')
    result = records[0]
    if result.get('exitCode') != 0 or result.get('schemaVersion') != 1 or any(
        result.get(k) != expected[k] for k in ('verificationId', 'runId', 'source', 'outputPVCUid', 'bytes', 'sha256')):
        raise ValueError('failed or mismatched verifier result')
    return result


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--context', required=True, choices=['etl7'])
    parser.add_argument('--conversion-evidence', type=Path, required=True)
    parser.add_argument('--evidence-dir', type=Path, required=True)
    parser.add_argument('--verification-id', default=str(uuid.uuid4()))
    parser.add_argument('--check-live', action='store_true', help='refresh read-only identity/writer checks; still never create resources')
    args = parser.parse_args()
    def read(name):
        return json.loads((args.conversion_evidence / name).read_text())
    inputs, result, inventory = read('inputs.json'), read('result.json'), read('inventory.json')
    if inputs['context'] != args.context:
        raise ValueError('evidence context mismatch')
    vm_record = next(i for i in inventory if i['kind']=='VirtualMachine')
    if args.check_live:
        def get(kind, name=None):
            cmd = ['kubectl', '--context', args.context, '--request-timeout=20s', '-n', converter.NAMESPACE, 'get', kind]
            return json.loads(subprocess.check_output([*cmd, *([name] if name else []), '-o', 'json'], timeout=30))
        vm, vmis, pods, claims = get('vm', vm_record['name']), get('vmi')['items'], get('pods')['items'], get('pvc')['items']
    else:
        vm, vmis, pods, claims = read('vm-final.json'), read('vmi-final.json')['items'], read('pods-final.json')['items'], read('pvc-final.json')['items']
    claim = verify_ownership(result, inputs, inventory, vm, vmis, pods, claims)
    objects, expected = render(result, claim, args.verification_id)
    args.evidence_dir.mkdir(parents=True, exist_ok=False)
    (args.evidence_dir/'manifest.yaml').write_text(yaml.safe_dump_all(objects, sort_keys=False))
    (args.evidence_dir/'expected.json').write_text(json.dumps(expected, indent=2)+'\n')
    (args.evidence_dir/'eligibility.json').write_text(json.dumps(dict(live=args.check_live, vm=vm, vmis=vmis, pods=pods, outputPVC=claim), indent=2)+'\n')
    print('Rendered only. Before create, require fresh --check-live checks and server admission review; evidence snapshots alone are not current writer exclusion.')


if __name__ == '__main__':
    main()
