import copy,json,subprocess,sys,time
from pathlib import Path
ROOT=Path(__file__).resolve().parents[2];sys.path.insert(0,str(ROOT/'test/prototype/story113'));import matrix,adopt
base=Path(__file__).resolve().parent;assert json.loads((base/'resumed-matrix-result.json').read_text())['matrixPassed']
p=ROOT/'bin/story113-resume/coexistence';p.mkdir();journal=[]
final=json.loads((base/'restored-candidate-values.json').read_text());legacy=copy.deepcopy(final);record=json.loads(json.loads((base/'legacy-retained-record.json').read_text())['data']['request.json']);legacy['worker']['mode']='vm'
for k in ['applianceImage','builderImage','verifierImage']:legacy['worker'][k]=record['attempt']['vm']['invocation'][k]
legacyfile=p/'legacy-values.json';matrix.save(legacyfile,legacy);finalfile=p/'appliance-values.json';matrix.save(finalfile,final)
def run(cmd,label,timeout=240):
 start=time.time()
 with (p/(label+'.log')).open('wb') as out:r=subprocess.run(cmd,stdout=out,stderr=subprocess.STDOUT,timeout=timeout)
 journal.append(dict(command=cmd,exit=r.returncode,start=start,end=time.time()));matrix.save(base/'coexistence-commands.json',journal);r.check_returncode()
def deploy(file,label):
 run(['helm','--kube-context','etl7','upgrade','--install','story14',str(ROOT/'charts/bootc-volume-populator'),'-n',matrix.SYSTEM,'-f',str(file),'--wait','--timeout','180s'],label)
 mode=json.loads(file.read_text())['worker']['mode'];deadline=time.monotonic()+180
 while time.monotonic()<deadline:
  lease=matrix.get('lease','bootc-populator-'+final['installationId']);leaders=[pod['metadata']['name'] for pod in matrix.get('pods')['items'] if pod['metadata'].get('labels',{}).get('app.kubernetes.io/instance')=='story14' and '--worker-mode='+mode in pod['spec']['containers'][0].get('args',[]) and pod['status'].get('phase')=='Running']
  if lease['spec'].get('holderIdentity') in leaders:return
  time.sleep(3)
 raise TimeoutError('mode-specific leader deadline')
def active(claim,version):
 deadline=time.monotonic()+600
 while time.monotonic()<deadline:
  try:cm,r=adopt.load_record(claim)
  except ValueError:time.sleep(3);continue
  if r['phase']=='failed':raise ValueError('fresh coexistence request failed')
  a=r.get('attempt') or {};v=a.get('vm') or a.get('appliance') or {}
  if r['schemaVersion']==version and a.get('worker') and a.get('scratch') and (version==3 or v.get('vmi') and v.get('launchers')):
   matrix.save(p/(claim+'-active.json'),cm);return
  time.sleep(3)
 raise TimeoutError('active writer identity deadline')
try:
 deploy(legacyfile,'legacy-deploy');run(['python3',str(ROOT/'test/prototype/story14/request.py'),'--name','story113-review-mixed-vm','--credential','explicit'],'legacy-request');active('story113-review-mixed-vm',2)
 deploy(finalfile,'appliance-deploy');d=p/'appliance';d.mkdir();claim=matrix.request('story113-review-mixed-pod','Block','ontap-san','20Gi',d);active('story113-review-mixed-pod',3)
 run(['python3',str(ROOT/'test/prototype/story113/adopt.py'),'--claim','story113-review-mixed-vm','--claim','story113-review-mixed-pod','--claim','story113-mixed-vm-1','--claim','story113-mixed-appliance-1','--claim','story113-review-1112-block-immediate','--values',str(finalfile),'--legacy-values',str(legacyfile),'--evidence',str(p/'adoption')],'adopt',1200)
 print('Mode change/uninstall/reinstall adoption passed',flush=True)
 run(['python3',str(ROOT/'test/prototype/story14/observe.py'),'--name','story113-review-mixed-vm','--evidence-dir',str(p/'legacy-population')],'legacy-observe',4600)
 run(['python3',str(ROOT/'test/prototype/story14/consumer.py'),'--claim','story113-review-mixed-vm','--evidence-dir',str(p/'legacy-consumer')],'legacy-consumer',1200)
 matrix.observe('story113-review-mixed-pod',claim['metadata']['uid'],'Block','ontap-san',d)
 run(['python3',str(ROOT/'test/prototype/story113/consumer.py'),'--claim','story113-review-mixed-pod','--evidence-dir',str(d/'consumer')],'appliance-consumer',1200)
 matrix.save(base/'coexistence-result.json',dict(passed=True,activeRuntimes=[2,3],retainedFailed=True,retainedCompleted=True,legacyHandoffAndBoot=True,applianceHandoffAndBoot=True,evidence=str(p)))
finally:
 deploy(finalfile,'restore');observed=json.loads(subprocess.check_output(['helm','--kube-context','etl7','get','values','story14','-n',matrix.SYSTEM,'-o','json'],timeout=30));assert observed==final;matrix.save(base/'coexistence-restoration.json',dict(passed=True,valuesMatch=True,leaderMode='appliance'))
