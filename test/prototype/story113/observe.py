#!/usr/bin/env python3
"""Collect exact probe identities, then independently read only stopped output."""
import argparse
import json
from pathlib import Path
import subprocess
import time

NS='bootc-volume-upload'
VERIFIER='quay.io/raffaelespazzoli/bootc-volume-upload-worker@sha256:fce9885571e094397f476bf25ad783c6a8d3e5c4183785e50be9e7c884d2ce58'


def get(kind,name):
    command=['kubectl','--context','etl7','--request-timeout=15s','-n',NS,'get',kind]+([name] if name else [])+['-o','json']
    for attempt in range(3):
        try:
            return json.loads(subprocess.check_output(command,timeout=20))
        except (subprocess.TimeoutExpired,subprocess.CalledProcessError):
            if attempt==2:
                raise
            time.sleep(2)


def main():
    p=argparse.ArgumentParser()
    p.add_argument('--evidence',type=Path,required=True)
    p.add_argument('--verify',action='store_true')
    p.add_argument('--reader-suffix',default='read')
    args=p.parse_args()
    run=json.loads((args.evidence/'run.json').read_text()); name=run['name']
    pod=get('pod',name)
    if pod['metadata']['uid'] != run['uid']:
        raise ValueError('replaced writer')
    (args.evidence/'writer-observed.json').write_text(json.dumps(pod,indent=2))
    log=subprocess.run(['kubectl','--context','etl7','-n',NS,'logs',name,'--limit-bytes=1048576'],capture_output=True,check=True).stdout
    (args.evidence/'console.log').write_bytes(log)
    events=json.loads(subprocess.check_output(['kubectl','--context','etl7','-n',NS,'get','events','--field-selector','involvedObject.uid='+run['uid'],'-o','json']))
    (args.evidence/'events.json').write_text(json.dumps(events,indent=2))
    print(pod['status']['phase'])
    if not args.verify:
        return
    if pod['status']['phase'] not in ('Succeeded','Failed') or len(pod['status'].get('containerStatuses',[])) != 1 or 'terminated' not in pod['status']['containerStatuses'][0]['state']:
        raise ValueError('writer cessation unproven')
    for other in get('pods','')['items']:
        if other['status'].get('phase') in ('Succeeded','Failed'):
            continue
        if any(v.get('persistentVolumeClaim',{}).get('claimName') in (name+'-output',name+'-scratch') for v in other['spec'].get('volumes',[])):
            raise ValueError('competing volume user')
    for instance in get('vmi','')['items']:
        if instance['status'].get('phase') in ('Succeeded','Failed'):
            continue
        if any(v.get('persistentVolumeClaim',{}).get('claimName') in (name+'-output',name+'-scratch') for v in instance['spec'].get('volumes',[])):
            raise ValueError('competing guest volume user')
    for v in ('scratch','output'):
        pvc=get('pvc',name+'-'+v)
        created=json.loads((args.evidence/('PersistentVolumeClaim-'+name+'-'+v+'-created.json')).read_text())
        if pvc['metadata']['uid'] != created['metadata']['uid']:
            raise ValueError('replaced volume')
        (args.evidence/(v+'-observed.json')).write_text(json.dumps(pvc,indent=2))
    cfg=run['config'];expected={} if cfg.get('runtimeSHA256') else {k:cfg[v] for k,v in {'StorageVersion':'storageVersion','RequestedBytes':'requestedBytes','InvocationID':'invocationId','RequestUID':'requestUid','AttemptSequence':'attemptSequence','SourceDigest':'sourceDigest','PayloadSHA256':'payloadSHA256','ArtifactBytes':'artifactBytes'}.items()}
    flag='--expectation'
    if cfg.get('runtimeSHA256'):
        expected={k:cfg[v] for k,v in {'InvocationID':'invocationId','RequestUID':'requestUid','AttemptSequence':'attemptSequence','SourceDigest':'sourceDigest','RuntimeSHA256':'runtimeSHA256','RequestedBytes':'requestedBytes'}.items()}
        expected['WorkerUID']=run['uid']
        flag='--appliance-expectation'
    verifier={'apiVersion':'v1','kind':'Pod','metadata':{'name':name+'-'+args.reader_suffix,'namespace':NS,'labels':{'story113-probe':name},'annotations':{'openshift.io/required-scc':'restricted-v2'}},'spec':{'restartPolicy':'Never','activeDeadlineSeconds':900,'serviceAccountName':name,'automountServiceAccountToken':False,'securityContext':{'runAsNonRoot':True,'seccompProfile':{'type':'RuntimeDefault'}},'nodeSelector':pod['spec'].get('nodeSelector',{}),'containers':[{'name':'verifier','image':run.get('verifierImage') or VERIFIER,'args':[flag,json.dumps(expected)],'securityContext':{'allowPrivilegeEscalation':False,'readOnlyRootFilesystem':True,'capabilities':{'drop':['ALL']}},'volumeDevices':[{'name':v,'devicePath':'/dev/'+v} for v in ('scratch','output')],'resources':{'requests':{'cpu':'100m','memory':'64Mi'},'limits':{'cpu':'1','memory':'128Mi'}},'terminationMessagePolicy':'File'}],'volumes':[{'name':v,'persistentVolumeClaim':{'claimName':name+'-'+v,'readOnly':True}} for v in ('scratch','output')]}}
    if get('pvc',name+'-output')['spec']['volumeMode']=='Filesystem':
        c=verifier['spec']['containers'][0]
        c['args']+=['--output-mode','Filesystem','--output','/output/disk.img']
        c['volumeDevices']=c['volumeDevices'][:1]
        c['volumeMounts']=[{'name':'output','mountPath':'/output','readOnly':True}]
    target=args.evidence/'verifier.json';target.write_text(json.dumps(verifier,indent=2))
    result=subprocess.run(['kubectl','--context','etl7','create','-f',str(target),'-o','json'],check=True,capture_output=True)
    (args.evidence/'verifier-created.json').write_bytes(result.stdout)
    print('Created independent reader')


if __name__=='__main__':
    main()
