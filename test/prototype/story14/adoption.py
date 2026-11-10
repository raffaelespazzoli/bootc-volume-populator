#!/usr/bin/env python3
"""Check retained invocation identity across a target controller restart/reinstall."""
import argparse
import hashlib
import json
from pathlib import Path
import subprocess

BASE=['oc','--context','etl7','--request-timeout=20s','-n','bootc-volume-upload']


def get(kind,name):
    return json.loads(subprocess.check_output(BASE+['get',kind,name,'-o','json'],timeout=30))


def main():
    p=argparse.ArgumentParser(description=__doc__)
    p.add_argument('--record',type=Path,required=True);p.add_argument('--values',type=Path,required=True)
    p.add_argument('--action',choices=['restart','reinstall','upgrade'],required=True);p.add_argument('--evidence-dir',type=Path,required=True)
    a=p.parse_args();a.evidence_dir.mkdir(parents=True,exist_ok=False)
    known=json.loads(a.record.read_text());before=get('cm',known['metadata']['name']);r=json.loads(before['data']['request.json']);attempt=r['attempt']
    if r['phase']!='in-progress' or not attempt['vm'].get('launchers'):raise ValueError('active recorded writer required')
    (a.evidence_dir/'before.json').write_text(json.dumps(before,indent=2)+'\n')
    if a.action=='restart':
        subprocess.run(BASE+['rollout','restart','deployment/story14-bootc'],check=True,timeout=30)
        subprocess.run(BASE+['rollout','status','deployment/story14-bootc','--timeout=180s'],check=True,timeout=200)
    else:
        if a.action == 'upgrade':
            h=hashlib.sha256()
            for path in sorted((Path(__file__).resolve().parents[3]/'internal/worker/payload').glob('*.py')):
                h.update(path.name.encode()+b'\0'+path.read_bytes()+b'\0')
            values=json.loads(a.values.read_text())
            if h.hexdigest()!=attempt['vm']['invocation']['payloadSHA256']:
                raise ValueError('upgrade embedded payload differs')
            for field in ['applianceImage','builderImage','verifierImage']:
                if values['worker'][field]!=attempt['vm']['invocation'][field]:raise ValueError('upgrade invocation differs')
            (a.evidence_dir/'compatible-payload.json').write_text(json.dumps({'payloadSHA256':h.hexdigest(),'controllerImage':values['controller']['image']},indent=2)+'\n')
        if a.action == 'reinstall':
            subprocess.run(['helm','--kube-context','etl7','uninstall','story14','--namespace','bootc-volume-upload','--wait','--timeout','180s'],check=True,timeout=200)
            items=[('cm',{'name':before['metadata']['name'],'uid':before['metadata']['uid']})]+[(k,i) for k,i in [('vm',attempt['worker']),('vmi',attempt['vm']['vmi']),('pvc',attempt['scratch']),('pvc',r['prime']),('secret',attempt['vm']['payloadSecret'])]]+[('pod',i) for i in attempt['vm']['launchers']]
            if attempt.get('credentialCopy'):items.append(('secret',attempt['credentialCopy']))
            retained=[]
            for kind,i in items:
                actual=get(kind,i['name'])
                if actual['metadata']['uid']!=i['uid']:raise ValueError('retained resource identity changed')
                retained.append(dict(kind=kind,name=i['name'],uid=i['uid']))
            (a.evidence_dir/'retained.json').write_text(json.dumps(retained,indent=2)+'\n')
        subprocess.run(['helm','--kube-context','etl7','upgrade','--install','story14','charts/bootc-volume-populator','--namespace','bootc-volume-upload','-f',str(a.values),'--wait','--timeout','180s'],check=True,timeout=240)
    after=get('cm',before['metadata']['name']);observed=json.loads(after['data']['request.json'])
    if before['metadata']['uid']!=after['metadata']['uid'] or r['input']!=observed['input']:raise ValueError('trusted record or frozen input changed')
    for key in ['worker','sequence','ordinal','scratch','credentialCopy']:
        if attempt.get(key)!=observed['attempt'].get(key):raise ValueError('attempt identity changed')
    for key in ['invocationId','invocation','vmi','launchers','payloadSecret']:
        if attempt['vm'].get(key)!=observed['attempt']['vm'].get(key):raise ValueError('VM invocation identity changed')
    (a.evidence_dir/'after.json').write_text(json.dumps(after,indent=2)+'\n')
    print('Retained current invocation across',a.action,'; subsequent population success remains a separate gate')


if __name__=='__main__':main()
