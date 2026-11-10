#!/usr/bin/env python3
"""Read a stopped bootstrap appliance output into a sparse local raw file.

This exports only the reusable public worker OS, never a user's output disk.
"""
import argparse
import hashlib
import gzip
import uuid
import json
from pathlib import Path
import subprocess
import sys
import time
import os
import signal
import threading

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / 'prototype' / 'vm'))
import importlib.util
spec = importlib.util.spec_from_file_location('guest_verify', Path(__file__).resolve().parents[1]/'prototype/vm/guest-verify.py')
verify = importlib.util.module_from_spec(spec)
spec.loader.exec_module(verify)


def export_stream(command, output, result, timeout_seconds=1500):
    """Bound the entire stream, including blocking gzip reads, by wall time."""
    child = subprocess.Popen(command, stdout=subprocess.PIPE, start_new_session=True)
    expired = threading.Event()
    def kill():
        try:
            os.killpg(child.pid, signal.SIGKILL)
        except ProcessLookupError:
            pass
    def watchdog():
        expired.set()
        kill()
    timer = threading.Timer(timeout_seconds, watchdog)
    timer.daemon = True
    timer.start()
    digest = hashlib.sha256()
    count = 0
    try:
        with gzip.GzipFile(fileobj=child.stdout, mode='rb') as compressed, output.open('xb') as out:
            while True:
                chunk = compressed.read(4194304)
                if not chunk:
                    break
                count += len(chunk)
                if count > result['bytes']:
                    raise ValueError('export length exceeds accepted artifact')
                digest.update(chunk)
                if chunk.count(0) == len(chunk):
                    out.seek(len(chunk), 1)
                else:
                    out.write(chunk)
            out.truncate(count)
        code = child.wait(timeout=max(1, timeout_seconds))
        if expired.is_set():
            raise TimeoutError('export stream deadline')
        if code != 0 or count != result['bytes'] or digest.hexdigest() != result['sha256']:
            raise ValueError('export length/hash mismatch')
        return count, digest.hexdigest()
    except Exception as error:
        if expired.is_set():
            raise TimeoutError('export stream deadline') from error
        raise
    finally:
        timer.cancel()
        timer.join()
        if child.poll() is None:
            kill()
        child.wait(timeout=10)
        child.stdout.close()


def main():
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--evidence-dir', type=Path, required=True)
    parser.add_argument('--output', type=Path, required=True)
    args=parser.parse_args()
    result=json.loads((args.evidence_dir/'result.json').read_text())
    if not result['source'].startswith('quay.io/raffaelespazzoli/bootc-volume-upload-worker@sha256:') or result['exitCode'] != 0:
        raise ValueError('only successful reusable worker OS export is allowed')
    inventory=json.loads((args.evidence_dir/'inventory.json').read_text())
    vm_id=next(x for x in inventory if x['kind']=='VirtualMachine')
    claim_id=next(x for x in inventory if x['kind']=='PersistentVolumeClaim' and x['name'].endswith('-output'))
    base=['oc','--context','etl7','--request-timeout=30s','-n','bootc-volume-upload']
    def get(kind,name=None):
        return json.loads(subprocess.check_output(base+['get',kind]+([name] if name else [])+['-o','json'],timeout=40))
    vm=get('vm',vm_id['name'])
    claim=get('pvc',claim_id['name'])
    if vm['metadata']['uid']!=vm_id['uid'] or claim['metadata']['uid']!=claim_id['uid']:
        raise ValueError('bootstrap identity changed')
    vmis=get('vmi')['items'];pods=get('pods')['items']
    owned=[v for v in vmis if any(o['uid']==vm_id['uid'] for o in v['metadata'].get('ownerReferences',[]))]
    if len(owned)!=1 or owned[0]['status']['phase']!='Succeeded':raise ValueError('VMI not terminal')
    launchers=[p for p in pods if p['metadata'].get('labels',{}).get('kubevirt.io/created-by')==owned[0]['metadata']['uid']]
    if len(launchers)!=1 or launchers[0]['status']['phase']!='Succeeded':raise ValueError('launcher not terminal')
    for obj in pods+vmis:
        if obj['status']['phase'] in ('Succeeded','Failed'):continue
        if any(v.get('persistentVolumeClaim',{}).get('claimName')==claim_id['name'] for v in obj['spec'].get('volumes',[])):raise ValueError('output has active user')
    name='appliance-export-'+str(uuid.uuid4())[:8]
    manifest=json.loads((Path(__file__).resolve().parents[2]/'test/prototype/story14/block-read-probe.json').read_text())
    manifest['metadata']['name']=name
    manifest['spec']['activeDeadlineSeconds']=1800
    manifest['spec']['volumes'][0]['persistentVolumeClaim']['claimName']=claim_id['name']
    manifest['spec']['containers'][0]['command']=['sleep','1700']
    manifest['spec']['containers'][0]['resources']['limits']['cpu']='1'
    subprocess.run(base+['create','-f','-'],input=json.dumps(manifest).encode(),check=True,timeout=40,stdout=subprocess.DEVNULL)
    deadline=time.monotonic()+180
    pod=None
    while time.monotonic()<deadline:
        pod=get('pod',name)
        if pod['status']['phase']=='Running':break
        if pod['status']['phase']=='Failed':raise ValueError('export pod failed')
        time.sleep(3)
    if pod['status']['phase']!='Running' or pod['metadata']['annotations'].get('openshift.io/scc')!='restricted-v2':raise ValueError('export admission/runtime failed')
    (args.evidence_dir/'export-pod.json').write_text(json.dumps(pod,indent=2)+'\n')
    args.output.parent.mkdir(parents=True,exist_ok=True)
    # Open exclusively; an interrupted export is never silently overwritten.
    script='import sys,gzip; z=gzip.GzipFile(fileobj=sys.stdout.buffer,mode="wb",compresslevel=1); f=open("/dev/output","rb",buffering=0); remaining='+str(result['bytes'])+';\nwhile remaining:\n b=f.read(min(4194304,remaining))\n if not b: raise SystemExit(1)\n z.write(b); remaining-=len(b)\nz.close()'
    count, checksum = export_stream(base+['exec',name,'--','python3','-c',script], args.output, result)
    with args.output.open('rb') as stream:verify.verify_stream(stream,result)
    (args.evidence_dir/'export-result.json').write_text(json.dumps(dict(bytes=count,sha256=checksum,path=str(args.output.resolve()),podUid=pod['metadata']['uid']),indent=2)+'\n')
    print('Verified reusable appliance export:',args.output)


if __name__=='__main__':main()
