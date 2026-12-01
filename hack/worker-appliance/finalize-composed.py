#!/usr/bin/env python3
"""Finalize reusable images from anonymously verified cluster composition."""
import argparse,hashlib,importlib.util,json,os,re,signal,subprocess,time,uuid
from pathlib import Path


def original_provenance(evidence, current_source, target):
    original = (evidence/'initial-source-sha256.txt').read_text().strip()
    if not re.fullmatch(r'[a-f0-9]{64}', original) or original != current_source:
        raise ValueError('original compilation source fingerprint does not match')
    if json.loads((evidence/'compilation-target.json').read_text()) != target:
        raise ValueError('original compilation target does not match')
    return original


def verified_composition(evidence, binaries):
    inputs = json.loads((evidence/'bootstrap/inputs.json').read_text())
    bootstrap = json.loads((evidence/'bootstrap/result.json').read_text())
    publication = json.loads((evidence/'cluster-package/published.json').read_text())
    composition = json.loads((evidence/'cluster-composition/lineage.json').read_text())
    repo = 'quay.io/raffaelespazzoli/bootc-volume-upload-worker'
    guest = repo+'@'+(evidence/'guest-digest.txt').read_text().strip()
    if bootstrap['exitCode'] != 0 or bootstrap['runId'] != inputs['run_id'] or bootstrap['source'] != inputs['source'] or guest != inputs['source']:
        raise ValueError('bootstrap identity does not match this build')
    if any(publication[key] != bootstrap[key] for key in ('runId', 'source', 'bytes', 'sha256')):
        raise ValueError('published disk does not match bootstrap')
    if publication['image'] != repo+'@sha256:'+publication['manifestSHA256']:
        raise ValueError('published disk manifest identity mismatch')
    expected = dict(runId=bootstrap['runId'], diskBytes=bootstrap['bytes'],
                    diskSHA256=bootstrap['sha256'], containerDisk=publication['image'],
                    launcherSHA256=binaries['appliance-launcher'])
    if any(composition[key] != value for key, value in expected.items()):
        raise ValueError('composition does not match this build')
    if not re.fullmatch(re.escape(repo)+r'@sha256:[a-f0-9]{64}', composition['applianceImage']):
        raise ValueError('invalid composed appliance pin')
    return composition


def main():
    raise SystemExit("retired publication path; use hack/worker-appliance/cloud-release.py")
    parser=argparse.ArgumentParser(description=__doc__);parser.add_argument('--evidence',type=Path,required=True);parser.add_argument('--authfile',type=Path,required=True);args=parser.parse_args()
    if args.authfile.stat().st_mode & 0o077:raise ValueError('private auth required')
    root=Path(__file__).resolve().parents[2];p=args.evidence.resolve();repo='quay.io/raffaelespazzoli/bootc-volume-upload-worker';inputs=json.loads((p/'bootstrap/inputs.json').read_text());tag='story113-'+inputs['run_id'][:8];env=os.environ.copy();env['REGISTRY_AUTH_FILE']=str(args.authfile.resolve())
    if not re.fullmatch(re.escape(repo)+r'@sha256:[a-f0-9]{64}',inputs['source']) or str(uuid.UUID(inputs['run_id']))!=inputs['run_id']:raise ValueError('only canonical reusable worker image finalization allowed')
    if (p/'lineage.json').exists() or (p/'cluster-final-commands.json').exists():raise ValueError('finalization identity already used; recover explicitly')
    spec=importlib.util.spec_from_file_location('build_go',root/'hack/worker-appliance/build-go.py');m=importlib.util.module_from_spec(spec);spec.loader.exec_module(m)
    expected_source=original_provenance(p,m.source_hash(),m.COMPILATION_TARGET);binaries=json.loads((p/'binary-sha256.json').read_text());journal=[]
    if set(binaries)!={'appliance-worker','appliance-launcher','verifier','controller'} or any(not re.fullmatch(r'[a-f0-9]{64}',digest) for digest in binaries.values()):raise ValueError('invalid compiled binary inventory')
    def check():
     if m.source_hash()!=expected_source:raise ValueError('packaging sources changed')
     for name,digest in binaries.items():
      if hashlib.sha256((root/'bin'/name).read_bytes()).hexdigest()!=digest:raise ValueError('compiled binary changed')
    def run(command,label,timeout=1800):
     started=time.time();code=125
     with (p/(label+'.log')).open('wb') as out:
      child=subprocess.Popen(command,cwd=root,env=env,stdout=out,stderr=subprocess.STDOUT,start_new_session=True)
      try:code=child.wait(timeout=timeout)
      except subprocess.TimeoutExpired:os.killpg(child.pid,signal.SIGKILL);child.wait(timeout=30);code=124
      finally:
       if child.poll() is None:os.killpg(child.pid,signal.SIGKILL);child.wait(timeout=30)
       journal.append(dict(command=command,cwd=str(root),exit=code,elapsedSeconds=time.time()-started));(p/'cluster-final-commands.json').write_text(json.dumps(journal,indent=2))
     if code:raise RuntimeError(label+' failed: '+str(code))
    def publish(image,label):
     digestfile=p/(label+'-digest.txt')
     run(['podman','push','--digestfile',str(digestfile),image],label+'-push')
     digest=digestfile.read_text().strip()
     if not re.fullmatch(r'sha256:[a-f0-9]{64}',digest):raise ValueError('invalid published digest')
     pin=repo+'@'+digest
     run(['skopeo','inspect','--no-creds','--format','{{.Digest}}','docker://'+pin],label+'-anonymous-inspect',60)
     if (p/(label+'-anonymous-inspect.log')).read_text().strip()!=digest:raise ValueError('anonymous digest mismatch')
     return pin
    
    check();lineage=verified_composition(p,binaries);outer=lineage['applianceImage'];images={}
    if not all(lineage[k] is True for k in ['anonymousInputVerified','anonymousOuterPull','anonymousRawHashVerified','credentialRemoved']) or lineage['launcherSHA256']!=binaries['appliance-launcher']:raise ValueError('verified composition lineage required')
    for name,file in [('verifier','build/appliance/Containerfile.verifier'),('controller','Dockerfile')]:
     image=repo+':'+tag+'-'+name;run(['podman','build','-f',file,'-t',image,'.'],name+'-build');images[name]=publish(image,name)
    check()
    result=dict(runtimeSHA256=binaries['appliance-worker'],binarySHA256=binaries,sourceSHA256=expected_source,guestImage=repo+'@'+(p/'guest-digest.txt').read_text().strip(),applianceImage=outer,builderImage=m.BUILDER,verifierImage=images['verifier'],controllerImage=images['controller'],containerDisk=lineage['containerDisk'],diskSHA256=lineage['diskSHA256'],diskBytes=lineage['diskBytes'],anonymousOuterPull=True,resumedAfterAPIOutage=(p/'bootstrap/recovery.json').exists(),bootstrapRecovery=str(p/'bootstrap/recovery.json') if (p/'bootstrap/recovery.json').exists() else None,publicationLineage=str(p/'cluster-composition/lineage.json'),publicationMethod='restricted cluster OCI composition with anonymous full verification',buildWorkflowRefinement='restricted cluster publication avoids host API-stream export; compiled binaries unchanged')
    (p/'lineage.json').write_text(json.dumps(result,indent=2)+'\n');print('Completed exact-identity resumed packaging',p/'lineage.json')


if __name__ == '__main__':
    main()
