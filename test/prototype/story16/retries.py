#!/usr/bin/env python3
"""Real same-prime reset/corrected-source acceptance on the measured etl7 profiles.

This deliberately stops a fresh test appliance, waits for durable cessation and
cleanup, seeds recognizable partial prefix/tail bytes on that retained prime,
and corrects its source to the smaller image. No protected record is edited.
The seed is an external test fixture, not claimed as converter-produced bytes.
"""
import argparse
import importlib.util
import json
from pathlib import Path
import re
import subprocess
import time

ROOT = Path(__file__).resolve().parents[3]
spec = importlib.util.spec_from_file_location('story113_matrix', ROOT/'test/prototype/story113/matrix.py')
m = importlib.util.module_from_spec(spec)
spec.loader.exec_module(m)


def record(uid):
    records = [cm for cm in m.get('configmaps')['items'] if cm['metadata'].get('labels', {}).get(m.PREFIX+'request-uid') == uid and cm['metadata'].get('labels', {}).get(m.PREFIX+'component') == 'request-state']
    if len(records) != 1:
        return None
    return json.loads(records[0]['data']['request.json'])


def wait_record(uid, predicate, directory, seconds=600):
    deadline = time.monotonic()+seconds
    while time.monotonic() < deadline:
        r = record(uid)
        if r:
            m.save(directory/'latest-record.json', r)
            active = [p for p in m.get('pods')['items'] if p.get('status', {}).get('phase') not in ('Succeeded', 'Failed') and any(v.get('persistentVolumeClaim', {}).get('claimName')==r['prime']['name'] for v in p['spec'].get('volumes', []))]
            m.save(directory/'active-output-users.json', [dict(name=p['metadata']['name'], uid=p['metadata']['uid']) for p in active])
            if len(active)>1:
                raise ValueError('overlapping active output users')
            if predicate(r):
                return r
        time.sleep(3)
    raise TimeoutError('retry acceptance deadline; resources/evidence retained')


def probe_code(mode, write, expected_bytes=None, output_path='/output', expected_output_bytes=None):
    """Generate the exact external fixture probe executed locally or in its Pod."""
    if mode not in ('Block', 'Filesystem') or not write and (not isinstance(expected_bytes, int) or expected_bytes <= 0):
        raise ValueError('mode and verified artifact length required')
    if not write and mode == 'Filesystem' and (not isinstance(expected_output_bytes, int) or expected_output_bytes < expected_bytes):
        raise ValueError('trusted filesystem output capacity required')
    return f"capacity={expected_output_bytes!r}\nmode={mode!r}\nwrite={write!r}\nexpected={expected_bytes!r}\noutput={output_path!r}\n" + """import os,json,stat
p=output if mode=='Block' else output+'/disk.img'
# No O_CREAT: absent output is a failed fixture precondition, never guessed.
fd=os.open(p,(os.O_RDWR if write else os.O_RDONLY)|os.O_NOFOLLOW)
try:
 s=os.fstat(fd)
 assert stat.S_ISBLK(s.st_mode) if mode=='Block' else stat.S_ISREG(s.st_mode) and s.st_nlink==1
 n=os.lseek(fd,0,os.SEEK_END)
 assert n>0 and n%512==0
 original_bytes=n
 marker=b'STORY16-PARTIAL-TAIL'.ljust(512,b'!')
 if write:
  if mode=='Filesystem':
   assert n<=30*1024**3,'partial file exceeds the test PVC request'
   # Deliberately resize this already-existing, ceased canonical partial file.
   # 18 GiB exceeds the corrected 10 GiB artifact and fits the 30 GiB test PVC.
   n=18*1024**3
   os.ftruncate(fd,n)
  else:
   assert n>16*1024**3
  assert os.pwrite(fd,marker,0)==512
  assert os.pwrite(fd,marker,n-512)==512
  if mode=='Block':
   # Recognizable interior tail markers catch a reset that only clears device ends.
   for offset in (12*1024**3, ((12*1024**3+n)//1024)*512):
    assert offset+512<n
    assert os.pwrite(fd,marker,offset)==512
  os.fsync(fd)
 else:
  if mode=='Block':
   assert n>16*1024**3 and n>expected
  else:
   assert n==capacity,'unexpected filesystem output capacity'
  # Preserve the backup GPT within the verified artifact; scan all unused capacity.
  offset=expected
  while offset<n:
   length=min(4*1024**2,n-offset)
   chunk=os.pread(fd,length,offset)
   assert len(chunk)==length and chunk==bytes(length),'stale output tail'
   offset+=length
finally:
 os.close(fd)
print(json.dumps(dict(bytes=n,originalBytes=original_bytes,seeded=write,tailVerified=not write,mode=mode)))
"""


