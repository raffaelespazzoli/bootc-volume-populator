import json,sys,subprocess
from pathlib import Path
ROOT=Path(__file__).resolve().parents[2];sys.path.insert(0,str(ROOT/'test/prototype/story113'));import matrix
out=Path(__file__).resolve().parent
values=json.loads(subprocess.check_output(['helm','--kube-context','etl7','get','values','story14','-n',matrix.SYSTEM,'-o','json'],timeout=30));pins=json.loads((ROOT/'docs/story-1.13-acceptance-index.json').read_text())['artifacts']
assert values['worker']['mode']=='appliance'
for k in ['applianceImage','builderImage','verifierImage','runtimeSHA256']:assert values['worker'][k]==pins[k]
assert values['controller']['image']==pins['controllerImage'];matrix.save(out/'candidate-values.json',values)
records=matrix.get('configmaps')['items'];pods=matrix.get('pods')['items'];summary=[]
for name,uid in [('story113-review-diag3-fs-wffc','1ff988c0-7296-4c48-9564-d6b58383fe57'),('story113-review-diag3-block-wffc','653be627-8216-4e7a-bd43-a0c5e47e18a4')]:
 d=out/name;d.mkdir(exist_ok=True);cms=[x for x in records if x['metadata'].get('labels',{}).get(matrix.PREFIX+'request-uid')==uid and x['metadata'].get('labels',{}).get(matrix.PREFIX+'component')=='request-state'];assert len(cms)==1
 cm=cms[0];r=json.loads(cm['data']['request.json']);assert r['request']['uid']==uid;matrix.save(d/'record.json',cm);pvc=matrix.get('pvc',name,matrix.USER);assert pvc['metadata']['uid']==uid;matrix.save(d/'pvc.json',pvc)
 if r.get('result'):
  pv=matrix.get('pv',r['result']['pv']['name']);assert pv['metadata']['uid']==r['result']['pv']['uid'] and pv['spec']['claimRef']['uid']==uid;matrix.save(d/'pv.json',pv)
 matrix.capture(r,d)
 s=dict(claim=name,requestUID=uid,phase=r['phase'],stage=r['stage'],reason=r['reason'],result=r.get('result'),cleanup=r.get('cleanup'),available=[p.name for p in d.iterdir()]);summary.append(s)
matrix.save(out/'reboot-inspection.json',summary)
for s in summary:print(json.dumps(s))
