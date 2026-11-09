#!/usr/bin/env python3
"""Render only a read-only partial-output diagnostic from explicit interruption evidence."""
import argparse
import base64
import importlib.util
import json
from pathlib import Path
import subprocess
import uuid

import yaml
import experiment as converter

HERE = Path(__file__).resolve().parent
spec = importlib.util.spec_from_file_location('render_verifier', HERE/'render-verifier.py')
remount = importlib.util.module_from_spec(spec)
spec.loader.exec_module(remount)


def eligible(inputs, fault, interruption, inventory, vm, claims, vmis, pods):
    args = argparse.Namespace(**inputs)
    converter.validate(args)
    if not inputs.get('test_fault_after_partial_copy'):
        raise ValueError('explicit fault-run evidence required')
    converter.fault_from_console('BOOTC_VM_FAULT_READY '+json.dumps(fault), args)
    if (interruption.get('runId') != args.run_id or interruption.get('fault') != fault or
            interruption.get('writerCessationConfirmed') is not True or
            interruption.get('conversionSuccessAccepted') is not False or
            interruption.get('retryRequiresFreshClaims') is not True):
        raise ValueError('interruption proof missing or inconsistent')
    recorded_vm = next(i for i in inventory if i['kind']=='VirtualMachine')
    if (vm['metadata']['uid'] != recorded_vm['uid'] or interruption['vmUid'] != recorded_vm['uid'] or
            vm['metadata'].get('labels', {}).get(converter.LABEL) != args.run_id or vm['spec'].get('runStrategy') != 'Halted'):
        raise ValueError('owned converter VM must remain halted')
    recorded_claims = [i for i in inventory if i['kind']=='PersistentVolumeClaim']
    if interruption.get('claims') != recorded_claims:
        raise ValueError('interruption claim inventory mismatch')
    output_name = recorded_vm['name']+'-output'
    output = None
    for item in recorded_claims:
        matches = [c for c in claims if c['metadata']['name']==item['name']]
        if len(matches)!=1:
            raise ValueError('missing or ambiguous retained claim')
        claim=matches[0]
        if (claim['metadata']['uid']!=item['uid'] or claim['metadata']['namespace']!=converter.NAMESPACE or
                claim['metadata'].get('labels',{}).get(converter.LABEL)!=args.run_id):
            raise ValueError('retained claim identity mismatch')
        if item['name']==output_name:
            output=claim
    if output is None or output.get('status',{}).get('phase')!='Bound' or not converter.contains(output['spec'],
            dict(volumeMode='Block', storageClassName='ontap-san', accessModes=['ReadWriteOnce'], resources=dict(requests=dict(storage='20Gi')))):
        raise ValueError('output claim constraints mismatch')
    if not converter.writers_stopped(vmis,pods,{i['name'] for i in recorded_claims},recorded_vm['uid'],interruption['vmiUid'],interruption['podUid']):
        raise ValueError('old claim still has potentially active user')
    return output


def render(fault, claim, verification_id):
    # Artifact expectations are not a fabricated conversion success result.
    identity=dict(runId=fault['runId'], source=fault['source'], bytes=fault['artifactBytes'], sha256=fault['sha256'],
                  writtenBytes=fault['writtenBytes'], prefixSha256=fault['prefixSha256'], diagnostic='interrupted-partial-copy')
    objects,expected=remount.render(identity,claim,verification_id)
    cloud=yaml.safe_load(base64.b64decode(objects[0]['data']['userdata']))
    cloud['write_files'].append(dict(path='/usr/local/lib/bootc/guest-partial.py',permissions='0644',content=(HERE/'guest-partial.py').read_text()))
    for file in cloud['write_files']:
        if file['path'].endswith('.service'):
            file['content']=file['content'].replace('/usr/local/lib/bootc/guest-verify.py','/usr/local/lib/bootc/guest-partial.py')
    objects[0]['data']['userdata']=base64.b64encode(('#cloud-config\n'+yaml.safe_dump(cloud)).encode()).decode()
    return objects,expected


def result_from_console(console,expected):
    records=[json.loads(line[len('BOOTC_VM_PARTIAL_RESULT '):]) for line in converter.clean_console(console).splitlines()
             if line.startswith('BOOTC_VM_PARTIAL_RESULT ')]
    if len(records)!=1:
        raise ValueError('exactly one partial diagnostic result required')
    result=records[0]
    if (result.get('schemaVersion')!=1 or result.get('exitCode')!=0 or result.get('fullOutputAccepted') is not False or
            any(result.get(k)!=expected[k] for k in ('verificationId','runId','source','outputPVCUid','writtenBytes','bytes','sha256','prefixSha256'))):
        raise ValueError('failed or mismatched partial diagnostic')
    return result


def main():
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--context',required=True,choices=['etl7'])
    parser.add_argument('--interruption-evidence',type=Path,required=True)
    parser.add_argument('--evidence-dir',type=Path,required=True)
    parser.add_argument('--verification-id',default=str(uuid.uuid4()))
    parser.add_argument('--check-live',action='store_true',help='required before execution; read-only namespace-wide checks')
    args=parser.parse_args()
    read=lambda name:json.loads((args.interruption_evidence/name).read_text())
    inputs,fault,interruption,inventory=read('inputs.json'),read('fault-ready.json'),read('interruption.json'),read('inventory.json')
    if inputs['context']!=args.context:
        raise ValueError('context mismatch')
    if args.check_live:
        def get(kind,name=None):
            cmd=['kubectl','--context',args.context,'--request-timeout=20s','-n',converter.NAMESPACE,'get',kind]
            return json.loads(subprocess.check_output([*cmd,*([name] if name else []),'-o','json'],timeout=30))
        vmname=next(i['name'] for i in inventory if i['kind']=='VirtualMachine')
        vm,claims,vmis,pods=get('vm',vmname),get('pvc')['items'],get('vmi')['items'],get('pods')['items']
    else:
        observation=read('interruption-writer-observation.json')
        vm,claims,vmis,pods=read('vm-final.json'),read('pvc-final.json')['items'],observation['vmis'],observation['pods']
    claim=eligible(inputs,fault,interruption,inventory,vm,claims,vmis,pods)
    objects,expected=render(fault,claim,args.verification_id)
    args.evidence_dir.mkdir(parents=True,exist_ok=False)
    (args.evidence_dir/'manifest.yaml').write_text(yaml.safe_dump_all(objects,sort_keys=False))
    (args.evidence_dir/'expected.json').write_text(json.dumps(expected,indent=2)+'\n')
    (args.evidence_dir/'eligibility.json').write_text(json.dumps(dict(live=args.check_live,vm=vm,claims=claims,vmis=vmis,pods=pods),indent=2)+'\n')
    print('Rendered only; require fresh live checks and server admission review before authorized create.')


if __name__=='__main__':
    main()
