#!/usr/bin/env bash
# Expose the Podman kind-network registry to in-cluster HTTP (controller preflight).
# Image pulls keep using localhost:5001 via the node containerd rewrite.
set -euo pipefail
source hack/dev-env.sh
state_dir=$BOOTC_FIXTURE_STATE_DIR
export KUBECONFIG="$state_dir/kubeconfig"
registry=${BOOTC_FIXTURE_REGISTRY_NAME:-bootc-fixture-registry}
system=bootc-fixture-system
ip=$(python3 -c 'import json,subprocess,sys
name=sys.argv[1]
nets=json.loads(subprocess.check_output(["podman","inspect",name], text=True))[0]["NetworkSettings"]["Networks"]
print(nets.get("kind", list(nets.values())[0])["IPAddress"])
' "$registry")
[[ "$ip" =~ ^[0-9.]+$ ]]
printf '%s\n' "$ip" > "$state_dir/registry-ip"
kubectl -n "$system" apply -f - <<YAML
apiVersion: v1
kind: Service
metadata:
  name: kind-registry
  namespace: $system
spec:
  clusterIP: None
  ports:
  - name: registry
    port: 5000
    targetPort: 5000
---
apiVersion: v1
kind: Endpoints
metadata:
  name: kind-registry
  namespace: $system
subsets:
- addresses:
  - ip: $ip
  ports:
  - name: registry
    port: 5000
YAML
