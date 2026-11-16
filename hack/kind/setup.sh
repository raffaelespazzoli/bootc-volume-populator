#!/usr/bin/env bash
# Administrator prerequisite setup. Never called implicitly by tests or Helm.
set -euo pipefail
export KIND_EXPERIMENTAL_PROVIDER=podman
registry=bootc-fixture-registry
source hack/dev-env.sh
name=$BOOTC_FIXTURE_CLUSTER_NAME
state_dir=$BOOTC_FIXTURE_STATE_DIR
mkdir -p -m 700 "$state_dir"
if kind get clusters | grep -Fxq "$name"; then echo "Cluster $name already exists; preserve it and reuse its state directory." >&2; exit 1; fi
if podman container exists "$registry"; then echo "Registry $registry already exists; inspect it instead of replacing retained data." >&2; exit 1; fi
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
podman run -d --name "$registry" --network kind --publish 127.0.0.1:5001:5000 docker.io/library/registry@sha256:6c5666b861f3505b116bb9aa9b25175e71210414bd010d92035ff64018f9457e
podman exec "$name-control-plane" mkdir -p /etc/containerd/certs.d/localhost:5001
printf '[host."http://bootc-fixture-registry:5000"]\n  capabilities = ["pull", "resolve"]\n' | podman exec -i "$name-control-plane" sh -c 'cat > /etc/containerd/certs.d/localhost:5001/hosts.toml'
registry_ip=$(podman inspect "$registry" --format '{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}')
[[ "$registry_ip" =~ ^[0-9.]+$ ]]
printf '%s\n' "$registry_ip" > "$state_dir/registry-ip"
export KUBECONFIG="$state_dir/kubeconfig"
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
printf 'Setup complete. Retain %s and the immutable key Secret. Next: hack/kind/build-images.sh\n' "$state_dir"
