#!/usr/bin/env bash
set -euo pipefail
export GOTOOLCHAIN=go1.27.3
source hack/dev-env.sh
state_dir=$BOOTC_FIXTURE_STATE_DIR
test -s "$state_dir/kubeconfig"
mkdir -p "$state_dir/bin"
CGO_ENABLED=0 go build -trimpath -o "$state_dir/bin/controller" ./cmd/controller
CGO_ENABLED=0 go build -trimpath -o "$state_dir/bin/fixture-worker" ./cmd/fixture-worker
CGO_ENABLED=0 go build -trimpath -o "$state_dir/bin/reset-worker" ./cmd/reset-worker
# A temporary build context contains only static binaries and the reviewed Dockerfiles.
cp Dockerfile Dockerfile.fixture Dockerfile.reset "$state_dir/"
podman build -f "$state_dir/Dockerfile" -t localhost:5001/controller:v1 "$state_dir"
podman build -f "$state_dir/Dockerfile.fixture" -t localhost:5001/fixture:v1 "$state_dir"
podman build -f "$state_dir/Dockerfile.reset" -t localhost:5001/reset:v1 "$state_dir"
podman push --tls-verify=false --digestfile "$state_dir/reset-digest" localhost:5001/reset:v1
podman push --tls-verify=false --digestfile "$state_dir/controller-digest" localhost:5001/controller:v1
podman push --tls-verify=false --digestfile "$state_dir/worker-digest" localhost:5001/fixture:v1
python3 - "$state_dir" <<'PY'
import json,sys
p=sys.argv[1]
def read(name):return open(p+'/'+name).read().strip()
values={'resetImage':'localhost:5001/reset@'+read('reset-digest'),'installationId':read('installation-id'),'credentialRevisionKeySecretName':'bootc-revision-key','retryLimit':0,'controller':{'image':'localhost:5001/controller@'+read('controller-digest')},'worker':{'image':'localhost:5001/fixture@'+read('worker-digest')},'fixture':{'image':read('registry-ip')+':5000/fixture:v1','insecureRegistry':True},'storageClassName':'bootc-fixture-csi'}
open(p+'/values.json','w').write(json.dumps(values,indent=2)+'\n')
PY
printf 'Digest-pinned fixture values written to %s/values.json\n' "$state_dir"
