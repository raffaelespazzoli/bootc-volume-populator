#!/usr/bin/env python3
"""Package/publish only a checksum-verified bootstrap worker OS as containerDisk."""
import argparse
import hashlib
import json
import os
import re
from pathlib import Path
import shutil
import subprocess


def main():
    raise SystemExit("retired publication path; use hack/worker-appliance/cloud-release.py")
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--evidence-dir',type=Path,required=True)
    parser.add_argument('--image',default='quay.io/raffaelespazzoli/bootc-volume-upload-worker:story14-appliance')
    args=parser.parse_args()
    image=args.image
    if not re.fullmatch(r'quay\.io/raffaelespazzoli/bootc-volume-upload-worker:[a-zA-Z0-9_][a-zA-Z0-9_.-]{0,127}',image):raise ValueError('worker tooling repository required')
    exported=json.loads((args.evidence_dir/'export-result.json').read_text())
    source=json.loads((args.evidence_dir/'result.json').read_text())
    raw=Path(exported['path'])
    if source['source'].split('@')[0]!='quay.io/raffaelespazzoli/bootc-volume-upload-worker' or source['bytes']!=exported['bytes'] or source['sha256']!=exported['sha256'] or raw.stat().st_size!=exported['bytes']:raise ValueError('appliance lineage mismatch')
    with raw.open('rb') as f:
        if hashlib.file_digest(f,'sha256').hexdigest()!=exported['sha256']:raise ValueError('appliance bytes changed')
    context=raw.parent/'.containerdisk';context.mkdir(exist_ok=False)
    os.link(raw,context/'disk.raw')
    shutil.copyfile(Path(__file__).resolve().parents[2]/'build/worker-appliance/Containerfile.containerdisk',context/'Containerfile')
    def run(cmd,log):
        with (args.evidence_dir/log).open('wb') as out:subprocess.run(cmd,check=True,timeout=1800,stdout=out,stderr=subprocess.STDOUT)
    run(['podman','build','-f',str(context/'Containerfile'),'-t',image,'--label','bootc-volume-populator.redhat-cop.com/os-source='+source['source'],'--label','bootc-volume-populator.redhat-cop.com/disk-sha256='+source['sha256'],str(context)],'containerdisk-build.log')
    digestfile=args.evidence_dir/'containerdisk-digest.txt'
    run(['podman','push','--digestfile',str(digestfile),image],'containerdisk-push.log')
    digest=digestfile.read_text().strip();pinned=image.split(':')[0]+'@'+digest
    anonymous=subprocess.check_output(['skopeo','inspect','--no-creds','--format','{{.Digest}}','docker://'+pinned],timeout=60).decode().strip()
    if anonymous!=digest:raise ValueError('anonymous artifact pull mismatch')
    anonymous_dir=raw.parent/'.anonymous-pull'
    run(['skopeo','copy','--src-no-creds','--preserve-digests','docker://'+pinned,'dir:'+str(anonymous_dir)],'anonymous-pull.log')
    (args.evidence_dir/'lineage.json').write_text(json.dumps(dict(bootcImage=source['source'],builderImage=source['worker'],diskBytes=source['bytes'],diskSHA256=source['sha256'],containerDisk=pinned,anonymousInspect=True,anonymousPull=True),indent=2)+'\n')
    print('Published verified worker containerDisk:',pinned)


if __name__=='__main__':main()