def probe(name, claim, namespace, mode, image, directory, write, expected_bytes=None, expected_output_bytes=None):
    output_path = '/dev/bootc-output' if mode == 'Block' else '/output'
    code = probe_code(mode, write, expected_bytes, output_path, expected_output_bytes)
    container = dict(name='probe', image=image, command=['/usr/bin/python3', '-c', code], securityContext=dict(allowPrivilegeEscalation=False, readOnlyRootFilesystem=True, capabilities=dict(drop=['ALL'])), resources=dict(requests=dict(cpu='100m', memory='32Mi'), limits=dict(cpu='1', memory='64Mi')))
    if mode == 'Block':
        container['volumeDevices'] = [dict(name='output', devicePath=output_path)]
    else:
        container['volumeMounts'] = [dict(name='output', mountPath='/output', readOnly=not write)]
    pod = m.create(dict(apiVersion='v1', kind='Pod', metadata=dict(name=name, namespace=namespace, annotations={'openshift.io/required-scc': 'restricted-v2'}), spec=dict(restartPolicy='Never', activeDeadlineSeconds=1800, automountServiceAccountToken=False, securityContext=dict(runAsNonRoot=True, seccompProfile=dict(type='RuntimeDefault')), containers=[container], volumes=[dict(name='output', persistentVolumeClaim=dict(claimName=claim, readOnly=not write))])), directory)
    deadline = time.monotonic()+1860
    while time.monotonic() < deadline:
        current = m.get('pod', name, namespace)
        if current['metadata']['uid'] != pod['metadata']['uid']:
            raise ValueError('probe replaced')
        if current.get('status', {}).get('phase') in ('Succeeded', 'Failed'):
            m.save(directory/(name+'-terminal.json'), current)
            logs = subprocess.check_output(m.BASE+['-n', namespace, 'logs', name], timeout=30)
            (directory/(name+'-result.json')).write_bytes(logs)
            if current['status']['phase'] != 'Succeeded':
                raise ValueError('output probe failed')
            return
        time.sleep(3)
    raise TimeoutError('output probe did not cease')


def wait_guest_start(writer, directory, seconds=600):
    """Use the fixed launcher marker only to time test interruption, never as result proof."""
    deadline = time.monotonic()+seconds
    while time.monotonic()<deadline:
        pod=m.get('pod',writer['name'])
        if pod['metadata']['uid']!=writer['uid']:
            raise ValueError('writer replaced before guest-start marker')
        if pod.get('status',{}).get('phase') in ('Succeeded','Failed'):
            raise ValueError('writer ceased before test interruption')
        logs=subprocess.run(m.BASE+['-n',m.SYSTEM,'logs',writer['name'],'-c','appliance','--limit-bytes=65536'],capture_output=True,timeout=30)
        observed=m.get('pod',writer['name'])
        if observed['metadata']['uid']!=writer['uid']:
            raise ValueError('writer replaced during guest-start observation')
        if logs.returncode==0 and b'bootc-appliance stage=guest-start' in logs.stdout.splitlines() and observed.get('status',{}).get('phase')=='Running':
            m.save(directory/'guest-start-observation.json',dict(worker=writer,marker='bootc-appliance stage=guest-start',purpose='test interruption readiness after launcher output creation; not result authority'))
            return observed
        time.sleep(2)
    raise TimeoutError('current writer did not emit guest-start marker')


