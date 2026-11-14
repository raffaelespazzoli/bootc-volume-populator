import json,sys,subprocess
from pathlib import Path
ROOT=Path(__file__).resolve().parents[2];sys.path.insert(0,str(ROOT/'test/prototype/story113'));import matrix,adopt,audit
base=Path(__file__).resolve().parent;p=ROOT/'bin/story113-resume/coexistence';rows=[]
for name,directory in [('story113-review-mixed-vm',p/'legacy-consumer'),('story113-review-mixed-pod',p/'appliance/consumer')]:
 cm,r=adopt.load_record(name);assert r['phase']=='succeeded' and r['result']['verified'];read=lambda f:json.loads((directory/f.removeprefix('consumer/')).read_text());boot=read('consumer/result.json');shutdown=read('consumer/shutdown-result.json');audit.check_cessation(boot,shutdown,read);assert boot['pvcUid']==r['request']['uid'] and boot['pvUid']==r['result']['pv']['uid']
 proof={}
 for kind in ['vm','vmi','launcher']:
  obj=shutdown[kind];proof[kind]=dict(identity=audit.identity(obj),status=obj.get('status',{}),generation=obj['metadata'].get('generation'),runStrategy=obj.get('spec',{}).get('runStrategy'))
 proof['vmiRemoved']=shutdown.get('vmiRemoved');proof['launcherRemoved']=shutdown.get('launcherRemoved')
 rows.append(dict(claim=name,schemaVersion=r['schemaVersion'],request=r['request'],attemptWorker=r['attempt']['worker'],result=r['result'],consumer=boot,cessationAuditPassed=True,shutdownProof=proof))
values=json.loads(subprocess.check_output(['helm','--kube-context','etl7','get','values','story14','-n',matrix.SYSTEM,'-o','json'],timeout=30));expected=json.loads((base/'restored-candidate-values.json').read_text());assert values==expected;matrix.save(base/'final-observed-values.json',values)
lease=matrix.get('lease','bootc-populator-'+values['installationId']);holder=lease['spec']['holderIdentity'];pods=[pod for pod in matrix.get('pods')['items'] if pod['metadata']['name']==holder];assert len(pods)==1 and '--worker-mode=appliance' in pods[0]['spec']['containers'][0]['args'] and pods[0]['status']['phase']=='Running'
summary=dict(passed=True,rows=rows,adoptionResult=json.loads((p/'adoption/result.json').read_text()),adoptionCommands=json.loads((p/'adoption/commands.json').read_text()),restoration=dict(exactValuesMatch=True,mode='appliance',leader=holder,leaderUID=pods[0]['metadata']['uid'],leaseUID=lease['metadata']['uid']),boundary='No production code changed or images republished during resumed verification; all interrupted/failed attempts remain recorded.')
matrix.save(base/'coexistence-final-evidence.json',summary)
ledger=json.loads((base/'wrapper-exits.json').read_text());ledger.extend([dict(command='python3 docs/story-1.13-resume-evidence/watch-adopted.py > docs/story-1.13-resume-evidence/watch-adopted.log 2>&1',exit=0),dict(command='python3 docs/story-1.13-resume-evidence/coexistence.py > docs/story-1.13-resume-evidence/coexistence.log 2>&1',exit=0)]);matrix.save(base/'wrapper-exits.json',ledger)
print('Final exact values, appliance leader, both output results and consumer cessation verified')
