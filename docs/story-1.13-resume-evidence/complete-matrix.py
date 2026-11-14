import json,sys,subprocess,time,threading
from pathlib import Path
from concurrent.futures import ThreadPoolExecutor
ROOT=Path(__file__).resolve().parents[2];sys.path.insert(0,str(ROOT/'test/prototype/story113'));import matrix
base=Path(__file__).resolve().parent;out=ROOT/'bin/story113-resume/diag4';out.mkdir(parents=True);values=json.loads((base/'candidate-values.json').read_text());journal=[];lock=threading.Lock();rows=[]
def run(cmd,label,timeout):
 start=time.time()
 with (out/(label+'.log')).open('wb') as log:r=subprocess.run(cmd,stdout=log,stderr=subprocess.STDOUT,timeout=timeout)
 with lock:
  journal.append(dict(command=cmd,exit=r.returncode,start=start,end=time.time()));matrix.save(base/'matrix-commands.json',journal)
 r.check_returncode()
def observe(*args,**kwargs):
 deadline=time.monotonic()+9000;errors=[]
 while True:
  try:return matrix.observe(*args,**kwargs)
  except (subprocess.CalledProcessError,subprocess.TimeoutExpired) as e:
   errors.append(dict(time=time.time(),type=type(e).__name__,command=e.cmd));matrix.save(args[4]/'observation-errors.json',errors)
   if time.monotonic()>deadline:raise
   time.sleep(10)
def positive(mode,key,size,suffix):
 name='story113-review-diag4-'+suffix;d=out/suffix;d.mkdir();sc=values['worker']['candidate'][key];pvc=matrix.request(name,mode,sc,size,d,matrix.SIZING_SOURCE);pod=matrix.placement(name,mode,values['worker']['builderImage'],d);print('Started '+name,flush=True)
 r=observe(name,pvc['metadata']['uid'],mode,sc,d);print('Verified '+name,flush=True);matrix.stop_placement(pod,d)
 run(['python3',str(ROOT/'test/prototype/story113/consumer.py'),'--claim',name,'--evidence-dir',str(d/'consumer')],suffix+'-consumer',1200)
 run(['python3',str(ROOT/'test/prototype/story113/audit.py'),'--evidence',str(d)],suffix+'-audit',30)
 measurement=[json.loads(x.split(' ',1)[1]) for x in (d/'measurements.txt').read_text().splitlines() if x.startswith('BOOTC_APPLIANCE_MEASUREMENT ')][0]
 summary=dict(case=suffix,claim=name,requestUID=pvc['metadata']['uid'],result=r['result'],placementAudit=json.loads((d/'placement-audit.json').read_text()),measurement=measurement,consumer=json.loads((d/'consumer/result.json').read_text()),fullEvidence=str(d),passed=True)
 with lock:rows.append(summary);matrix.save(base/'diag4-positive-results.json',rows)
 print('Passed '+name,flush=True)
def deploy(label):
 path=out/(label+'-values.json');matrix.save(path,values);run(['helm','--kube-context','etl7','upgrade','--install','story14',str(ROOT/'charts/bootc-volume-populator'),'-n',matrix.SYSTEM,'-f',str(path),'--wait','--timeout','180s'],label,210)
with ThreadPoolExecutor(max_workers=2) as pool:
 futures=[pool.submit(positive,'Block','blockWffcClassName','20Gi','block-wffc'),pool.submit(positive,'Filesystem','filesystemWffcClassName','30Gi','fs-wffc')];errors=[]
 for f in futures:
  try:f.result()
  except BaseException as e:errors.append(e)
 if errors:raise errors[0]
with matrix.restore_candidate(values,deploy,out):
 for suffix,size,enabled,reason in [('small-output','1Gi',True,'InsufficientCapacity'),('disabled-admission','20Gi',False,'UnsupportedConfiguration')]:
  values['worker']['candidate']['enabled']=enabled;deploy(suffix);d=out/suffix;d.mkdir();name='story113-review-1112-'+suffix;pvc=matrix.request(name,'Block','ontap-san',size,d);r=observe(name,pvc['metadata']['uid'],'Block','ontap-san',d,reason,guest_failure=enabled)
  if not enabled:matrix.audit_rejection(r,d)
  rows.append(dict(case=suffix,claim=name,requestUID=pvc['metadata']['uid'],reason=reason,passed=True));matrix.save(base/'diag4-all-results.json',rows);print('Passed '+suffix,flush=True)
matrix.save(base/'restoration.json',json.loads((out/'negative-restoration.json').read_text()));matrix.save(base/'restored-candidate-values.json',values)
matrix.save(base/'resumed-matrix-result.json',dict(matrixPassed=True,rows=rows,immediateRows='Previously completed post-review Immediate rows recorded in repository acceptance index; not rerun',interruptionBoundary='Original/diag2/diag3 WFFC conversions succeeded but final diagnostics lost through DNS/auth interruptions and host reboot; diag4 supplies unchanged full audit. FS diag2 builder-pull failure retained as unknown cause.',simulated=False))
