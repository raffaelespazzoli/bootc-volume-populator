#!/usr/bin/env python3
"""External boot feasibility after independently verified direct-QEMU conversion."""
import argparse
import importlib.util
import json
from pathlib import Path
import re
import subprocess
import time

SPEC=importlib.util.spec_from_file_location('story14_consumer',Path(__file__).parents[1]/'story14/consumer.py')
consumer=importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(consumer)
BASE=['oc','--context','etl7','--request-timeout=20s','-n','bootc-volume-upload']
consumer.BASE=BASE


def main():
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--evidence',type=Path,required=True)
    parser.add_argument('--suffix',default='boot')
    args=parser.parse_args()
    run=json.loads((args.evidence/'run.json').read_text())
    expected=json.loads((args.evidence/'verified-result.json').read_text())
    created_reader=json.loads((args.evidence/'verifier-created.json').read_text())
    reader=consumer.get('pod',created_reader['metadata']['name'])
    if reader['metadata']['uid']!=created_reader['metadata']['uid'] or reader['status']['phase']!='Succeeded' or reader['status']['containerStatuses'][0]['state']['terminated']['exitCode']!=0:
        raise ValueError('exact successful independent reader required')
    result=json.loads(reader['status']['containerStatuses'][0]['state']['terminated']['message'])
    if result!=expected or result.get('outcome')!='succeeded' or result.get('converterExitCode')!=0:
        raise ValueError('full readback result mismatch')
    name=run['name']
    claim_created=json.loads((args.evidence/('PersistentVolumeClaim-'+name+'-output-created.json')).read_text())
    claim=consumer.get('pvc',claim_created['metadata']['name'])
    if claim['metadata']['uid']!=claim_created['metadata']['uid'] or claim['status']['phase']!='Bound':
        raise ValueError('probe claim replaced or unbound')
    producer=consumer.get('pod',name)
    if producer['metadata']['uid']!=run['uid'] or producer['status']['phase'] not in ('Succeeded','Failed'):
        raise ValueError('producer no longer stopped')
    for kind in ('pods','vmi'):
        for item in consumer.get(kind)['items']:
            if any(v.get('persistentVolumeClaim',{}).get('claimName')==claim['metadata']['name'] for v in item['spec'].get('volumes',[])) and item.get('status',{}).get('phase') not in ('Succeeded','Failed'):
                raise ValueError('active output consumer')
    pv=consumer.get('pv',claim['spec']['volumeName'])
    if pv['spec']['claimRef']['uid']!=claim['metadata']['uid']:
        raise ValueError('probe PV claim identity mismatch')
    name=claim['metadata']['name'].removesuffix('-output')+'-'+args.suffix
    output=args.evidence/('consumer' if args.suffix=='boot' else 'consumer-'+args.suffix)
    output.mkdir(exist_ok=False)
    labels={'bootc-volume-populator.redhat-cop.com/story113':name}
    vm=dict(apiVersion='kubevirt.io/v1',kind='VirtualMachine',metadata=dict(name=name,namespace='bootc-volume-upload',labels=labels),spec=dict(runStrategy='Once',template=dict(metadata=dict(labels=labels),spec=dict(terminationGracePeriodSeconds=30,domain=dict(cpu=dict(cores=2),memory=dict(guest='2Gi'),devices=dict(autoattachPodInterface=False,autoattachSerialConsole=True,logSerialConsole=True,disks=[dict(name='root',disk=dict(bus='virtio'),bootOrder=1)])),volumes=[dict(name='root',persistentVolumeClaim=dict(claimName=claim['metadata']['name']))]))))
    result=subprocess.run(BASE+['create','-f','-','-o','json'],input=json.dumps(vm).encode(),capture_output=True,timeout=30,check=True)
    created=json.loads(result.stdout);uid=created['metadata']['uid']
    (output/'created.json').write_text(json.dumps(created,indent=2)+'\n')
    vmi=None;launcher=None
    try:
        deadline=time.monotonic()+900
        while time.monotonic()<deadline:
            current=consumer.get('vm',name)
            if current['metadata']['uid']!=uid:
                raise ValueError('consumer VM replaced')
            vmis=[x for x in consumer.get('vmi')['items'] if any(o['uid']==uid for o in x['metadata'].get('ownerReferences',[]))]
            if len(vmis)>1:
                raise ValueError('multiple consumer VMIs')
            if vmis:
                if vmi and vmi['metadata']['uid']!=vmis[0]['metadata']['uid']:
                    raise ValueError('consumer VMI replaced')
                vmi=vmis[0]
                if vmi.get('status',{}).get('phase')=='Failed':
                    (output/'failed-vmi.json').write_text(json.dumps(vmi,indent=2))
                    raise ValueError('consumer VMI failed')
                pods=[p for p in consumer.get('pods')['items'] if p['metadata'].get('labels',{}).get('kubevirt.io/created-by')==vmi['metadata']['uid']]
                if len(pods)>1:
                    raise ValueError('multiple consumer launchers')
                if pods:
                    if launcher and launcher['metadata']['uid']!=pods[0]['metadata']['uid']:
                        raise ValueError('consumer launcher replaced')
                    launcher=pods[0]
                    logs=subprocess.run(BASE+['logs',launcher['metadata']['name'],'-c','guest-console-log','--tail=-1','--limit-bytes=1048576'],capture_output=True,timeout=30)
                    clean=re.sub(r'\x1b\[[0-?]*[ -/]*[@-~]','',logs.stdout.decode(errors='replace'))
                    if re.search(r'Reached target [^\r\n]*(?:multi-user\.target|Multi-User System)',clean):
                        (output/'result.json').write_text(json.dumps(dict(booted=True,proof='serial reached Multi-User System',vmUid=uid,vmiUid=vmi['metadata']['uid'],pvcUid=claim['metadata']['uid'],pvUid=pv['metadata']['uid']),indent=2)+'\n')
                        print('Direct-QEMU probe disk reached multi-user target')
                        return
            time.sleep(5)
        raise TimeoutError('external probe boot deadline')
    finally:
        consumer.stop_and_wait(name,uid,output,vmi,launcher)


if __name__=='__main__':
    main()