def hold_reset(uid, directory):
    deadline = time.monotonic()+600
    while time.monotonic() < deadline:
        r = record(uid)
        z = (r or {}).get('retry', {}).get('reset', {})
        if z.get('pod'):
            pod = m.get('pod', z['pod']['name'])
            if pod['metadata']['uid'] != z['pod']['uid'] or z.get('completedAt'):
                raise ValueError('missed reset intervention window')
            finalizers = pod['metadata'].get('finalizers', [])+['test.bootc.example/reset-hold']
            patch = [dict(op='test', path='/metadata/resourceVersion', value=pod['metadata']['resourceVersion']), dict(op='add', path='/metadata/finalizers', value=finalizers)]
            subprocess.run(m.BASE+['-n', m.SYSTEM, 'patch', 'pod', pod['metadata']['name'], '--type=json', '-p', json.dumps(patch)], check=True, timeout=30, stdout=subprocess.DEVNULL)
            m.save(directory/'held-reset.json', m.get('pod', pod['metadata']['name']))
            return z['pod']
        time.sleep(0.2)
    raise TimeoutError('reset was not created')


def restart_after_reset(uid, held, directory, command):
    r = wait_record(uid, lambda r: bool(r.get('retry', {}).get('reset', {}).get('completedAt')), directory, 7500)
    if r['attempt'].get('worker'):
        raise ValueError('conversion overlapped retained reset')
    m.save(directory/'reset-completed-before-restart.json', r)
    command(m.BASE+['-n', m.SYSTEM, 'scale', 'deployment/story14-bootc', '--replicas=0'], 60)
    try:
        deadline = time.monotonic()+120
        while time.monotonic() < deadline:
            pods = [p for p in m.get('pods')['items'] if p['metadata'].get('labels', {}).get('app.kubernetes.io/instance')=='story14' and p['metadata'].get('labels', {}).get('app.kubernetes.io/name')=='bootc-volume-populator']
            if not pods:
                break
            time.sleep(2)
        else:
            raise TimeoutError('controller did not cease')
        pod = m.get('pod', held['name'])
        if pod['metadata']['uid'] != held['uid']:
            raise ValueError('reset replaced')
        finalizers = [f for f in pod['metadata'].get('finalizers', []) if f != 'test.bootc.example/reset-hold']
        patch = [dict(op='test', path='/metadata/resourceVersion', value=pod['metadata']['resourceVersion']), dict(op='replace', path='/metadata/finalizers', value=finalizers)]
        command(m.BASE+['-n', m.SYSTEM, 'patch', 'pod', held['name'], '--type=json', '-p', json.dumps(patch)], 30)
    finally:
        command(m.BASE+['-n', m.SYSTEM, 'scale', 'deployment/story14-bootc', '--replicas=1'], 60)
        command(m.BASE+['-n', m.SYSTEM, 'rollout', 'status', 'deployment/story14-bootc', '--timeout=180s'], 210)


def interrupt_reset(uid, held, directory, command):
    deadline = time.monotonic()+180
    while time.monotonic() < deadline:
        pod = m.get('pod', held['name'])
        if pod['metadata']['uid'] != held['uid']:
            raise ValueError('reset replaced')
        phase = pod.get('status', {}).get('phase')
        if phase == 'Running':
            break
        if phase in ('Succeeded', 'Failed'):
            raise ValueError('missed running-reset interruption window')
        time.sleep(0.2)
    else:
        raise TimeoutError('reset did not run')
    options = directory/'reset-stop-options.json'
    m.save(options, dict(apiVersion='v1', kind='DeleteOptions', preconditions=dict(uid=held['uid'], resourceVersion=pod['metadata']['resourceVersion'])))
    command(m.BASE+['delete', '--raw', '/api/v1/namespaces/'+m.SYSTEM+'/pods/'+held['name'], '-f', str(options)], 60)
    stopped = wait_record(uid, lambda r: r['phase']=='failed' and r['reason']=='StateRecoveryRequired', directory, 300)
    if stopped['attempt'].get('worker') or not stopped['retry']['reset'].get('stoppedAt') or stopped['retry']['reset'].get('completedAt'):
        raise ValueError('interrupted reset authorized conversion')
    m.save(directory/'interrupted-reset-record.json', stopped)
    command(m.BASE+['-n', m.SYSTEM, 'rollout', 'restart', 'deployment/story14-bootc'], 60)
    command(m.BASE+['-n', m.SYSTEM, 'rollout', 'status', 'deployment/story14-bootc', '--timeout=180s'], 210)
    time.sleep(10)
    after = record(uid)
    if after['attempt']['sequence'] != stopped['attempt']['sequence'] or after['attempt'].get('worker') or after['retry']['reset']['pod'] != held:
        raise ValueError('restart relaunched interrupted reset/conversion')
    m.save(directory/'interrupted-reset-after-restart.json', after)


