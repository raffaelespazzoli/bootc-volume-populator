#!/usr/bin/env python3
"""Build isolated fault payload pins; production source and images are not altered."""
import argparse
import json
import os
from pathlib import Path
import shutil
import subprocess
import uuid

ROOT = Path(__file__).resolve().parents[3]


def main():
    p=argparse.ArgumentParser(description=__doc__)
    p.add_argument('--case',choices=['partial','corrupt','exit-mismatch','exit-alias'],required=True)
    p.add_argument('--evidence-dir',type=Path,required=True)
    a=p.parse_args();a.evidence_dir.mkdir(parents=True,exist_ok=False)
    staging=ROOT/'bin'/('story14-negative-'+a.case+'-'+uuid.uuid4().hex[:8]);staging.mkdir(exist_ok=False)
    for name in ['api','cmd','internal']:
        shutil.copytree(ROOT/name,staging/name,ignore=shutil.ignore_patterns('__pycache__'))
    for name in ['go.mod','go.sum','Dockerfile']:
        shutil.copyfile(ROOT/name,staging/name)
    payload=staging/'internal/worker/payload'
    fault=(ROOT/'test/prototype/story14/faults/convert.py').read_text().replace("CASE = 'PARTIAL'",'CASE = '+repr(a.case.upper().replace('-','_')))
    (payload/'convert.py').write_text(fault)
    if a.case in ['exit-mismatch','exit-alias']:
        path=payload/'supervisor.py';s=path.read_text()
        s=s.replace("    raw = json.dumps(result, separators=(',', ':')).encode()", "    # Test-only contradictory success result with actual nonzero exit retained.\n    result.update(outcome='succeeded', stage='verifying', category='Success', bytes=cfg['artifactBytes'], sha256='a'*64)\n    raw = json.dumps(result, separators=(',', ':')).encode()")
        if a.case=='exit-alias':
            s=s.replace("sha256='a'*64)", "sha256='a'*64, ConverterExitCode=0)")
        path.write_text(s)
    (staging/'bin').mkdir()
    env=dict(os.environ,GOTOOLCHAIN='go1.27.3',GOPATH='/tmp/bootc-go',GOMODCACHE='/tmp/bootc-gomod',GOCACHE=str(ROOT/'bin/.story14-gocache'),GOTMPDIR=str(ROOT/'bin/.story14-go-tmp'),CGO_ENABLED='0')
    image='quay.io/raffaelespazzoli/bootc-volume-upload-controller:story14-negative-'+a.case
    def run(command,log,seconds=600):
        with (a.evidence_dir/log).open('wb') as f:subprocess.run(command,cwd=staging,env=env,check=True,timeout=seconds,stdout=f,stderr=subprocess.STDOUT)
    run(['go','build','-trimpath','-o','bin/controller','./cmd/controller'],'build.log')
    run(['podman','build','-f','Dockerfile','-t',image,'.'],'image.log')
    digestfile=a.evidence_dir.resolve()/'digest.txt'
    run(['podman','push','--digestfile',str(digestfile),image],'push.log',1200)
    digest=digestfile.read_text().strip()
    (a.evidence_dir/'pin.json').write_text(json.dumps(dict(case=a.case,controllerImage=image.split(':')[0]+'@'+digest,realConversion=False),indent=2)+'\n')
    print('Published test-only negative controller:',a.case,digest)


if __name__=='__main__':main()
