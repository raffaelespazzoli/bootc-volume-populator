#!/usr/bin/env python3
"""External consumer boot acceptance, intentionally outside the provider lifecycle."""
import argparse
import json
from pathlib import Path
import re
import subprocess
import time
import uuid

BASE=['oc','--context','etl7','--request-timeout=20s','-n','bootc-volume-upload-test']


def get(kind,name=None):
    return json.loads(subprocess.check_output(BASE+['get',kind]+([name] if name else [])+['-o','json'],timeout=30))


def stop_and_wait(name, uid, evidence_dir, recorded_vmi=None, recorded_launcher=None, seconds=180):
    """Stop only the external test VM and retain UID-checked cessation evidence."""
    current = get('vm', name)
    if current['metadata']['uid'] != uid:
        raise ValueError('consumer VM replaced; refusing stop')
    current['spec']['runStrategy'] = 'Halted'
    subprocess.run(BASE+['replace', '-f', '-'], input=json.dumps(current).encode(),
                   check=True, timeout=30, stdout=subprocess.DEVNULL)
    deadline = time.monotonic() + seconds
    while time.monotonic() < deadline:
        vm = get('vm', name)
        if vm['metadata']['uid'] != uid or vm['spec']['runStrategy'] != 'Halted':
            raise ValueError('consumer VM replaced or restarted')
        vmis = get('vmi')['items']
        pods = get('pods')['items']
        owned = [v for v in vmis if any(o['uid'] == uid for o in v['metadata'].get('ownerReferences', []))]
        if len(owned) > 1:
            raise ValueError('ambiguous consumer VMI during shutdown')
        if recorded_vmi is not None:
            same_name = [v for v in vmis if v['metadata']['name'] == recorded_vmi['metadata']['name']]
            if any(v['metadata']['uid'] != recorded_vmi['metadata']['uid'] for v in same_name) or same_name and not owned:
                raise ValueError('consumer VMI replaced during shutdown')
        if owned:
            if recorded_vmi is not None and owned[0]['metadata']['uid'] != recorded_vmi['metadata']['uid']:
                raise ValueError('consumer VMI replaced during shutdown')
            recorded_vmi = owned[0]
        vmi_uid = recorded_vmi['metadata']['uid'] if recorded_vmi else None
        launchers = [p for p in pods if vmi_uid and p['metadata'].get('labels', {}).get('kubevirt.io/created-by') == vmi_uid]
        if len(launchers) > 1:
            raise ValueError('ambiguous consumer launcher during shutdown')
        if recorded_launcher is not None:
            same_name = [p for p in pods if p['metadata']['name'] == recorded_launcher['metadata']['name']]
            if any(p['metadata']['uid'] != recorded_launcher['metadata']['uid'] for p in same_name) or same_name and not launchers:
                raise ValueError('consumer launcher replaced during shutdown')
        if launchers:
            if recorded_launcher is not None and launchers[0]['metadata']['uid'] != recorded_launcher['metadata']['uid']:
                raise ValueError('consumer launcher replaced during shutdown')
            recorded_launcher = launchers[0]
        stopped = (vm.get('status', {}).get('printableStatus') == 'Stopped' and
                   vm.get('status', {}).get('observedGeneration', -1) >= vm['metadata']['generation'])
        vmi_stopped = not owned or owned[0].get('status', {}).get('phase') in ('Succeeded', 'Failed')
        launcher_stopped = not launchers or launchers[0].get('status', {}).get('phase') in ('Succeeded', 'Failed')
        evidence = dict(vm=vm, vmi=recorded_vmi, launcher=recorded_launcher,
                        vmiRemoved=recorded_vmi is not None and not owned,
                        launcherRemoved=recorded_launcher is not None and not launchers)
        (evidence_dir/'shutdown-last.json').write_text(json.dumps(evidence, indent=2)+'\n')
        if stopped and vmi_stopped and launcher_stopped:
            (evidence_dir/'shutdown-result.json').write_text(json.dumps(evidence, indent=2)+'\n')
            return
        time.sleep(3)
    raise TimeoutError('consumer shutdown deadline; PVC and evidence retained')


