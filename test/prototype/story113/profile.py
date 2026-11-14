#!/usr/bin/env python3
"""Measure narrower KVM/helper profiles without PVCs, credentials or API tokens."""
import argparse,json,re,subprocess,time,uuid
from pathlib import Path
parser=argparse.ArgumentParser(description=__doc__)
parser.add_argument('--evidence',type=Path,required=True)
parser.add_argument('--image',required=True)
parser.add_argument('--node',required=True)
args=parser.parse_args()
if not re.fullmatch(r'quay.io/[^\s@]+@sha256:[a-f0-9]{64}',args.image):raise ValueError('pinned Quay image required')
p=args.evidence;p.mkdir(parents=True,exist_ok=False);name='story113-narrow-'+uuid.uuid4().hex[:8]
code='''import json,subprocess,os
from pathlib import Path
Path('/work/share').mkdir()
commands=[['/usr/libexec/qemu-kvm','-machine','q35,accel=kvm','-display','none','-nodefaults','-S'],['/usr/libexec/virtiofsd','--shared-dir','/work/share','--socket-path','/work/helper.sock','--sandbox','namespace','--readonly','--cache','never','--inode-file-handles=never']]
results=[]
for command in commands:
 try:
  r=subprocess.run(command,capture_output=True,timeout=10);results.append(dict(command=command,exit=r.returncode,diagnostic=(r.stdout+r.stderr).decode(errors='replace')[:1000]))
 except subprocess.TimeoutExpired:results.append(dict(command=command,exit=124,diagnostic='bounded startup timeout'))
Path('/dev/termination-log').write_text(json.dumps(dict(uid=os.getuid(),kvmPresent=Path('/dev/kvm').exists(),results=results)))
'''
obj=dict(apiVersion='v1',kind='Pod',metadata=dict(name=name,namespace='bootc-volume-upload',annotations={'openshift.io/required-scc':'restricted-v2'}),spec=dict(automountServiceAccountToken=False,restartPolicy='Never',activeDeadlineSeconds=600,nodeSelector={'kubernetes.io/hostname':args.node},securityContext=dict(runAsNonRoot=True,seccompProfile=dict(type='RuntimeDefault')),volumes=[dict(name='work',emptyDir={})],containers=[dict(name='probe',image=args.image,command=['/usr/bin/python3','-c',code],securityContext=dict(allowPrivilegeEscalation=False,readOnlyRootFilesystem=True,capabilities=dict(drop=['ALL'])),volumeMounts=[dict(name='work',mountPath='/work')],resources=dict(requests=dict(cpu='100m',memory='128Mi'),limits=dict(cpu='1',memory='256Mi')),terminationMessagePolicy='File')]))
base=['kubectl','--context','etl7','--request-timeout=20s','-n','bootc-volume-upload'];created=json.loads(subprocess.check_output(base+['create','-f','-','-o','json'],input=json.dumps(obj).encode(),timeout=30));(p/'created.json').write_text(json.dumps(created,indent=2))
for _ in range(120):
 observed=json.loads(subprocess.check_output(base+['get','pod',name,'-o','json'],timeout=30));assert observed['metadata']['uid']==created['metadata']['uid']
 if observed['status']['phase'] in ['Succeeded','Failed']:
  (p/'observed.json').write_text(json.dumps(observed,indent=2));assert observed['status']['phase']=='Succeeded'
  result=json.loads(observed['status']['containerStatuses'][0]['state']['terminated']['message']);(p/'result.json').write_text(json.dumps(result,indent=2));assert observed['metadata']['annotations']['openshift.io/scc']=='restricted-v2'
  assert result['uid']>0 and result['kvmPresent'] is False
  assert result['results'][0]['exit']==1 and 'failed to initialize kvm' in result['results'][0]['diagnostic']
  assert result['results'][1]['exit']==1 and 'Error entering sandbox' in result['results'][1]['diagnostic']
  print('Measured KVM requirement and helper namespace-sandbox rejection');break
 time.sleep(5)
else:raise TimeoutError('narrow-profile observation deadline')
