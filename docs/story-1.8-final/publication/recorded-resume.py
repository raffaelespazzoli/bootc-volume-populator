import hashlib,importlib.util,json,os,signal,subprocess,time
from pathlib import Path
root=Path('/home/rspazzol/git/bootc-volume-populator');p=Path('/tmp/story18-reviewed-build-1116b')
auth=Path('/tmp/story18-auth-path').read_text().strip()
spec=importlib.util.spec_from_file_location('build_go',root/'hack/worker-appliance/build-go.py');m=importlib.util.module_from_spec(spec);spec.loader.exec_module(m)
source=(p/'initial-source-sha256.txt').read_text().strip();binaries=json.loads((p/'binary-sha256.json').read_text())
def check():
 assert m.source_hash()==source
 assert json.loads((p/'compilation-target.json').read_text())==m.COMPILATION_TARGET
 assert all(hashlib.sha256((root/'bin'/name).read_bytes()).hexdigest()==value for name,value in binaries.items())
check()
inputs=json.loads((p/'bootstrap/inputs.json').read_text());tag='story113-'+inputs['run_id'][:8];env=os.environ.copy();env['REGISTRY_AUTH_FILE']=auth;journal=[]
def run(cmd,label,timeout=1800):
 start=time.time();code=125
 with (p/(label+'.log')).open('wb') as out:
  child=subprocess.Popen(cmd,cwd=root,env=env,stdout=out,stderr=subprocess.STDOUT,start_new_session=True)
  try:code=child.wait(timeout=timeout)
  except subprocess.TimeoutExpired:
   os.killpg(child.pid,signal.SIGKILL);child.wait();code=124
  finally:
   if child.poll() is None:os.killpg(child.pid,signal.SIGKILL);child.wait()
   journal.append(dict(command=cmd,cwd=str(root),exit=code,elapsedSeconds=time.time()-start));(p/'cluster-resume-commands.json').write_text(json.dumps(journal,indent=2)+'\n')
 if code:raise RuntimeError(label+' failed with exit '+str(code))
def publish(image,label):
 path=p/(label+'-digest.txt');run(['podman','push','--digestfile',str(path),image],label+'-push')
 digest=path.read_text().strip();assert len(digest)==71 and digest.startswith('sha256:') and all(c in '0123456789abcdef' for c in digest[7:])
 pin=m.REPOSITORY+'@'+digest
 run(['skopeo','inspect','--no-creds','--format','{{.Digest}}','docker://'+pin],label+'-anonymous-inspect',60)
 assert (p/(label+'-anonymous-inspect.log')).read_text().strip()==digest
 return pin
for kind in ('packager','composer'):
 image=m.REPOSITORY+':'+tag+'-'+kind
 run(['podman','build','-f','build/appliance/Containerfile.'+kind,'-t',image,'.'],kind+'-build')
 pin=publish(image,kind)
 if kind=='packager':
  run(['python3','hack/worker-appliance/publish-retained.py','--bootstrap',str(p/'bootstrap'),'--evidence',str(p/'cluster-package'),'--authfile',auth,'--tool-image',pin,'--defer-anonymous-pull-to-composer'],'cluster-package',4200)
 else:
  run(['python3','hack/worker-appliance/compose-retained.py','--build',str(p),'--authfile',auth,'--tool-image',pin],'cluster-composition',4200)
 check()
run(['python3','hack/worker-appliance/finalize-composed.py','--evidence',str(p),'--authfile',auth],'cluster-finalization',4200)
print('Verified cluster publication:',p/'lineage.json')
