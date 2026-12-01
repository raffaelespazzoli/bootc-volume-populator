#!/usr/bin/env python3
"""Run pinned nonroot OCI composition with no PVC or Kubernetes API identity."""
import argparse
import base64
import json
from pathlib import Path
import re
import subprocess
import time

REPO='quay.io/raffaelespazzoli/bootc-volume-upload-worker'
NS='bootc-volume-upload'


def main():
    raise SystemExit("retired publication path; use hack/worker-appliance/cloud-release.py")
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--build',type=Path,required=True)
    parser.add_argument('--authfile',type=Path,required=True)
    parser.add_argument('--tool-image',required=True)
    args=parser.parse_args()
    if args.authfile.stat().st_mode & 0o077 or not re.fullmatch(re.escape(REPO)+r'@sha256:[a-f0-9]{64}',args.tool_image):raise ValueError('private auth and pinned tooling required')
    evidence=args.build/'cluster-composition';evidence.mkdir(exist_ok=False)
    published=json.loads((args.build/'cluster-package/published.json').read_text());bootstrap=json.loads((args.build/'bootstrap/result.json').read_text());binaries=json.loads((args.build/'binary-sha256.json').read_text())
    if any(published[k]!=bootstrap[k] for k in ['runId','source','bytes','sha256']) or published['image']!=REPO+'@sha256:'+published['manifestSHA256']:raise ValueError('bootstrap publication mismatch')
    name='story113-os-compose-'+bootstrap['runId'][:8]
    cfg=dict(diskImage=published['image'],diskBytes=bootstrap['bytes'],diskSHA256=bootstrap['sha256'],launcherSHA256=binaries['appliance-launcher'],destination=REPO+':story113-'+bootstrap['runId'][:8]+'-cluster-outer',runId=bootstrap['runId'])
    base=['kubectl','--context','etl7','--request-timeout=20s','-n',NS];journal=[]
    def save(name,value):(evidence/name).write_text(json.dumps(value,indent=2)+'\n')
    def command(argv,data=None,timeout=30):
        result=subprocess.run(argv,input=data,capture_output=True,timeout=timeout);journal.append(dict(command=argv,exit=result.returncode));save('commands.json',journal)
        if result.returncode:raise RuntimeError('bounded composition API command failed')
        return result.stdout
    def get(kind):return json.loads(command(base+['get',kind,name,'-o','json']))
    def create(obj):
        actual=json.loads(command(base+['create','-f','-','-o','json'],json.dumps(obj).encode()))
        save(obj['kind']+'-created.json',actual['metadata'] if obj['kind']=='Secret' else actual)
        return actual
    metadata=dict(name=name,namespace=NS,labels={'bootc-volume-populator.redhat-cop.com/appliance-compose':bootstrap['runId']})
    create(dict(apiVersion='v1',kind='ServiceAccount',metadata=metadata,automountServiceAccountToken=False))
    config=create(dict(apiVersion='v1',kind='ConfigMap',metadata=metadata,immutable=True,data={'request.json':json.dumps(cfg)}))
    selected=json.loads(args.authfile.read_text())['auths']['quay.io']
    auth=create(dict(apiVersion='v1',kind='Secret',metadata=metadata,immutable=True,type='Opaque',data={'auth.json':base64.b64encode(json.dumps({'auths':{'quay.io':selected}}).encode()).decode()}))
    desired=dict(apiVersion='v1',kind='Pod',metadata={**metadata,'annotations':{'openshift.io/required-scc':'restricted-v2'}},spec=dict(serviceAccountName=name,automountServiceAccountToken=False,restartPolicy='Never',activeDeadlineSeconds=3600,terminationGracePeriodSeconds=30,securityContext=dict(runAsNonRoot=True,seccompProfile=dict(type='RuntimeDefault')),volumes=[dict(name='work',emptyDir=dict(sizeLimit='24Gi')),dict(name='config',configMap=dict(name=name,defaultMode=0o444)),dict(name='auth',secret=dict(secretName=name,defaultMode=0o440,items=[dict(key='auth.json',path='auth.json')]))],containers=[dict(name='composer',image=args.tool_image,imagePullPolicy='IfNotPresent',securityContext=dict(allowPrivilegeEscalation=False,readOnlyRootFilesystem=True,capabilities=dict(drop=['ALL'])),volumeMounts=[dict(name='work',mountPath='/work'),dict(name='config',mountPath='/config',readOnly=True),dict(name='auth',mountPath='/credentials',readOnly=True)],resources=dict(requests={'cpu':'1','memory':'256Mi','ephemeral-storage':'20Gi'},limits={'cpu':'2','memory':'512Mi','ephemeral-storage':'24Gi'}),terminationMessagePolicy='File')]))
    created=create(desired);deadline=time.monotonic()+3750
    while time.monotonic()<deadline:
        observed=get('pod')
        if observed['metadata']['uid']!=created['metadata']['uid'] or get('configmap')['metadata']['uid']!=config['metadata']['uid']:raise ValueError('composition identity replaced')
        save('Pod-observed.json',observed)
        if observed['status'].get('phase') in ['Succeeded','Failed']:break
        time.sleep(5)
    else:raise TimeoutError('composition deadline; retain identities')
    # The composer logs only fixed stages and exception class names, never
    # registry command output or credentials. Retain diagnostics before deletion.
    log_command=base+['logs',name,'--limit-bytes=8192']
    try:
        log=subprocess.run(log_command,capture_output=True,timeout=30)
        log_output,log_exit=log.stdout,log.returncode
    except subprocess.TimeoutExpired:
        log_output,log_exit=b'',124
    journal.append(dict(command=log_command,exit=log_exit));save('commands.json',journal)
    allowed=re.compile(rb'appliance-compose (?:stage=[a-z-]+|failed(?: class=[A-Za-z]+)?)')
    (evidence/'stages.log').write_bytes(b'\n'.join(line for line in log_output.splitlines() if allowed.fullmatch(line))+b'\n')
    for kind,obj in [('pods',observed),('secrets',auth)]:
        current=get(kind)
        if current['metadata']['uid']!=obj['metadata']['uid']:raise ValueError('cleanup identity mismatch')
        options=dict(apiVersion='v1',kind='DeleteOptions',preconditions=dict(uid=current['metadata']['uid'],resourceVersion=current['metadata']['resourceVersion']))
        command(base+['delete','--raw','/api/v1/namespaces/'+NS+'/'+kind+'/'+name,'-f','-'],json.dumps(options).encode())
        command(base+['wait','--for=delete',kind+'/'+name,'--timeout=60s'],timeout=70)
    save('auth-cleanup.json',dict(podUID=observed['metadata']['uid'],secretUID=auth['metadata']['uid'],removed=True))
    if observed['metadata']['annotations'].get('openshift.io/scc')!='restricted-v2' or observed['status']['phase']!='Succeeded' or len(observed['status'].get('containerStatuses',[]))!=1:raise ValueError('composition did not succeed under required SCC')
    terminal=observed['status']['containerStatuses'][0]['state']['terminated']
    if terminal['exitCode']!=0 or len(terminal.get('message','').encode())>2048:raise ValueError('invalid composition termination')
    result=json.loads(terminal['message'])
    if any(result[k]!=cfg[k] for k in ['runId','diskBytes','diskSHA256','launcherSHA256']) or result['containerDisk']!=cfg['diskImage'] or not all(result[k] is True for k in ['anonymousInputVerified','anonymousOuterPull','anonymousRawHashVerified']) or not re.fullmatch(re.escape(REPO)+r'@sha256:[a-f0-9]{64}',result['applianceImage']):raise ValueError('composition lineage mismatch')
    inspected=command(['skopeo','inspect','--no-creds','--format','{{.Digest}}','docker://'+result['applianceImage']],timeout=60).decode().strip()
    if inspected!=result['applianceImage'].split('@')[1]:raise ValueError('host anonymous inspection mismatch')
    result.update(toolImage=args.tool_image,podUID=observed['metadata']['uid'],credentialRemoved=True)
    save('lineage.json',result);print('Verified reusable outer composition',result['applianceImage'])


if __name__=='__main__':main()
