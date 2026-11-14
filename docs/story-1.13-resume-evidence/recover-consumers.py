import json,sys,subprocess,time
from pathlib import Path
from concurrent.futures import ThreadPoolExecutor
ROOT=Path(__file__).resolve().parents[2];sys.path.insert(0,str(ROOT/'test/prototype/story113'));import matrix,audit
base=Path(__file__).resolve().parent
bulk=ROOT/'bin/story113-resume';bulk.mkdir(parents=True,exist_ok=True)
def recover(name):
 d=base/name;r=json.loads(json.loads((d/'record.json').read_text())['data']['request.json']);placement=matrix.get('pod',name+'-placement',matrix.USER);assert placement['spec']['volumes'][0]['persistentVolumeClaim']['claimName']==name;matrix.save(d/'placement.json',placement);matrix.stop_placement(placement,d)
 out=bulk/name/'consumer';cmd=['python3',str(ROOT/'test/prototype/story113/consumer.py'),'--claim',name,'--evidence-dir',str(out)];start=time.time();res=subprocess.run(cmd,timeout=1200);matrix.save(d/'recovery-command.json',dict(command=cmd,exit=res.returncode,start=start,end=time.time()));res.check_returncode()
 read=lambda f:json.loads((out/f.removeprefix('consumer/')).read_text());boot=read('consumer/result.json');audit.check_cessation(boot,read('consumer/shutdown-result.json'),read)
 assert boot['pvcUid']==r['request']['uid'] and boot['pvUid']==r['result']['pv']['uid'];matrix.save(d/'recovery-result.json',dict(boot=boot,cessationPassed=True,diagnosticGap='Host reboot erased local snapshots; worker/verifier cleanup completed. Full diagnostic audit not claimed.'))
with ThreadPoolExecutor(max_workers=2) as pool:list(pool.map(recover,['story113-review-diag3-fs-wffc','story113-review-diag3-block-wffc']))