def main():
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--claim',required=True)
    parser.add_argument('--evidence-dir',type=Path,required=True)
    args=parser.parse_args()
    args.evidence_dir.mkdir(parents=True,exist_ok=False)
    claim=get('pvc',args.claim)
    if claim['status']['phase']!='Bound':raise ValueError('consumer claim not bound')
    pv=get('pv',claim['spec']['volumeName'])
    if pv['spec']['claimRef']['uid']!=claim['metadata']['uid']:raise ValueError('consumer PV claim mismatch')
    records=json.loads(subprocess.check_output(['oc','--context','etl7','--request-timeout=20s','-n','bootc-volume-upload','get','configmaps','-o','json'],timeout=30))['items']
    trusted=[json.loads(cm['data']['request.json']) for cm in records if cm['metadata'].get('labels',{}).get('bootc-volume-populator.redhat-cop.com/request-uid')==claim['metadata']['uid'] and cm['metadata'].get('labels',{}).get('bootc-volume-populator.redhat-cop.com/component')=='request-state']
    if len(trusted)!=1:raise ValueError('missing trusted population record')
    r=trusted[0]
    appliance=r['result'].get('appliance') or {}
    if (r['schemaVersion']!=3 or r['phase']!='succeeded' or r['request']['uid']!=claim['metadata']['uid'] or not r['result']['verified']
        or r['result']['pv']['uid']!=pv['metadata']['uid'] or appliance.get('converterExitCode')!=0 or appliance.get('verifierExitCode')!=0):
        raise ValueError('trusted population evidence mismatch')
    name='story14-consumer-'+str(uuid.uuid4())[:8]
    vm=dict(apiVersion='kubevirt.io/v1',kind='VirtualMachine',metadata=dict(name=name,namespace='bootc-volume-upload-test',labels={'bootc-volume-populator.redhat-cop.com/story14':'external-consumer'}),spec=dict(runStrategy='Once',template=dict(spec=dict(terminationGracePeriodSeconds=30,domain=dict(cpu=dict(cores=2),memory=dict(guest='2Gi'),devices=dict(autoattachPodInterface=False,autoattachSerialConsole=True,logSerialConsole=True,disks=[dict(name='root',disk=dict(bus='virtio'),bootOrder=1)])),volumes=[dict(name='root',persistentVolumeClaim=dict(claimName=args.claim))]))))
    result=subprocess.run(BASE+['create','-f','-','-o','json'],input=json.dumps(vm).encode(),capture_output=True,check=True,timeout=30)
    created=json.loads(result.stdout);uid=created['metadata']['uid']
    (args.evidence_dir/'created.json').write_text(json.dumps(created,indent=2)+'\n')
    (args.evidence_dir/'claim.json').write_text(json.dumps(claim,indent=2)+'\n')
    (args.evidence_dir/'pv.json').write_text(json.dumps(pv,indent=2)+'\n')
    console='';success=False;vmi_uid=None;recorded_vmi=None;recorded_launcher=None
    try:
        deadline=time.monotonic()+900
        while time.monotonic()<deadline:
            vmis=get('vmi')['items']
            owned=[v for v in vmis if any(o['uid']==uid for o in v['metadata'].get('ownerReferences',[]))]
            if len(owned)>1:raise ValueError('ambiguous consumer VMI')
            if owned:
                vmi=owned[0]
                if vmi_uid is not None and vmi_uid!=vmi['metadata']['uid']:raise ValueError('consumer VMI replaced')
                vmi_uid=vmi['metadata']['uid'];recorded_vmi=vmi
                (args.evidence_dir/'vmi.json').write_text(json.dumps(vmi,indent=2)+'\n')
                pods=get('pods')['items'];owned_pods=[p for p in pods if p['metadata'].get('labels',{}).get('kubevirt.io/created-by')==vmi_uid]
                if len(owned_pods)>1:raise ValueError('ambiguous consumer launcher')
                if owned_pods:
                    pod=owned_pods[0]
                    if recorded_launcher is not None and recorded_launcher['metadata']['uid'] != pod['metadata']['uid']:raise ValueError('consumer launcher replaced')
                    recorded_launcher=pod
                    logs=subprocess.run(BASE+['logs',pod['metadata']['name'],'-c','guest-console-log','--tail=-1','--limit-bytes=1048576'],capture_output=True,timeout=30)
                    if logs.returncode==0:
                        console=logs.stdout.decode(errors='replace')
                        (args.evidence_dir/'console.log').write_text(console)
                        clean=re.sub(r'\x1b\[[0-?]*[ -/]*[@-~]','',console)
                        if re.search(r'Reached target .*Multi-User System',clean):
                            (args.evidence_dir/'launcher.json').write_text(json.dumps(pod,indent=2)+'\n')
                            success=True;break
            time.sleep(5)
        if not success:raise TimeoutError('consumer did not reach multi-user target')
        (args.evidence_dir/'result.json').write_text(json.dumps(dict(booted=True,architecture='amd64',firmware='BIOS',vmUid=uid,vmiUid=vmi_uid,pvcUid=claim['metadata']['uid'],pvUid=pv['metadata']['uid'],proof='serial reached Multi-User System'),indent=2)+'\n')
        print('External consumer boot reached multi-user target:',name)
    finally:
        stop_and_wait(name, uid, args.evidence_dir, recorded_vmi, recorded_launcher)



if __name__=='__main__':main()
