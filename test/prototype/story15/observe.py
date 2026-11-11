#!/usr/bin/env python3
"""Bounded observation of exact probe identities and sanitized serial markers."""
import argparse
import json
from pathlib import Path
import subprocess
import time

BASE = ['oc','--context','etl7','--request-timeout=20s','-n','bootc-volume-upload']


def main():
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--evidence',type=Path,required=True)
    parser.add_argument('--seconds',type=int,default=60)
    args=parser.parse_args()
    if not 1 <= args.seconds <= 600:
        raise ValueError('observation bound must be 1..600 seconds')
    created=json.loads((args.evidence/'VirtualMachine.json').read_text())
    name=created['metadata']['name'];uid=created['metadata']['uid']
    deadline=time.monotonic()+args.seconds
    while time.monotonic()<deadline:
        objects=json.loads(subprocess.check_output(BASE+['get','vm,vmi,pod,pvc','-l','bootc-volume-populator.redhat-cop.com/story15='+name,'-o','json'],timeout=30))
        (args.evidence/'observed.json').write_text(json.dumps(objects,indent=2)+'\n')
        vms=[o for o in objects['items'] if o['kind']=='VirtualMachine']
        vmis=[o for o in objects['items'] if o['kind']=='VirtualMachineInstance']
        if len(vms)!=1 or vms[0]['metadata']['uid']!=uid or len(vmis)>1:
            raise ValueError('probe VM identity contradiction')
        if vmis and not any(o['uid']==uid for o in vmis[0]['metadata'].get('ownerReferences',[])):
            raise ValueError('probe VMI owner contradiction')
        pods=[o for o in objects['items'] if o['kind']=='Pod' and o['metadata'].get('labels',{}).get('kubevirt.io/created-by')==(vmis[0]['metadata']['uid'] if vmis else None)]
        if len(pods)>1:
            raise ValueError('multiple launchers')
        if pods:
            pod=pods[0]
            logs=subprocess.run(BASE+['logs',pod['metadata']['name'],'-c','guest-console-log','--tail=-1','--limit-bytes=1048576'],capture_output=True,timeout=30)
            markers=[line for line in logs.stdout.decode(errors='replace').splitlines() if line.startswith(('STORY15_PLAN ','STORY15_MAPPING ','STORY15_MEASURE ','STORY15_GEOMETRY ','bootc-converter stage='))]
            (args.evidence/'progress.txt').write_text('\n'.join(markers)+'\n')
            if pod['status']['phase'] in ('Succeeded','Failed') and vmis[0]['status']['phase'] in ('Succeeded','Failed'):
                print('\n'.join(markers))
                result=[line for line in markers if line.startswith(('STORY15_PLAN ','STORY15_MAPPING ','STORY15_MEASURE '))]
                if len(result)!=1:
                    raise ValueError('exactly one probe result required')
                value=json.loads(result[0].split(' ',1)[1])
                (args.evidence/'result.json').write_text(json.dumps(value,indent=2)+'\n')
                raise SystemExit(value.get('exit',0))
        time.sleep(5)
    print('probe still pending/running; evidence retained')
    raise SystemExit(2)


if __name__=='__main__':
    main()
