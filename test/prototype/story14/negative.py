#!/usr/bin/env python3
"""Run one fresh negative request with an explicitly test-only controller pin."""
import argparse
import json
from pathlib import Path
import subprocess
import time

PREFIX='bootc-volume-populator.redhat-cop.com/'
BASE=['oc','--context','etl7','--request-timeout=20s']


def get(kind,ns,name=None,selector=None):
    cmd=BASE+['-n',ns,'get',kind]+([name] if name else [])+(['-l',selector] if selector else [])+['-o','json']
    return json.loads(subprocess.check_output(cmd,timeout=30))


def main():
    p=argparse.ArgumentParser(description=__doc__)
    p.add_argument('--pin',type=Path,required=True);p.add_argument('--values',type=Path,required=True)
    p.add_argument('--name',required=True);p.add_argument('--evidence-dir',type=Path,required=True)
    p.add_argument('--observe-only-uid',help='Resume read-only observation of this exact existing request UID')
    a=p.parse_args();pin=json.loads(a.pin.read_text());case=pin['case']
    if case not in ['partial','corrupt','exit-mismatch','exit-alias'] or pin.get('realConversion') is not False or not pin['controllerImage'].startswith('quay.io/raffaelespazzoli/bootc-volume-upload-controller@sha256:'):raise ValueError('test-only pin required')
    a.evidence_dir.mkdir(parents=True,exist_ok=False)
    values=json.loads(a.values.read_text());values['controller']['image']=pin['controllerImage']
    if a.observe_only_uid:
        uid=a.observe_only_uid
    else:
        # Different embedded payloads cannot adopt an active older invocation.
        prior=get('cm','bootc-volume-upload',selector=PREFIX+'installation-id='+values['installationId']+','+PREFIX+'component=request-state')['items']
        for cm in prior:
            r=json.loads(cm['data']['request.json'])
            if r['phase'] not in ['succeeded','failed'] or any(r['cleanup'][k] not in ['complete','not-created'] for k in ['worker','credentials','scratch']):
                raise ValueError('prior attempt temporary cleanup is incomplete')
        vf=a.evidence_dir/'values.json';vf.write_text(json.dumps(values,indent=2)+'\n')
        subprocess.run(['helm','--kube-context','etl7','upgrade','--install','story14','charts/bootc-volume-populator','--namespace','bootc-volume-upload','-f',str(vf),'--wait','--timeout','180s'],check=True,timeout=240)
        subprocess.run(['python3','test/prototype/story14/request.py','--name',a.name,'--credential','explicit'],check=True,timeout=90)
        uid=get('pvc','bootc-volume-upload-test',a.name)['metadata']['uid']
    deadline=time.monotonic()+1800
    expected='ResultInvalid' if case in ['exit-mismatch','exit-alias'] else 'OutputVerificationFailed'
    while time.monotonic()<deadline:
        pvc=get('pvc','bootc-volume-upload-test',a.name)
        if pvc['metadata']['uid']!=uid or pvc['spec'].get('volumeName') or pvc['status']['phase']=='Bound':raise ValueError('negative output handed off or request replaced')
        for pod in get('pods','bootc-volume-upload',selector=PREFIX+'request-uid='+uid)['items']:
            (a.evidence_dir/(pod['metadata']['name']+'.json')).write_text(json.dumps(pod,indent=2)+'\n')
        cms=get('cm','bootc-volume-upload',selector=PREFIX+'request-uid='+uid+','+PREFIX+'component=request-state')['items']
        if len(cms)>1:raise ValueError('ambiguous request record')
        if cms:
            cm=cms[0];r=json.loads(cm['data']['request.json']);(a.evidence_dir/'record.json').write_text(json.dumps(cm,indent=2)+'\n')
            if r.get('result') or r['phase']=='succeeded':raise ValueError('invalid output accepted')
            if r['phase']=='failed':
                if r['reason']!=expected or not r['attempt']['vm'].get('writersStoppedAt') or not r['attempt']['vm'].get('verifier'):raise ValueError('wrong negative failure boundary')
                if all(r['cleanup'][x]=='complete' for x in ['worker','credentials','scratch']):
                    prime=get('pvc','bootc-volume-upload',r['prime']['name'])
                    pv=get('pv','bootc-volume-upload',prime['spec']['volumeName'])
                    ref=pv['spec']['claimRef']
                    if prime['metadata']['uid']!=r['prime']['uid'] or ref['uid']!=r['prime']['uid'] or ref['name']!=r['prime']['name'] or ref['namespace']!='bootc-volume-upload':raise ValueError('failed prime PV handed off')
                    (a.evidence_dir/'pvc.json').write_text(json.dumps(pvc,indent=2)+'\n')
                    (a.evidence_dir/'prime.json').write_text(json.dumps(prime,indent=2)+'\n')
                    (a.evidence_dir/'pv.json').write_text(json.dumps(pv,indent=2)+'\n')
                    (a.evidence_dir/'result.json').write_text(json.dumps(dict(case=case,realConversion=False,reason=expected,handoffRejected=True,temporaryResourcesCleaned=True,pvcUid=uid,primeUid=r['prime']['uid'],pvUid=pv['metadata']['uid'],verifierUid=r['attempt']['vm']['verifier']['uid']),indent=2)+'\n')
                    print('Verified target negative handoff rejection:',case,expected);return
        time.sleep(2)
    raise TimeoutError('negative case deadline; resources retained')


if __name__=='__main__':main()
