#!/usr/bin/env python3
"""Audit retained candidate bytes and WFFC placement without remote mutations."""
import argparse
import json
from pathlib import Path


def identity(obj):
    return {key: obj['metadata'][key] for key in ('namespace', 'name', 'uid')}


def check_placement_identities(record, read):
    attempt = record['attempt']
    runtime = attempt['appliance']
    if identity(read('scratch.json')) != attempt['scratch'] or identity(read('verifier.json')) != runtime['verifier'] or identity(read('worker.json')) != attempt['worker'] or identity(read('pvc.json')) != record['request']:
        raise ValueError('retained placement identity mismatch')


def check_cessation(boot, shutdown, read):
    vm, vmi, launcher = (shutdown[k] for k in ('vm', 'vmi', 'launcher'))
    original_vm, original_vmi, original_launcher = (read('consumer/'+k+'.json') for k in ('created', 'vmi', 'launcher'))
    if any(identity(current) != identity(original) for current, original in
           ((vm, original_vm), (vmi, original_vmi), (launcher, original_launcher))):
        raise ValueError('consumer cessation identity mismatch')
    if vm['metadata']['uid'] != boot['vmUid'] or vmi['metadata']['uid'] != boot['vmiUid'] or not any(o['uid'] == boot['vmUid'] for o in vmi['metadata'].get('ownerReferences', [])) or launcher['metadata'].get('labels', {}).get('kubevirt.io/created-by') != boot['vmiUid']:
        raise ValueError('consumer cessation ownership mismatch')
    if vm['spec'].get('runStrategy') != 'Halted' or vm.get('status', {}).get('printableStatus') != 'Stopped' or vm.get('status', {}).get('observedGeneration', -1) < vm['metadata']['generation']:
        raise ValueError('consumer stopped generation missing')
    for key, obj in (('vmi', vmi), ('launcher', launcher)):
        if shutdown.get(key+'Removed') is not True and obj.get('status', {}).get('phase') not in ('Succeeded', 'Failed'):
            raise ValueError('consumer cessation missing')


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--evidence', type=Path, required=True)
    parser.add_argument('--negative', action='store_true')
    args = parser.parse_args()
    def read(name):
        return json.loads((args.evidence/name).read_text())
    record = json.loads(read('record.json')['data']['request.json'])
    if args.negative:
        import matrix
        matrix.audit_rejection(record, args.evidence)
        return
    from matrix import verified_size
    profile = record['attempt']['appliance']['invocation']['storage']['profile']
    result = record['result']
    if record['phase'] != 'succeeded' or not result['verified'] or not verified_size(record) or result['appliance']['converterExitCode'] != 0 or result['appliance']['verifierExitCode'] != 0:
        raise ValueError('missing verified candidate raw bytes')
    check_placement_identities(record, read)
    writer=read('worker.json')
    statuses=writer.get('status',{}).get('containerStatuses',[])
    if record['schemaVersion']!=3 or not record['attempt']['appliance'].get('writersStoppedAt') or writer['status']['phase']!='Succeeded' or len(statuses)!=1 or 'terminated' not in statuses[0]['state'] or statuses[0]['state']['terminated'].get('exitCode')!=0:
        raise ValueError('positive writer cessation missing')
    for file in ('worker.json','verifier.json'):
        pod=read(file);spec=pod['spec'];container=spec['containers'][0];security=container['securityContext']
        if pod['metadata']['annotations'].get('openshift.io/scc')!='restricted-v2' or spec.get('automountServiceAccountToken') is not False or any(spec.get(k) for k in ('hostNetwork','hostPID','hostIPC')) or security.get('runAsUser',0)<=0 or security.get('allowPrivilegeEscalation') is not False or security.get('readOnlyRootFilesystem') is not True or security.get('capabilities')!={'drop':['ALL']} or any('hostPath' in v for v in spec['volumes']):
            raise ValueError('unmeasured outer privilege')
    config=read('configuration.json')
    if config.get('immutable') is not True or set(config.get('data',{}))!={'request.json'} or config.get('binaryData'):
        raise ValueError('configuration is not immutable data-only')
    cfg=json.loads(config['data']['request.json'])
    if cfg.get('workerUid')!='' or cfg.get('runtimeSHA256')!=record['attempt']['appliance']['invocation']['runtimeSHA256']:
        raise ValueError('packaged binary provenance mismatch')

    node = profile.get('selectedNode')
    if profile['bindingMode'] == 'WaitForFirstConsumer':
        if not node:
            raise ValueError('missing frozen selected node')
        for file in ('worker.json', 'verifier.json'):
            if read(file)['spec'].get('nodeName') != node:
                raise ValueError('retained Pod placement disagrees')
        for file in ('scratch.json', 'pvc.json'):
            if read(file)['metadata'].get('annotations', {}).get('volume.kubernetes.io/selected-node') != node:
                raise ValueError('retained PVC placement disagrees')
        if read('placement-stopped.json') != dict(uid=read('Pod-'+record['request']['name']+'-placement.json')['metadata']['uid'], removed=True):
            raise ValueError('placement consumer cessation not proven')
    markers = [json.loads(line.split(' ', 1)[1]) for line in (args.evidence/'measurements.txt').read_text().splitlines() if line.startswith('BOOTC_APPLIANCE_MEASUREMENT ')]
    if len(markers) != 1:
        raise ValueError('exactly one bounded guest measurement required')
    measurement = markers[0]
    if measurement.get('schemaVersion') != 1 or measurement.get('sampleIntervalSeconds') != 1 or measurement.get('samplingErrors') is not False or measurement.get('samples', 0) <= 0 or not 0 < measurement.get('elapsedSeconds', 0) <= 7200 or not 0 <= measurement.get('guestCPUNonIdleFraction', -1) <= 1 or not 0 < measurement.get('scratchUsedPeakBytes', 0) < measurement.get('scratchFilesystemBytes', 0) or not 0 < measurement.get('memoryUsedPeakBytes', 0) < measurement.get('guestMemoryBytes', 0):
        raise ValueError('guest measurement is incomplete or outside its bound')
    boot = read('consumer/result.json')
    shutdown = read('consumer/shutdown-result.json')
    if not boot['booted'] or boot['pvcUid'] != record['request']['uid'] or boot['pvUid'] != result['pv']['uid']:
        raise ValueError('external boot/cessation proof missing')
    check_cessation(boot, shutdown, read)
    (args.evidence/'placement-audit.json').write_text(json.dumps(dict(passed=True, selectedNode=node, rawBytes=result['appliance']['bytes'], proof='verified raw bytes, bounded guest measurements, external boot/cessation and retained WFFC placement agreement'), indent=2)+'\n')


if __name__ == '__main__':
    main()
