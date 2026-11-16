#!/usr/bin/env bash
# Administrator prerequisite setup. Never called implicitly by tests or Helm.
set -euo pipefail
export KIND_EXPERIMENTAL_PROVIDER=podman
registry=bootc-fixture-registry
cd /home/rspazzol/git/bootc-volume-populator
export BOOTC_FIXTURE_CLUSTER_NAME=bootc-story17-final
export BOOTC_FIXTURE_STATE_DIR=/tmp/bootc-story17-final-fixture
source hack/dev-env.sh
name=$BOOTC_FIXTURE_CLUSTER_NAME
source_state=/home/rspazzol/.local/state/bootc-volume-populator/fixture
# Refuse existing state/cluster; never perform recovery or overwrite retained data.
[[ ! -e "$BOOTC_FIXTURE_STATE_DIR" ]]
[[ -s "$source_state/values.json" ]]
podman container exists "$registry"
[[ "$(podman inspect "$registry" --format '{{.State.Running}}')" == true ]]
[[ "$(podman inspect "$registry" --format '{{.ImageName}}')" == docker.io/library/registry@sha256:6c5666b861f3505b116bb9aa9b25175e71210414bd010d92035ff64018f9457e ]]
# Read-only endpoint probe; do not start, replace, connect or publish to registry.
curl -fsS --max-time 15 http://127.0.0.1:5001/v2/ >/dev/null
state_dir=$BOOTC_FIXTURE_STATE_DIR
mkdir -p -m 700 "$state_dir"
if kind get clusters | grep -Fxq "$name"; then echo "Cluster $name already exists; preserve it and reuse its state directory." >&2; exit 1; fi
kind version | grep -F 'v0.31.0'
cat >"$state_dir/kind.yaml" <<'YAML'
kind: Cluster
apiVersion: kind.x-k8s.io/v1alpha4
nodes:
- role: control-plane
containerdConfigPatches:
- |-
  [plugins."io.containerd.cri.v1.images".registry]
    config_path = "/etc/containerd/certs.d"
YAML
kind create cluster --name "$name" --image kindest/node:v1.35.0@sha256:452d707d4862f52530247495d180205e029056831160e22870e37e3f6c1ac31f --config "$state_dir/kind.yaml" --kubeconfig "$state_dir/kubeconfig" --wait 180s
podman exec "$name-control-plane" mkdir -p /etc/containerd/certs.d/localhost:5001
printf '[host."http://bootc-fixture-registry:5000"]\n  capabilities = ["pull", "resolve"]\n' | podman exec -i "$name-control-plane" sh -c 'cat > /etc/containerd/certs.d/localhost:5001/hosts.toml'
registry_ip=$(podman inspect "$registry" --format '{{(index .NetworkSettings.Networks "kind").IPAddress}}')
[[ "$registry_ip" =~ ^[0-9.]+$ ]]
printf '%s\n' "$registry_ip" > "$state_dir/registry-ip"
export KUBECONFIG="$state_dir/kubeconfig"
[[ "$(kubectl config current-context)" == "kind-$BOOTC_FIXTURE_CLUSTER_NAME" ]]
kubectl create namespace bootc-fixture-system
kubectl label namespace bootc-fixture-system pod-security.kubernetes.io/enforce=restricted
kubectl create namespace bootc-fixture-tenant
kubectl label namespace bootc-fixture-tenant pod-security.kubernetes.io/enforce=restricted
# One installation ID and immutable key persist in Kubernetes across chart uninstall.
python3 - "$state_dir" <<'PY'
import base64,json,os,secrets,sys,uuid
path=sys.argv[1]
installation=str(uuid.uuid4())
open(path+'/installation-id','w').write(installation+'\n')
key={'apiVersion':'v1','kind':'Secret','metadata':{'name':'bootc-revision-key','namespace':'bootc-fixture-system'},'immutable':True,'type':'Opaque','data':{'key':base64.b64encode(secrets.token_bytes(32)).decode(),'keyId':base64.b64encode(str(uuid.uuid4()).encode()).decode()}}
fd=os.open(path+'/key.json',os.O_WRONLY|os.O_CREAT|os.O_EXCL,0o600)
with os.fdopen(fd,'w') as f:json.dump(key,f)
PY
kubectl create -f "$state_dir/key.json"
rm "$state_dir/key.json"
curl -fsSL --max-time 30 https://raw.githubusercontent.com/kubernetes-csi/volume-data-source-validator/v1.0.0/client/config/crd/populator.storage.k8s.io_volumepopulators.yaml -o "$state_dir/registration-crd.yaml"
printf 'ea4dd38b6be73196df3633e0eddd3c408c4004475b131d95deffed8d6ead1490  %s\n' "$state_dir/registration-crd.yaml" | sha256sum -c -
kubectl apply -f "$state_dir/registration-crd.yaml"
kubectl wait --for=condition=Established crd/volumepopulators.populator.storage.k8s.io --timeout=60s
./hack/kind/setup-storage.sh
# Copy only the existing fixture configuration; fresh identity/key remain local
# to this new cluster. No image builds, registry publication, or old-key reads.
python3 - "$source_state" "$state_dir" <<'PYVALUES'
import json, pathlib, re, sys, urllib.request
source, target = map(pathlib.Path, sys.argv[1:])
values = json.loads((source/'values.json').read_text())
assert not values.get('sourcePullSecretName'), 'fresh fixture must not depend on an existing credential Secret'
assert values.get('credentialRevisionKeySecretName') == 'bootc-revision-key'
for image in (values['controller']['image'], values['worker']['image'], values['resetImage']):
    match = re.fullmatch(r'localhost:5001/([^@]+)@(sha256:[a-f0-9]{64})', image)
    assert match, 'existing fixture images must be digest pinned'
    repo, digest = match.groups()
    request = urllib.request.Request('http://127.0.0.1:5001/v2/'+repo+'/manifests/'+digest, method='HEAD',
        headers={'Accept':'application/vnd.oci.image.manifest.v1+json, application/vnd.docker.distribution.manifest.v2+json'})
    with urllib.request.urlopen(request, timeout=20) as response:
        assert response.headers['Docker-Content-Digest'] == digest
values['installationId'] = (target/'installation-id').read_text().strip()
assert values['installationId'] != json.loads((source/'values.json').read_text())['installationId']
assert values['fixture']['image'].split(':5000/')[0] == (target/'registry-ip').read_text().strip()
(target/'values.json').write_text(json.dumps(values,indent=2)+'\n')
PYVALUES
printf 'Fresh fixture prepared at %s (context kind-%s). Existing fixture and registry preserved.\n' "$state_dir" "$name"
