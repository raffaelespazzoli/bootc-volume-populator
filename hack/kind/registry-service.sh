#!/usr/bin/env bash
# Expose the kind-network registry to in-cluster HTTP (controller preflight).
# Image pulls keep using localhost:5001 via the node containerd rewrite.
set -euo pipefail
source hack/dev-env.sh
state_dir=$BOOTC_FIXTURE_STATE_DIR
export KUBECONFIG="$state_dir/kubeconfig"
registry=${BOOTC_FIXTURE_REGISTRY_NAME:-bootc-fixture-registry}
tool=${BOOTC_CONTAINER_TOOL:-podman}
case "$tool" in
  podman|docker) ;;
  *) echo "unsupported container tool: $tool" >&2; exit 1 ;;
esac
system=bootc-fixture-system
ip=$("$tool" inspect "$registry" --format '{{with index .NetworkSettings.Networks "kind"}}{{.IPAddress}}{{end}}')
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
