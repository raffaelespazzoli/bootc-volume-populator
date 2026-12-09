#!/usr/bin/env bash
set -euo pipefail
export GOTOOLCHAIN=go1.27.3
source hack/dev-env.sh
state_dir=$BOOTC_FIXTURE_STATE_DIR
test -s "$state_dir/kubeconfig"
mkdir -p "$state_dir/bin"
CGO_ENABLED=0 go build -trimpath -o "$state_dir/bin/bootc-volume-populator" ./cmd/bootc-volume-populator
CGO_ENABLED=0 go build -trimpath -o "$state_dir/bin/fixture-worker" ./cmd/fixture-worker
# Kind builds the simulated writer image and writes product-chart values with
# worker.mode=fixture plus source.allowedImage / source.insecureRegistry.
cp Dockerfile "$state_dir/Dockerfile"
cp test/images/fixture/Containerfile "$state_dir/Dockerfile.fixture"
podman build -f "$state_dir/Dockerfile" -t localhost:5001/controller:v1 "$state_dir"
podman build -f "$state_dir/Dockerfile.fixture" -t localhost:5001/fixture:v1 "$state_dir"
podman push --tls-verify=false --digestfile "$state_dir/controller-digest" localhost:5001/controller:v1
podman push --tls-verify=false --digestfile "$state_dir/worker-digest" localhost:5001/fixture:v1
python3 - "$state_dir" <<'PY'
import json,sys
p=sys.argv[1]
def read(name):return open(p+'/'+name).read().strip()
controller='localhost:5001/controller@'+read('controller-digest')
worker='localhost:5001/fixture@'+read('worker-digest')
# Kind values for the product chart: simulated worker + allowlisted local source.
values={
  'installationId':read('installation-id'),
  'retryLimit':0,
  'logLevel':'info',
  'controller':{'image':controller,'resources':{'requests':{'cpu':'50m','memory':'64Mi'},'limits':{'cpu':'500m','memory':'256Mi'}}},
  'worker':{
    'mode':'fixture',
    'image':worker,
    'bindPrivilegedSCC':False,
    'resources':{'requests':{'cpu':'50m','memory':'64Mi'},'limits':{'memory':'256Mi'}},
  },
  # Controller preflight uses in-cluster Service (hack/kind/registry-service.sh).
  # Node pulls of worker digests still use localhost:5001 → containerd rewrite.
  'source':{
    'allowedImage':'kind-registry.bootc-fixture-system.svc:5000/fixture:v1',
    'insecureRegistry':True,
  },
  'storageClassName':'bootc-fixture-csi',
  'trustBundleSecretName':'',
}
open(p+'/values.json','w').write(json.dumps(values,indent=2)+'\n')
PY
printf 'Digest-pinned kind values written to %s/values.json\n' "$state_dir"
