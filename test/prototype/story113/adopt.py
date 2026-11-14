#!/usr/bin/env python3
"""Exercise retained mixed runtimes across mode change and Helm reinstall."""
import argparse
import copy
import json
from pathlib import Path
import subprocess
import time
import matrix


def load_record(claim):
    pvc=matrix.get('pvc',claim,matrix.USER)
    uid=pvc['metadata']['uid']
    records=[cm for cm in matrix.get('configmaps')['items'] if cm['metadata'].get('labels',{}).get(matrix.PREFIX+'request-uid')==uid and cm['metadata'].get('labels',{}).get(matrix.PREFIX+'component')=='request-state']
    if len(records)!=1:
        raise ValueError('exact retained record required')
    return records[0],json.loads(records[0]['data']['request.json'])


def frozen(r):
    a=r.get('attempt') or {}
    runtime=a.get('appliance') or a.get('vm') or {}
    return dict(schemaVersion=r['schemaVersion'],installationId=r['installationId'],request=r['request'],input=r.get('input'),nextAttemptSequence=r['nextAttemptSequence'],attemptsStarted=r['cycle']['attemptsStarted'],sequence=a.get('sequence'),ordinal=a.get('ordinal'),startedAt=a.get('startedAt'),worker=a.get('worker'),scratch=a.get('scratch'),credentialCopy=a.get('credentialCopy'),invocation=runtime.get('invocation'),invocationId=runtime.get('invocationId'),configuration=runtime.get('configMap'),payload=runtime.get('payloadSecret'))


def identities(cm,r):
    objects=[('configmap',dict(name=cm['metadata']['name'],uid=cm['metadata']['uid']))]
    a=r.get('attempt') or {};runtime=a.get('appliance') or a.get('vm') or {}
    if r['phase']=='in-progress':
        if not a.get('worker') or not a.get('scratch'):
            raise ValueError('active migration case requires admitted writer')
        objects.extend([('pod' if r['schemaVersion']==3 else 'vm',a['worker']),('pvc',a['scratch']),('pvc',r['prime'])])
        if r['schemaVersion']==3:
            objects.append(('configmap',runtime['configMap']))
        else:
            objects.extend([('vmi',runtime['vmi']),('secret',runtime['payloadSecret'])])
            objects.extend(('pod',i) for i in runtime['launchers'])
        if a.get('credentialCopy'):
            objects.append(('secret',a['credentialCopy']))
    if r.get('result'):
        objects.append(('pv',r['result']['pv']))
    return objects


def uid(kind,name):
    # For Secrets emit UID only, never read credential bytes into this harness.
    command=matrix.BASE+['-n',matrix.SYSTEM,'get',kind,name,'-o','jsonpath={.metadata.uid}']
    return subprocess.check_output(command,timeout=30).decode()


def main():
    p=argparse.ArgumentParser(description=__doc__)
    p.add_argument('--claim',action='append',required=True)
    p.add_argument('--values',type=Path,required=True)
    p.add_argument('--legacy-values',type=Path,required=True)
    p.add_argument('--evidence',type=Path,required=True)
    args=p.parse_args();args.evidence.mkdir(parents=True,exist_ok=False)
    values=json.loads(args.values.read_text());legacy=json.loads(args.legacy_values.read_text())
    if values['installationId']!=legacy['installationId'] or values['worker']['mode']!='appliance':
        raise ValueError('stable installation and appliance restore values required')
    before={};retained=[];active=set()
    for claim in args.claim:
        cm,r=load_record(claim);before[claim]=(cm,r)
        matrix.save(args.evidence/(claim+'-before.json'),cm)
        retained.extend(identities(cm,r))
        if r['phase']=='in-progress':active.add(r['schemaVersion'])
    if not {2,3}.issubset(active):
        raise ValueError('both VM and appliance active cases are required')
    changed=copy.deepcopy(values)
    changed['worker']['mode']='vm'
    changed['worker']['candidate']['enabled']=False
    for field in ('applianceImage','builderImage','verifierImage'):
        changed['worker'][field]=legacy['worker'][field]
    journal=[]
    def command(argv,label,timeout=240):
        result=subprocess.run(argv,capture_output=True,timeout=timeout)
        (args.evidence/(label+'.log')).write_bytes(result.stdout+result.stderr)
        journal.append(dict(command=argv,exit=result.returncode))
        matrix.save(args.evidence/'commands.json',journal);result.check_returncode()
    def deploy(v,label):
        path=args.evidence/(label+'-values.json');matrix.save(path,v)
        command(['helm','--kube-context','etl7','upgrade','--install','story14',str(matrix.ROOT/'charts/bootc-volume-populator'),'--namespace',matrix.SYSTEM,'-f',str(path),'--wait','--timeout','180s'],label)
    def check(label):
        for claim,(cm,r) in before.items():
            current,after=load_record(claim)
            matrix.save(args.evidence/(claim+'-'+label+'.json'),current)
            if current['metadata']['uid']!=cm['metadata']['uid'] or frozen(after)!=frozen(r) or r.get('result') and after.get('result')!=r['result'] or r['phase']=='in-progress' and after['phase']=='failed':
                raise ValueError('retained runtime identity changed or failed')
    try:
        deploy(changed,'changed-mode')
        deadline=time.monotonic()+120
        while time.monotonic()<deadline:
            check('changed-mode')
            lease=matrix.get('lease','bootc-populator-'+values['installationId'])
            leaders=[p['metadata']['name'] for p in matrix.get('pods')['items'] if p['metadata'].get('labels',{}).get('app.kubernetes.io/instance')=='story14' and '--worker-mode=vm' in p['spec']['containers'][0].get('args',[]) and p['status'].get('phase')=='Running']
            if lease['spec'].get('holderIdentity') in leaders:
                matrix.save(args.evidence/'changed-mode-lease.json',lease);break
            time.sleep(3)
        else:raise TimeoutError('replacement controller did not acquire lease')
        command(['helm','--kube-context','etl7','uninstall','story14','--namespace',matrix.SYSTEM,'--wait','--timeout','180s'],'uninstall')
        for kind,item in retained:
            if uid(kind,item['name'])!=item['uid']:
                raise ValueError('uninstall changed a retained resource')
        matrix.save(args.evidence/'retained.json',[dict(kind=k,**i) for k,i in retained])
        deploy(values,'reinstall')
        check('reinstalled')
        matrix.save(args.evidence/'result.json',dict(passed=True,mixedRuntimeVersions=[2,3],claims=args.claim,proof='frozen runtime identities across mode change and uninstall/reinstall; subsequent completion remains required'))
    finally:
        deploy(values,'restored')


if __name__=='__main__':main()
