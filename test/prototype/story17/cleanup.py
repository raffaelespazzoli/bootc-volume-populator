#!/usr/bin/env python3
"""Sequential live etl7 appliance, VM and reset abandonment plus output preservation.

Uses fresh requests in the existing prototype installation. Restores Helm values
and retains failed storage/evidence. Only the test's exact original/source and
provider test-hold finalizer are changed; no library finalizers are removed here.
"""
import argparse
import copy
import importlib.util
import json
from pathlib import Path
import re
import subprocess
import sys
import time

ROOT = Path(__file__).resolve().parents[3]
sys.path.insert(0,str(ROOT/"test"))
from cleanup_helpers import delete_path, protected_secrets, assert_secrets_unchanged, deployed_helm_revision, restore_helm_revision, rotating_pull_secret_identities, secret_inventory, selected_credential_names
spec = importlib.util.spec_from_file_location('story16_retry', ROOT/'test/prototype/story16/retries.py')
s16 = importlib.util.module_from_spec(spec)
spec.loader.exec_module(s16)
m = s16.m


def clean(r):
    return all(r['cleanup'][k] in ('complete','not-created') for k in ('worker','scratch','credentials'))


def main():
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--values',required=True,type=Path)
    parser.add_argument('--vm-values',required=True,type=Path)
    parser.add_argument('--prefix',required=True)
    parser.add_argument('--evidence',required=True,type=Path)
    args=parser.parse_args()
    if not re.fullmatch(r'story17-[a-z0-9-]{1,20}',args.prefix):
        raise ValueError('fresh story17 prefix required')
    values=json.loads(args.values.read_text())
    vm_values=json.loads(args.vm_values.read_text())
    if vm_values['worker']['mode']!='vm' or vm_values['controller']['image']!=values['controller']['image'] or vm_values['installationId']!=values['installationId']:
        raise ValueError('separate pinned VM values must share candidate controller and installation')
    if not re.fullmatch(r'quay.io/[^\s@]+@sha256:[a-f0-9]{64}',values['controller']['image']):
        raise ValueError('published candidate controller digest required')
    args.evidence.mkdir(parents=True,exist_ok=False)
    helm=['helm','--kube-context','etl7']
    snapshot=deployed_helm_revision(json.loads(subprocess.check_output(helm+['history','story14','-n',m.SYSTEM,'-o','json'],timeout=30)))
    m.save(args.evidence/'original-release.json',snapshot)
    original=json.loads(subprocess.check_output(helm+['get','values','story14','-n',m.SYSTEM,'--revision',str(snapshot['revision']),'-o','json'],timeout=30))
    if values['installationId']!=original['installationId']:
        raise ValueError('installation identity must be preserved')
    m.save(args.evidence/'original-values.json',original)
    journal=[]
    def command(cmd,timeout=210,obj=None):
        r=subprocess.run(cmd,input=None if obj is None else json.dumps(obj).encode(),capture_output=True,timeout=timeout)
        journal.append(dict(command=cmd,exit_code=r.returncode));m.save(args.evidence/'commands.json',journal)
        # Commands never read Secret content; keep diagnostics bounded.
        (args.evidence/('command-'+str(len(journal))+'.log')).write_bytes((r.stdout+r.stderr)[-32768:])
        r.check_returncode()
        return r
    def deploy(v,label):
        path=args.evidence/(label+'-values.json');m.save(path,v)
        command(['helm','--kube-context','etl7','upgrade','--install','story14',str(ROOT/'charts/bootc-volume-populator'),'-n',m.SYSTEM,'-f',str(path),'--wait','--timeout','180s'])
    def restart():
        command(m.BASE+['-n',m.SYSTEM,'rollout','restart','deployment/story14-bootc'])
        command(m.BASE+['-n',m.SYSTEM,'rollout','status','deployment/story14-bootc','--timeout=180s'])
    def delete(kind,obj,group=''):
        meta=obj['metadata']
        path=delete_path(kind,obj)
        command(m.BASE+['delete','--raw',path,'-f','-'],obj=dict(apiVersion='v1',kind='DeleteOptions',preconditions=dict(uid=meta['uid'],resourceVersion=meta['resourceVersion'])))
    def abandon(name):
        # Source loss stops library callbacks but must not cancel frozen work by itself.
        delete('bootcimages',m.get('bootcimage',name,m.USER),m.PREFIX[:-1])
        delete('persistentvolumeclaims',m.get('pvc',name,m.USER))
    def running(uid,runtime,directory):
        until=time.monotonic()+900
        while time.monotonic()<until:
            r=s16.record(uid)
            if r:
                m.save(directory/'before-abandonment.json',r)
                if r.get('result') or r['phase']=='failed':
                    raise ValueError('missed live-writer abandonment window')
                a=r.get('attempt',{})
                if runtime=='vm':
                    vm=a.get('vm',{})
                    if vm.get('vmi') and vm.get('launchers'):
                        vmi=m.get('vmi',vm['vmi']['name'])
                        if vmi['metadata']['uid']==vm['vmi']['uid'] and vmi.get('status',{}).get('phase')=='Running':
                            return r
                elif a.get('worker'):
                    pod=m.get('pod',a['worker']['name'])
                    if pod['metadata']['uid']==a['worker']['uid'] and pod.get('status',{}).get('phase')=='Running':
                        return r
            time.sleep(2)
        raise TimeoutError('live writer did not start')
    def await_cleanup(uid,before,runtime,directory):
        until=time.monotonic()+1200
        while time.monotonic()<until:
            r=s16.record(uid)
            if r is None:
                raise ValueError('trusted record retired before retained library storage resolved')
            m.save(directory/'cleanup-latest.json',r)
            if r['attempt']['sequence']!=before['attempt']['sequence'] or r.get('result')!=before.get('result'):
                raise ValueError('abandonment changed attempt/result')
            if clean(r):
                if not r['attempt'][runtime].get('writersStoppedAt'):
                    raise ValueError('cleanup lacks durable writer cessation')
                if not r.get('cleanupDiagnostic'):
                    raise ValueError('retained library obligation lacks diagnostic')
                return r
            # Every disappearing dependency must be preceded by persisted cessation.
            for key,kind in [('scratch','pvc'),('credentialCopy','secret')]:
                identity=before['attempt'].get(key)
                if identity and not any(o['metadata']['uid']==identity['uid'] for o in m.get(kind)['items']):
                    if not r['attempt'][runtime].get('writersStoppedAt'):
                        raise ValueError('dependency disappeared before cessation')
            time.sleep(2)
        raise TimeoutError('runtime cleanup deadline')
    def readback(name,r,directory,label):
        evidence=r['result']['appliance'];reader=name+'-'+label
        module=(ROOT/'internal/worker/payload/verify_disk.py').read_text()
        program="module={'__name__':'cleanup_readback'}\nexec("+repr(module)+",module)\nexpected="+repr(dict(bytes=evidence['bytes'],sha256=evidence['sha256']))+"\nwith open('/dev/bootc-output','rb',buffering=0) as f: print(module['verify_stream'](f,expected))\n"
        obj=dict(apiVersion='v1',kind='Pod',metadata=dict(name=reader,namespace=m.USER,annotations={'openshift.io/required-scc':'restricted-v2'}),spec=dict(restartPolicy='Never',automountServiceAccountToken=False,activeDeadlineSeconds=900,securityContext=dict(runAsNonRoot=True,seccompProfile=dict(type='RuntimeDefault')),containers=[dict(name='reader',image=values['worker']['builderImage'],command=['python3','-c',program],securityContext=dict(allowPrivilegeEscalation=False,capabilities=dict(drop=['ALL'])),volumeDevices=[dict(name='output',devicePath='/dev/bootc-output')])],volumes=[dict(name='output',persistentVolumeClaim=dict(claimName=name,readOnly=True))]))
        created=m.create(obj,directory);until=time.monotonic()+960
        while time.monotonic()<until:
            pod=m.get('pod',reader,m.USER)
            if pod['metadata']['uid']!=created['metadata']['uid']:raise ValueError('reader replaced')
            if pod.get('status',{}).get('phase') in ('Succeeded','Failed'):
                m.save(directory/(label+'-reader.json'),pod)
                if pod['status']['phase']!='Succeeded':raise ValueError('independent disk readback failed')
                delete('pods',pod);return
            time.sleep(3)
        raise TimeoutError('readback deadline')
    records=[json.loads(cm['data']['request.json']) for cm in m.get('configmaps')['items']
             if cm['metadata'].get('labels',{}).get(m.PREFIX+'component')=='request-state'
             and cm['metadata'].get('labels',{}).get(m.PREFIX+'installation-id')==original['installationId']]
    protected_names={(m.SYSTEM,v[key]) for v in (original,values,vm_values)
                     for key in ('sourcePullSecretName','credentialRevisionKeySecretName') if v.get(key)}
    protected_names.update(selected_credential_names(records))
    for ns in (m.SYSTEM,m.USER):
        for source in m.get('bootcimages',namespace=ns)['items']:
            ref=source.get('spec',{}).get('pullSecretRef') or {}
            if ref.get('name'):protected_names.add((ns,ref['name']))
    def secret_snapshot():
        # Do not use command(): its output journal must never receive payloads.
        secrets=[secret for ns in (m.SYSTEM,m.USER) for secret in json.loads(subprocess.check_output(
            m.BASE+['-n',ns,'get','secrets','--show-managed-fields=true','-o','json'],timeout=30))['items']]
        accounts=[account for ns in (m.SYSTEM,m.USER) for account in m.get('serviceaccounts',namespace=ns)['items']]
        return secrets,rotating_pull_secret_identities(secrets,accounts,protected_names)
    initial_secrets,rotating=secret_snapshot()
    protected=protected_secrets(initial_secrets,records,helm_release=(m.SYSTEM,'story14'),rotating=rotating)
    m.save(args.evidence/'protected-secret-inventory.json',secret_inventory(protected))
    values['worker']['candidate']['enabled']=True
    try:
        for runtime in ('appliance','vm'):
            v=copy.deepcopy(vm_values if runtime=='vm' else values);v['worker']['mode']=runtime;v['retryLimit']=0
            deploy(v,runtime)
            directory=args.evidence/runtime;directory.mkdir();name=args.prefix+'-'+runtime
            pvc=m.request(name,'Block','ontap-san','20Gi',directory,m.SIZING_SOURCE);uid=pvc['metadata']['uid']
            before=running(uid,runtime,directory)
            abandon(name);restart()
            cleaned=await_cleanup(uid,before,runtime,directory)
            m.save(directory/'result.json',dict(passed=True,record=cleaned))
            print('Passed live abandonment:',runtime,flush=True)
        v=copy.deepcopy(values);v['worker']['mode']='appliance';v['retryLimit']=3;deploy(v,'reset')
        directory=args.evidence/'reset';directory.mkdir();name=args.prefix+'-reset'
        pvc=m.request(name,'Block','ontap-san','20Gi',directory,m.SIZING_SOURCE);uid=pvc['metadata']['uid']
        before=running(uid,'appliance',directory)
        delete('pods',m.get('pod',before['attempt']['worker']['name']))
        failed=s16.wait_record(uid,lambda r:r['phase']=='failed' and clean(r),directory,1200)
        command(m.BASE+['-n',m.USER,'patch','bootcimage',name,'--type=merge','-p',json.dumps(dict(spec=dict(image=m.SOURCE)))])
        held=s16.hold_reset(uid,directory)
        abandon(name);restart()
        stopped=s16.wait_record(uid,lambda r:bool(r.get('retry',{}).get('reset',{}).get('stoppedAt')),directory,1200)
        if stopped['attempt'].get('worker'):raise ValueError('new writer overlapped abandoned reset')
        pod=m.get('pod',held['name'])
        if pod['metadata']['uid']!=held['uid']:raise ValueError('reset replaced')
        finalizers=[f for f in pod['metadata'].get('finalizers',[]) if f!='test.bootc.example/reset-hold']
        command(m.BASE+['-n',m.SYSTEM,'patch','pod',held['name'],'--type=json','-p',json.dumps([dict(op='test',path='/metadata/resourceVersion',value=pod['metadata']['resourceVersion']),dict(op='replace',path='/metadata/finalizers',value=finalizers)])])
        cleaned=s16.wait_record(uid,lambda r:r['retry']['reset']['removed'] and clean(r),directory,600)
        if cleaned['attempt'].get('worker') or cleaned.get('result'):raise ValueError('abandoned reset launched conversion')
        m.save(directory/'result.json',dict(passed=True,record=cleaned))
        print('Passed live reset abandonment',flush=True)
        directory=args.evidence/'preserved';directory.mkdir();name=args.prefix+'-preserved'
        pvc=m.request(name,'Block','ontap-san','20Gi',directory,m.SOURCE);uid=pvc['metadata']['uid']
        # Removing only the datasource after admission must preserve frozen input.
        admitted=running(uid,'appliance',directory)
        delete('bootcimages',m.get('bootcimage',name,m.USER),m.PREFIX[:-1])
        restart()
        time.sleep(10)
        if any(s['metadata']['name']==name for s in m.get('bootcimages',namespace=m.USER)['items']):
            raise ValueError('source absence was not observed')
        absent=s16.record(uid)
        if absent['input']!=admitted['input'] or absent['attempt']['worker']!=admitted['attempt']['worker'] or absent['attempt']['appliance'].get('stopRequestedAt') or absent['phase']=='failed':
            raise ValueError('source absence cancelled or changed admitted work')
        m.save(directory/'source-absent-after-restart.json',absent)
        # Restore the source with the same name for the unmodified library's
        # handoff prerequisites. The admitted source UID remains frozen.
        source=dict(apiVersion=m.PREFIX[:-1]+'/v1alpha1',kind='BootcImage',metadata=dict(name=name,namespace=m.USER),spec=dict(image=m.SOURCE,pullSecretRef=dict(name='story14-source-auth')))
        m.create(source,directory)
        completed=m.observe(name,uid,'Block','ontap-san',directory)
        s16.wait_record(uid,clean,directory,900)
        readback(name,completed,directory,'before')
        restart()
        current=s16.record(uid)
        if current['result']!=completed['result']:raise ValueError('restart changed accepted result')
        readback(name,current,directory,'after')
        final_secrets,rotating=secret_snapshot()
        assert_secrets_unchanged(protected,final_secrets,rotating=rotating,report=lambda failures:m.save(args.evidence/'protected-secret-mismatches.json',failures))
        m.save(args.evidence/'result.json',dict(passed=True,cases=['appliance-abandonment','vm-abandonment','reset-abandonment','source-deletion-admitted-input','success-restart-readback'],installationId=original['installationId']))
    finally:
        for kind in ('pods','pvc','configmaps'):
            try:m.save(args.evidence/('final-'+kind+'.json'),m.get(kind))
            except Exception:pass
        restore_helm_revision(command,helm,'story14',m.SYSTEM,snapshot,original)
        m.save(args.evidence/'restoration.json',dict(passed=True,sourceRevision=snapshot['revision'],chart=snapshot['chart'],valuesEqual=True))


if __name__=='__main__':main()
