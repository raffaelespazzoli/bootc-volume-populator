#!/usr/bin/env bash
set -euo pipefail
export GOTOOLCHAIN=go1.27.3
source hack/dev-env.sh
state_dir=$BOOTC_FIXTURE_STATE_DIR
test -s "$state_dir/kubeconfig"
mkdir -p "$state_dir/bin"
CGO_ENABLED=0 go build -trimpath -o "$state_dir/bin/bootc-volume-populator" ./cmd/bootc-volume-populator
CGO_ENABLED=0 go build -trimpath -o "$state_dir/bin/fixture-worker" ./cmd/fixture-worker
# Kind keeps the simulated fixture worker; product images are controller + converter.
cp Dockerfile "$state_dir/Dockerfile"
cp test/images/fixture/Containerfile "$state_dir/Dockerfile.fixture"
podman build -f "$state_dir/Dockerfile" -t localhost:5001/controller:v1 "$state_dir"
podman build -f "$state_dir/Dockerfile.fixture" -t localhost:5001/fixture:v1 "$state_dir"
podman push --tls-verify=false --digestfile "$state_dir/controller-digest" localhost:5001/controller:v1
podman push --tls-verify=false --digestfile "$state_dir/worker-digest" localhost:5001/fixture:v1
cp "$state_dir/controller-digest" "$state_dir/reset-digest"
python3 - "$state_dir" <<'PY'
import json,sys
p=sys.argv[1]
def read(name):return open(p+'/'+name).read().strip()
digest='localhost:5001/controller@'+read('controller-digest')
values={
  'resetImage':digest,
  'installationId':read('installation-id'),
  'credentialRevisionKeySecretName':'bootc-revision-key',
  'retryLimit':0,
  'controller':{'image':digest},
  'worker':{'image':'localhost:5001/fixture@'+read('worker-digest'),'mode':'fixture'},
  'fixture':{'image':read('registry-ip')+':5000/fixture:v1','insecureRegistry':True},
  'storageClassName':'bootc-fixture-csi',
  'trustBundleSecretName':'',
}
open(p+'/values.json','w').write(json.dumps(values,indent=2)+'\n')
PY
printf 'Digest-pinned fixture values written to %s/values.json\n' "$state_dir"
