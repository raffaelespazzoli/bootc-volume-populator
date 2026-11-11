#!/usr/bin/env python3
"""Read an exact stopped mapping probe's disk.img with the restricted policy."""
import argparse
import json
import subprocess
from pathlib import Path

BASE = ['oc', '--context', 'etl7', '--request-timeout=30s', '-n', 'bootc-volume-upload']


def get(kind, name):
    return json.loads(subprocess.check_output(BASE + ['get', kind, name, '-o', 'json'], timeout=40))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--evidence', required=True, type=Path)
    parser.add_argument('--full', action='store_true')
    args = parser.parse_args()
    vm = json.loads((args.evidence/'VirtualMachine.json').read_text())
    claim = json.loads((args.evidence/'PersistentVolumeClaim.json').read_text())
    current = get('vm', vm['metadata']['name'])
    if current['metadata']['uid'] != vm['metadata']['uid'] or current['status'].get('printableStatus') != 'Stopped':
        raise ValueError('exact stopped probe VM required')
    vmi = get('vmi', vm['metadata']['name'])
    if not any(o['uid'] == vm['metadata']['uid'] for o in vmi['metadata'].get('ownerReferences', [])) or vmi['status']['phase'] not in ('Succeeded', 'Failed'):
        raise ValueError('terminal owned VMI required')
    pods = json.loads(subprocess.check_output(BASE + ['get','pods','-o','json'],timeout=40))['items']
    readers = []
    for pod in pods:
        if any(v.get('persistentVolumeClaim', {}).get('claimName') == claim['metadata']['name'] for v in pod['spec'].get('volumes', [])):
            if pod['status']['phase'] not in ('Succeeded', 'Failed'):
                raise ValueError('active volume consumer')
            readers.append(pod)
    if not readers or get('pvc', claim['metadata']['name'])['metadata']['uid'] != claim['metadata']['uid']:
        raise ValueError('missing terminal writer or replaced claim')
    (args.evidence/'reader-cessation.json').write_text(json.dumps(dict(vm=current,vmi=vmi,pods=readers),indent=2))
    pod = json.loads((Path(__file__).parents[1]/'story14/block-read-probe.json').read_text())
    pod['metadata'].update(name=vm['metadata']['name']+'-read', labels=vm['metadata']['labels'])
    pod['spec']['securityContext'] = dict(runAsNonRoot=True, seccompProfile=dict(type='RuntimeDefault'))
    container = pod['spec']['containers'][0]
    del container['volumeDevices']
    container['volumeMounts'] = [dict(name='output',mountPath='/output',readOnly=True)]
    container['command'] = ['python3','-c', '''import os,stat,json
r={"uid":os.getuid(),"gid":os.getgid(),"groups":os.getgroups()}
try:
 fd=os.open('/output/disk.img',os.O_RDONLY|os.O_NOFOLLOW)
 with os.fdopen(fd,'rb',buffering=0) as f:
  st=os.fstat(f.fileno());r.update(regular=stat.S_ISREG(st.st_mode),bytes=st.st_size,mode=oct(st.st_mode&0o777),fileUid=st.st_uid,fileGid=st.st_gid,bytesRead=len(f.read(4096)))
 r['exit']=0 if r['regular'] and r['bytesRead']==4096 else 1
except OSError as e:r.update(exit=1,errno=e.errno)
print(json.dumps(r),flush=True)
raise SystemExit(r['exit'])''']
    if args.full:
        result = json.loads((args.evidence/'result.json').read_text())
        if result.get('exit') != 0 or result.get('plannedBytes') != 10737418240 or result.get('bytes') != 10737418240:
            raise ValueError('successful sized conversion required')
        expected = dict(bytes=result['bytes'],sha256=result['sha256'])
        module_source = (Path(__file__).resolve().parents[3]/'internal/worker/payload/verify_disk.py').read_text()
        program = "module={'__name__':'probe_verify'}\nexec("+repr(module_source)+",module)\nexpected="+repr(expected)+"\n"
        program += """import os,stat,json,time
started=time.monotonic();r={'exit':1}
try:
 fd=os.open('/output/disk.img',os.O_RDONLY|os.O_NOFOLLOW)
 with os.fdopen(fd,'rb',buffering=0) as f:
  st=os.fstat(f.fileno())
  if not stat.S_ISREG(st.st_mode) or st.st_size!=21474443264:raise ValueError('file shape')
  r.update(module['verify_stream'](f,expected))
 r['exit']=0
except Exception:pass
r['elapsedSeconds']=round(time.monotonic()-started,3)
print(json.dumps(r),flush=True)
raise SystemExit(r['exit'])"""
        container['command']=['python3','-c',program]
        container['resources']=dict(requests=dict(cpu='100m',memory='64Mi'),limits=dict(cpu='1',memory='128Mi'))
        pod['spec']['activeDeadlineSeconds']=900
    pod['spec']['volumes'][0]['persistentVolumeClaim']['claimName'] = claim['metadata']['name']
    (args.evidence/'read-submitted.json').write_text(json.dumps(pod,indent=2))
    result = subprocess.run(BASE+['create','-f','-','-o','json'],input=json.dumps(pod).encode(),capture_output=True,timeout=40)
    (args.evidence/'read-create-exit.txt').write_text(str(result.returncode)+'\n')
    if result.returncode:
        raise RuntimeError('restricted reader creation failed; inspect retained named resources')
    (args.evidence/'read-created.json').write_bytes(result.stdout)
    print('Pod/'+pod['metadata']['name'])


if __name__ == '__main__':
    main()