CASE_NAMES = ('block-immediate', 'filesystem-immediate', 'block-wffc', 'filesystem-wffc', 'interrupted-reset')


def selected_cases(value):
    cases = value.split(',')
    if not cases or any(case not in CASE_NAMES for case in cases) or len(set(cases)) != len(cases):
        raise argparse.ArgumentTypeError('cases must be unique comma-separated names: '+','.join(CASE_NAMES))
    return cases


def result_manifest(cases):
    population = [case for case in cases if case != 'interrupted-reset']
    return dict(matrixPassed=set(cases)==set(CASE_NAMES), selectedCases=list(cases), selectedCaseCount=len(cases),
                cases=len(population), interruptedResetCases=int('interrupted-reset' in cases),
                restartAfterReset='block-immediate' in cases, simulated=False,
                partialBytes='external controlled fixture after real interrupted worker cessation',
                samePrimeReset=bool(population), smallerOutput=bool(population), tailVerified=bool(population), externalBoot=bool(population))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--values', type=Path, required=True)
    parser.add_argument('--prefix', required=True)
    parser.add_argument('--evidence', type=Path, required=True)
    parser.add_argument('--cases', type=selected_cases, default=list(CASE_NAMES))
    args = parser.parse_args()
    if not re.fullmatch(r'story16-[a-z0-9-]{1,20}', args.prefix):
        raise ValueError('fresh story16 prefix required')
    values = json.loads(args.values.read_text())
    if values['worker']['mode'] != 'appliance' or not re.fullmatch(r'quay.io/[^\s@]+@sha256:[a-f0-9]{64}', values.get('resetImage', '')):
        raise ValueError('packaged appliance and pinned reset image required')
    args.evidence.mkdir(parents=True, exist_ok=False)
    original = json.loads(subprocess.check_output(['helm', '--kube-context', 'etl7', 'get', 'values', 'story14', '-n', m.SYSTEM, '-o', 'json'], timeout=30))
    if not original.get('resetImage'):
        raise ValueError('deploy the reviewed retry-capable controller/reset values before running this suite')
    m.save(args.evidence/'original-values.json', original)
    classes = m.prepare_classes(args.prefix, args.evidence)
    values['retryLimit'] = 3
    values['worker']['candidate'] = dict(enabled=True, blockClassName='ontap-san', filesystemClassName='ontap-nas', scratchClassName='ontap-san', allowedProvisioners=[], blockWffcClassName=classes[0], filesystemWffcClassName=classes[1], scratchBytes=42949672960)
    journal = []
    def command(cmd, timeout=210):
        result = subprocess.run(cmd, capture_output=True, timeout=timeout)
        journal.append(dict(command=cmd, exit=result.returncode))
        m.save(args.evidence/'commands.json', journal)
        (args.evidence/('command-'+str(len(journal))+'.log')).write_bytes(result.stdout+result.stderr)
        result.check_returncode()
    def deploy(v, label):
        path = args.evidence/(label+'-values.json');m.save(path, v)
        command(['helm', '--kube-context', 'etl7', 'upgrade', '--install', 'story14', str(ROOT/'charts/bootc-volume-populator'), '-n', m.SYSTEM, '-f', str(path), '--wait', '--timeout', '180s'])
    try:
        deploy(values, 'candidate')
        for suffix, mode, sc in [('block-immediate', 'Block', 'ontap-san'), ('filesystem-immediate', 'Filesystem', 'ontap-nas'), ('block-wffc', 'Block', classes[0]), ('filesystem-wffc', 'Filesystem', classes[1]), ('interrupted-reset', 'Block', 'ontap-san')]:
            if suffix not in args.cases:
                continue
            directory = args.evidence/suffix;directory.mkdir()
            name = args.prefix+'-'+suffix
            pvc = m.request(name, mode, sc, '30Gi' if mode == 'Filesystem' else '20Gi', directory, m.SIZING_SOURCE)
            uid = pvc['metadata']['uid']
            placement = m.placement(name, mode, values['worker']['builderImage'], directory) if suffix.endswith('wffc') else None
            r = wait_record(uid, lambda r: r.get('attempt', {}).get('worker') is not None, directory)
            writer = r['attempt']['worker']
            deadline = time.monotonic()+600
            while time.monotonic() < deadline:
                pod = m.get('pod', writer['name'])
                if pod['metadata']['uid'] != writer['uid']:
                    raise ValueError('writer replaced')
                if pod.get('status', {}).get('phase') == 'Running':
                    break
                time.sleep(3)
            else:
                raise TimeoutError('writer did not run')
            pod = wait_guest_start(writer, directory)
            options = directory/'stop-options.json'
            m.save(options, dict(apiVersion='v1', kind='DeleteOptions', preconditions=dict(uid=writer['uid'], resourceVersion=pod['metadata']['resourceVersion'])))
            command(m.BASE+['delete', '--raw', '/api/v1/namespaces/'+m.SYSTEM+'/pods/'+writer['name'], '-f', str(options)], 60)
            failed = wait_record(uid, lambda r: r['phase']=='failed' and r['cleanup']['worker']=='complete' and r['cleanup']['scratch']=='complete' and r['cleanup']['credentials'] in ('complete', 'not-created'), directory, 900)
            if failed.get('result') or not failed['attempt']['appliance'].get('writersStoppedAt'):
                raise ValueError('missing positive prior cessation')
            m.save(directory/'failed-record.json', failed)
            probe(name+'-seed', failed['prime']['name'], m.SYSTEM, mode, values['worker']['builderImage'], directory, True)
            command(m.BASE+['-n', m.USER, 'patch', 'bootcimage', name, '--type=merge', '-p', json.dumps(dict(spec=dict(image=m.SOURCE)))], 30)
            if suffix in ('block-immediate', 'interrupted-reset'):
                held = hold_reset(uid, directory)
                if suffix == 'interrupted-reset':
                    interrupt_reset(uid, held, directory, command)
                    print('Passed interrupted-reset recovery gate', flush=True)
                    continue
                restart_after_reset(uid, held, directory, command)
            wait_record(uid, lambda r: r['cycle']['number']==2 and r['attempt']['sequence']==2, directory)
            completed = m.observe(name, uid, mode, sc, directory)
            z = completed['retry']['reset']
            if completed['prime']['uid'] != failed['prime']['uid'] or not z['removed'] or not z.get('completedAt') or z['priorSequence'] != 1 or completed['result']['appliance']['bytes'] >= 14487126016:
                raise ValueError('reset/smaller-output evidence mismatch')
            m.save(directory/'completed-record.json', completed)
            command(m.BASE+['-n', m.USER, 'patch', 'bootcimage', name, '--type=merge', '-p', json.dumps(dict(spec=dict(image=m.SOURCE), metadata=dict(annotations={'test.bootc.example/duplicate':'true'})))], 30)
            time.sleep(6)
            repeated = record(uid)
            if repeated['attempt']['sequence'] != 2 or repeated.get('result') != completed.get('result') or repeated['phase']!='succeeded':
                raise ValueError('duplicate correction changed completed output')
            m.save(directory/'duplicate-correction.json', repeated)
            if placement:
                m.stop_placement(placement, directory)
            probe(name+'-tail', name, m.USER, mode, values['worker']['builderImage'], directory, False, completed['result']['appliance']['bytes'], expected_output_bytes=completed['result']['appliance']['outputBytes'])
            command(['python3', str(ROOT/'test/prototype/story113/consumer.py'), '--claim', name, '--evidence-dir', str(directory/'consumer')], 1200)
            print('Passed same-prime retry/reset:', suffix, flush=True)
        m.save(args.evidence/'result.json', result_manifest(args.cases))
    finally:
        deploy(original, 'restored')


if __name__ == '__main__':
    main()
