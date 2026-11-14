#!/usr/bin/env python3
"""Audit a running appliance and exercise scoped API denials without Secret data."""
import argparse
import json
from pathlib import Path
import subprocess
import matrix


def main():
    p=argparse.ArgumentParser(description=__doc__)
    p.add_argument('--claim',required=True)
    p.add_argument('--tenant-service-account',required=True)
    p.add_argument('--evidence',type=Path,required=True)
    args=p.parse_args();args.evidence.mkdir(parents=True,exist_ok=False)
    claim=matrix.get('pvc',args.claim,matrix.USER)
    uid=claim['metadata']['uid']
    records=[cm for cm in matrix.get('configmaps')['items'] if cm['metadata'].get('labels',{}).get(matrix.PREFIX+'request-uid')==uid and cm['metadata'].get('labels',{}).get(matrix.PREFIX+'component')=='request-state']
    if len(records)!=1:raise ValueError('exact record required')
    r=json.loads(records[0]['data']['request.json']);a=r['attempt']
    if r['schemaVersion']!=3 or not a.get('worker'):raise ValueError('admitted appliance required')
    pod=matrix.get('pod',a['worker']['name'])
    if pod['metadata']['uid']!=a['worker']['uid'] or pod['status']['phase']!='Running':raise ValueError('exact running writer required')
    spec=pod['spec'];container=spec['containers'][0]
    if len(spec['containers'])!=1 or spec.get('initContainers') or spec.get('ephemeralContainers') or spec.get('automountServiceAccountToken') is not False or any(spec.get(k) for k in ('hostNetwork','hostPID','hostIPC','shareProcessNamespace')) or pod['metadata']['annotations'].get('openshift.io/scc')!='restricted-v2' or any('hostPath' in v for v in spec['volumes']):
        raise ValueError('outer isolation mismatch')
    security=container['securityContext']
    if security.get('runAsUser',0)<=0 or security.get('allowPrivilegeEscalation') is not False or security.get('readOnlyRootFilesystem') is not True or security.get('capabilities')!={'drop':['ALL']}:
        raise ValueError('outer privileges differ')
    claims={v['persistentVolumeClaim']['claimName'] for v in spec['volumes'] if 'persistentVolumeClaim' in v}
    if claims!={a['scratch']['name'],r['prime']['name']}:raise ValueError('unrelated disk mount')
    secret_volumes=[v['secret'] for v in spec['volumes'] if 'secret' in v]
    credential=r['input']['credential']
    if credential['mode']=='anonymous':
        if secret_volumes:raise ValueError('anonymous worker mounted a Secret')
    else:
        selected=a['credentialCopy']['name'] if credential['mode']=='explicit' else credential['name']
        key='.dockercfg' if credential['type']=='kubernetes.io/dockercfg' else '.dockerconfigjson'
        if len(secret_volumes)!=1 or secret_volumes[0]['secretName']!=selected or secret_volumes[0].get('items')!=[dict(key=key,path=key)]:raise ValueError('unselected credential keys mounted')
    matrix.save(args.evidence/'writer.json',pod)
    journal=[]
    def denied(command,label):
        result=subprocess.run(command,capture_output=True,timeout=30)
        # Commands request metadata only; even an authorization regression cannot
        # write registry credentials into diagnostics.
        (args.evidence/(label+'.txt')).write_bytes(result.stdout+result.stderr)
        journal.append(dict(command=command,exit=result.returncode,expected='Forbidden'))
        matrix.save(args.evidence/'commands.json',journal)
        if result.returncode==0 or b'Forbidden' not in result.stderr:
            raise ValueError(label+' did not fail with API Forbidden')
    worker='system:serviceaccount:'+matrix.SYSTEM+':'+spec['serviceAccountName']
    tenant='system:serviceaccount:'+matrix.USER+':'+args.tenant_service_account
    for actor,label in ((worker,'worker'),(tenant,'tenant')):
        denied(matrix.BASE+['--as='+actor,'-n',matrix.SYSTEM,'get','secret','story14-default-legacy-auth','-o','jsonpath={.metadata.uid}'],label+'-secret-read')
        denied(matrix.BASE+['--as='+actor,'-n',matrix.SYSTEM,'patch','configmap',records[0]['metadata']['name'],'--type=json','-p','[{"op":"test","path":"/metadata/uid","value":"denial-sentinel"}]'],label+'-state-mutation')
    result=subprocess.run(matrix.BASE+['--as='+tenant,'auth','can-i','create','pods','-n',matrix.SYSTEM],capture_output=True,timeout=30)
    matrix.save(args.evidence/'tenant-pod-authorization.json',dict(exit=result.returncode,answer=result.stdout.decode().strip()))
    if result.returncode!=1 or result.stdout.strip()!=b'no':raise ValueError('tenant Pod authorization is not denied')
    probe=dict(apiVersion='v1',kind='Pod',metadata=dict(name=args.claim+'-denied',namespace=matrix.SYSTEM),spec=dict(automountServiceAccountToken=False,restartPolicy='Never',containers=[dict(name='denied',image=container['image'])]))
    path=args.evidence/'denied-pod.json';matrix.save(path,probe)
    denied(matrix.BASE+['--as='+tenant,'create','-f',str(path),'-o','jsonpath={.metadata.uid}'],'tenant-pod-create')
    shell='test "$(id -u)" -gt 0 && test ! -e /var/run/secrets/kubernetes.io/serviceaccount/token && test ! -w /config/request.json && test ! -w /usr/local/bin/appliance-launcher && test -w /work'
    if r['attempt']['appliance']['invocation']['storage']['profile']['outputMode']=='Filesystem':shell+=' && test "$(stat -c %a /output/disk.img)" = 666'
    if secret_volumes:shell+=' && test ! -w /credentials/'+key
    command=matrix.BASE+['-n',matrix.SYSTEM,'exec',pod['metadata']['name'],'--','/bin/sh','-c',shell]
    result=subprocess.run(command,capture_output=True,timeout=30)
    journal.append(dict(command=command,exit=result.returncode,expected=0))
    (args.evidence/'runtime-check.txt').write_bytes(result.stdout+result.stderr)
    matrix.save(args.evidence/'commands.json',journal)
    result.check_returncode()
    matrix.save(args.evidence/'result.json',dict(passed=True,writerUid=pod['metadata']['uid'],secretValuesRead=False,proof='exact restricted writer mounts, read-only runtime/config/credentials, no API token and actual forbidden API operations'))


if __name__=='__main__':main()
