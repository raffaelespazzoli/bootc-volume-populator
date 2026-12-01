#!/usr/bin/env python3
"""Bounded read-only acceptance observation with sanitized diagnostics retained."""
import argparse
import json
from pathlib import Path
import subprocess
import time

PREFIX='bootc-volume-populator.redhat-cop.com/'
BASE=['oc','--context','etl7','--request-timeout=20s']


def get(kind,namespace,name=None):
    return json.loads(subprocess.check_output(BASE+['-n',namespace,'get',kind]+([name] if name else [])+['-o','json'],timeout=30))


def main():
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--name',required=True)
    parser.add_argument('--evidence-dir',type=Path,required=True)
    parser.add_argument('--seconds',type=int,default=4200)
    args=parser.parse_args()
    if not 1<=args.seconds<=4500:raise ValueError('bounded observation required')
    args.evidence_dir.mkdir(parents=True,exist_ok=False)
    expected=get('pvc','bootc-volume-upload-test',args.name)['metadata']['uid']
    deadline=time.monotonic()+args.seconds
    success=False
    try:
        while time.monotonic()<deadline:
            pvc=get('pvc','bootc-volume-upload-test',args.name)
            if pvc['metadata']['uid']!=expected:raise ValueError('request replaced')
            records=get('configmaps','bootc-volume-upload')['items']
            matches=[cm for cm in records if cm['metadata'].get('labels',{}).get(PREFIX+'request-uid')==expected and cm['metadata'].get('labels',{}).get(PREFIX+'component')=='request-state']
            if len(matches)>1:raise ValueError('ambiguous trusted record')
            if matches:
                cm=matches[0];r=json.loads(cm['data']['request.json'])
                (args.evidence_dir/'record.json').write_text(json.dumps(cm,indent=2)+'\n')
                if r['phase']=='failed':raise ValueError('population failed: '+r['reason'])
                if r['phase']=='succeeded':
                    # The record may advance after the earlier PVC read. Observe
                    # binding again after trusted success, and recheck its UID.
                    pvc=get('pvc','bootc-volume-upload-test',args.name)
                    result=r['result'];pv=get('pv','bootc-volume-upload',result['pv']['name'])
                    claimref=pv['spec']['claimRef']
                    appliance=result.get('appliance') or {}
                    if (r['schemaVersion']!=3 or r['request']['uid']!=expected or pvc['metadata']['uid']!=expected or not result.get('verified')
                        or appliance.get('converterExitCode')!=0 or appliance.get('verifierExitCode')!=0
                        or pvc['status']['phase']!='Bound' or pvc['spec']['volumeName']!=pv['metadata']['name']
                        or pv['metadata']['uid']!=result['pv']['uid'] or claimref['uid']!=expected
                        or claimref['namespace']!='bootc-volume-upload-test' or claimref['name']!=args.name):
                        raise ValueError('trusted handoff mismatch')
                    (args.evidence_dir/'pv.json').write_text(json.dumps(pv,indent=2)+'\n')
                    success=True
                    break
            time.sleep(5)
        if not success:raise TimeoutError('population deadline; resources retained')
        print('Verified original PVC/PV UID handoff:',args.name)
    finally:
        for kind,namespace,name in [('pvc','bootc-volume-upload-test',args.name),('pods','bootc-volume-upload',None),('vm','bootc-volume-upload',None),('vmi','bootc-volume-upload',None),('events','bootc-volume-upload',None)]:
            try:(args.evidence_dir/(kind+'.json')).write_text(json.dumps(get(kind,namespace,name),indent=2)+'\n')
            except Exception:pass
        try:
            result=subprocess.run(BASE+['-n','bootc-volume-upload','logs','deployment/story14-bootc','--tail=200'],capture_output=True,timeout=30)
            if result.returncode != 0:
                raise RuntimeError('controller diagnostics unavailable')
            (args.evidence_dir/'controller.log').write_bytes(result.stdout)
        except Exception:
            # Diagnostic failures must not mask the population exception or
            # leak command output. Retain a fixed bounded note when possible.
            try:
                (args.evidence_dir/'diagnostic-failure.txt').write_text('Controller log collection failed or timed out.\n')
            except OSError:
                pass


if __name__=='__main__':main()
