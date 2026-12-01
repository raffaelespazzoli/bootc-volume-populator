#!/usr/bin/env python3
"""Build and publish only reusable packaged-Go worker tooling with checked lineage."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import subprocess
import signal
import time
import uuid

ROOT=Path(__file__).resolve().parents[2]
REPOSITORY='quay.io/raffaelespazzoli/bootc-volume-upload-worker'
BUILDER=REPOSITORY+'@sha256:96ee2625a5283c739e1e7d3d5395c1c8de1d548ae10d146bdd39e06b52ee457c'


def source_hash():
    digest=hashlib.sha256()
    paths=[ROOT/name for name in ('go.mod','go.sum','Dockerfile','.dockerignore')]
    for directory in ('api','cmd','internal'):
        paths.extend(path for path in (ROOT/directory).rglob('*.go') if not path.name.endswith('_test.go'))
    paths.extend((ROOT/'internal/worker/payload').glob('*.py'))
    for directory in ('build/appliance','build/worker-appliance','hack/worker-appliance','hack/prototype/vm'):
        paths.extend(path for path in (ROOT/directory).iterdir() if path.is_file() and (path.suffix in ('.py','.service','.lock') or path.name.startswith('Containerfile')))
    for path in sorted(set(paths)):
        digest.update(str(path.relative_to(ROOT)).encode()+b'\0'+path.read_bytes()+b'\0')
    return digest.hexdigest()


COMPILATION_TARGET = dict(GOOS='linux', GOARCH='amd64', GOAMD64='v1', CGO_ENABLED='0')


def build_environment():
    environment = os.environ.copy()
    environment.update(GOTOOLCHAIN='go1.27.3', **COMPILATION_TARGET)
    return environment


def record_initial_provenance(evidence, fingerprint):
    # Written before compilation; resumed finalization must never replace it.
    with (evidence/'initial-source-sha256.txt').open('x') as stream:
        stream.write(fingerprint+'\n')
    with (evidence/'compilation-target.json').open('x') as stream:
        json.dump(COMPILATION_TARGET, stream, sort_keys=True)


def verify_compilation_target(build_info):
    settings = dict(line.strip().split('\t', 1)[1].split('=', 1)
                    for line in build_info.splitlines()
                    if line.strip().startswith('build\t') and '=' in line)
    if any(settings.get(key) != value for key, value in COMPILATION_TARGET.items()):
        raise ValueError('compiled binary target differs from Linux amd64 contract')


def main():
    raise SystemExit("retired publication path; use hack/worker-appliance/cloud-release.py")
    p=argparse.ArgumentParser(description=__doc__)
    p.add_argument('--evidence',type=Path,required=True)
    p.add_argument('--authfile',type=Path)
    p.add_argument('--cluster-publication',action='store_true',help='Publish/verify reusable OS and outer layers in restricted cluster Pods')
    args=p.parse_args()
    if args.cluster_publication and not args.authfile:
        p.error('--cluster-publication requires --authfile')
    args.evidence=args.evidence.resolve();args.evidence.mkdir(parents=True,exist_ok=False)
    run_id=str(uuid.uuid4());tag='story113-'+run_id[:8]
    environment=build_environment()
    if args.authfile:
        if args.authfile.stat().st_mode & 0o077:
            raise ValueError('auth file must be private')
        environment['REGISTRY_AUTH_FILE']=str(args.authfile.resolve())
    journal=[]
    def run(command,label,timeout=1800):
        started=time.time()
        code=125
        with (args.evidence/(label+'.log')).open('wb') as out:
            child=subprocess.Popen(command,cwd=ROOT,env=environment,stdout=out,stderr=subprocess.STDOUT,start_new_session=True)
            try:
                code=child.wait(timeout=timeout)
            except subprocess.TimeoutExpired:
                os.killpg(child.pid,signal.SIGKILL)
                child.wait(timeout=30)
                code=124
            finally:
                if child.poll() is None:
                    os.killpg(child.pid,signal.SIGKILL)
                    child.wait(timeout=30)
                journal.append(dict(command=command,cwd=str(ROOT),exit=code,elapsedSeconds=time.time()-started))
                (args.evidence/'commands.json').write_text(json.dumps(journal,indent=2)+'\n')
        if code:
            raise RuntimeError(label+' failed with exit '+str(code))
    def publish(image,label):
        digest_file=args.evidence/(label+'-digest.txt')
        run(['podman','push','--digestfile',str(digest_file),image],label+'-push')
        digest=digest_file.read_text().strip()
        if len(digest)!=71 or not digest.startswith('sha256:') or any(c not in '0123456789abcdef' for c in digest[7:]):
            raise ValueError('invalid publication digest')
        pin=REPOSITORY+'@'+digest
        run(['skopeo','inspect','--no-creds','--format','{{.Digest}}','docker://'+pin],label+'-anonymous-inspect',60)
        if (args.evidence/(label+'-anonymous-inspect.log')).read_text().strip()!=digest:
            raise ValueError('anonymous pin mismatch')
        return pin
    initial=source_hash()
    record_initial_provenance(args.evidence, initial)
    for name in ('appliance-worker','appliance-launcher','verifier','controller'):
        run(['go','build','-trimpath','-ldflags=-buildid=','-o','bin/'+name,'./cmd/'+name],name+'-compile')
        run(['go','version','-m','bin/'+name],name+'-target')
        verify_compilation_target((args.evidence/(name+'-target.log')).read_text())
    binaries={name:hashlib.sha256((ROOT/'bin'/name).read_bytes()).hexdigest() for name in ('appliance-worker','appliance-launcher','verifier','controller')}
    (args.evidence/'binary-sha256.json').write_text(json.dumps(binaries,indent=2)+'\n')
    runtime=binaries['appliance-worker']
    guest_tag=REPOSITORY+':'+tag+'-guest'
    run(['podman','build','-f','build/appliance/Containerfile.guest','-t',guest_tag,'.'],'guest-build')
    guest=publish(guest_tag,'guest')
    bootstrap=args.evidence/'bootstrap'
    run(['python3','hack/worker-appliance/bootstrap.py','run','--context','etl7','--source',guest,'--worker',BUILDER,'--run-id',run_id,'--build-seconds','3600','--evidence-dir',str(bootstrap)],'bootstrap',6000)
    if args.cluster_publication:
        packager_tag=REPOSITORY+':'+tag+'-packager'
        run(['podman','build','-f','build/appliance/Containerfile.packager','-t',packager_tag,'.'],'packager-build')
        packager=publish(packager_tag,'packager')
        run(['python3','hack/worker-appliance/publish-retained.py','--bootstrap',str(bootstrap),'--evidence',str(args.evidence/'cluster-package'),'--authfile',str(args.authfile.resolve()),'--tool-image',packager,'--defer-anonymous-pull-to-composer'],'cluster-package',4200)
        composer_tag=REPOSITORY+':'+tag+'-composer'
        run(['podman','build','-f','build/appliance/Containerfile.composer','-t',composer_tag,'.'],'composer-build')
        composer=publish(composer_tag,'composer')
        run(['python3','hack/worker-appliance/compose-retained.py','--build',str(args.evidence),'--authfile',str(args.authfile.resolve()),'--tool-image',composer],'cluster-composition',4200)
        if source_hash()!=initial or any(hashlib.sha256((ROOT/'bin'/name).read_bytes()).hexdigest()!=digest for name,digest in binaries.items()):
            raise ValueError('packaging sources or compiled binaries changed')
        run(['python3','hack/worker-appliance/finalize-composed.py','--evidence',str(args.evidence),'--authfile',str(args.authfile.resolve())],'cluster-finalization',4200)
        print('Packaged reusable Go tooling:',args.evidence/'lineage.json')
        return
    raw=ROOT/'bin'/tag/'worker.raw'
    run(['python3','hack/worker-appliance/export.py','--evidence-dir',str(bootstrap),'--output',str(raw)],'export',2100)
    run(['python3','hack/worker-appliance/package.py','--evidence-dir',str(bootstrap),'--image',REPOSITORY+':'+tag+'-disk'],'containerdisk-package',7200)
    lineage=json.loads((bootstrap/'lineage.json').read_text())
    outer_tag=REPOSITORY+':'+tag+'-outer'
    run(['podman','build','-f','build/appliance/Containerfile','--build-arg','GUEST_IMAGE='+lineage['containerDisk'],'-t',outer_tag,'.'],'outer-build')
    outer=publish(outer_tag,'outer')
    images={}
    for name,file in (('verifier','build/appliance/Containerfile.verifier'),('controller','Dockerfile')):
        image=REPOSITORY+':'+tag+'-'+name
        run(['podman','build','-f',file,'-t',image,'.'],name+'-build')
        images[name]=publish(image,name)
    run(['skopeo','copy','--src-no-creds','--preserve-digests','docker://'+outer,'dir:'+str(raw.parent/'anonymous-outer')],'outer-anonymous-pull')
    if source_hash()!=initial:
        raise ValueError('sources changed during packaging; repeat with stable reviewed sources')
    if any(hashlib.sha256((ROOT/'bin'/name).read_bytes()).hexdigest()!=digest for name,digest in binaries.items()):
        raise ValueError('compiled binaries changed during packaging')
    result=dict(runtimeSHA256=runtime,binarySHA256=binaries,sourceSHA256=initial,guestImage=guest,applianceImage=outer,builderImage=BUILDER,verifierImage=images['verifier'],controllerImage=images['controller'],containerDisk=lineage['containerDisk'],diskSHA256=lineage['diskSHA256'],diskBytes=lineage['diskBytes'],anonymousOuterPull=True)
    (args.evidence/'lineage.json').write_text(json.dumps(result,indent=2)+'\n')
    print('Packaged reusable Go tooling:',args.evidence/'lineage.json')


if __name__=='__main__':
    main()
