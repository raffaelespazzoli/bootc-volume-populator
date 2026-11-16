#!/usr/bin/env bash
# Administrator-only CSI test infrastructure. Never installed by the product chart.
set -euo pipefail
source hack/dev-env.sh
state_dir=$BOOTC_FIXTURE_STATE_DIR
export KUBECONFIG="$state_dir/kubeconfig"
[[ "$(kubectl config current-context)" == "kind-$BOOTC_FIXTURE_CLUSTER_NAME" ]]
kubectl apply -f hack/kind/storage.yaml
if ! kubectl -n bootc-fixture-storage rollout status statefulset/csi-hostpathplugin --timeout=240s; then
 mkdir -p "$state_dir/diagnostics"
 kubectl -n bootc-fixture-storage describe pods > "$state_dir/diagnostics/storage-pods.txt" 2>&1 || true
 kubectl -n bootc-fixture-storage logs statefulset/csi-hostpathplugin --all-containers --tail=100 > "$state_dir/diagnostics/storage-logs.txt" 2>&1 || true
 exit 1
fi
kubectl get storageclass bootc-fixture-csi -o json > "$state_dir/storageclass.json"
jq -e '.provisioner=="hostpath.csi.k8s.io" and .volumeBindingMode=="WaitForFirstConsumer"' "$state_dir/storageclass.json" >/dev/null
kubectl get csidriver hostpath.csi.k8s.io -o json | jq -e '.spec.fsGroupPolicy=="File"' >/dev/null
