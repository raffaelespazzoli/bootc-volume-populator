import json,sys,time
from pathlib import Path
ROOT=Path(__file__).resolve().parents[2];sys.path.insert(0,str(ROOT/'test/prototype/story113'));import matrix,adopt
base=Path(__file__).resolve().parent;out=ROOT/'bin/story113-resume/coexistence/appliance';deadline=time.monotonic()+7200
while time.monotonic()<deadline:
 cm,r=adopt.load_record('story113-review-mixed-pod');matrix.save(out/'watched-record.json',cm);matrix.capture(r,out)
 if r['phase'] in ['succeeded','failed']:
  matrix.save(base/'adopted-appliance-observed.json',dict(phase=r['phase'],stage=r['stage'],reason=r['reason'],request=r['request'],result=r.get('result')));break
 time.sleep(10)
else:raise TimeoutError('adopted appliance observation deadline')
