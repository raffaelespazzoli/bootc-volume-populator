#!/usr/bin/env bash
set -euo pipefail
source hack/dev-env.sh
state_dir=$BOOTC_FIXTURE_STATE_DIR
export KUBECONFIG="$state_dir/kubeconfig"
export KIND_EXPERIMENTAL_PROVIDER=podman
system=bootc-fixture-system
tenant=bootc-fixture-tenant
release=fixture
chart=charts/bootc-volume-populator
test -s "$KUBECONFIG"
test -s "$state_dir/values.json"
[[ "$(kubectl config current-context)" == "kind-$BOOTC_FIXTURE_CLUSTER_NAME" ]]
# Verify prerequisites, including immutability, without printing key values.
kubectl -n "$system" get secret bootc-revision-key -o json | jq -e '.immutable==true and (.data.key|length)>=44' >/dev/null
function diagnostics() {
  local code=$?
  if (( code != 0 )); then
    mkdir -p "$state_dir/diagnostics"
    kubectl get pods,pvc -A -o wide >"$state_dir/diagnostics/resources.txt" 2>&1 || true
    kubectl get pv -o wide >"$state_dir/diagnostics/pvs.txt" 2>&1 || true
    kubectl get events -A --sort-by=.metadata.creationTimestamp >"$state_dir/diagnostics/events.txt" 2>&1 || true
    kubectl -n "$system" logs deployment/fixture-bootc --tail=100 >"$state_dir/diagnostics/controller.txt" 2>&1 || true
    echo "Failure diagnostics retained in $state_dir/diagnostics; no test resources deleted." >&2
  fi
  exit "$code"
}
trap diagnostics EXIT
function deploy() {
 helm upgrade --install "$release" "$chart" --namespace "$system" -f "$state_dir/values.json" --wait --timeout 180s
 kubectl -n "$system" rollout status deployment/fixture-bootc --timeout=180s
}
function wait_annotation() {
 local name=$1 expected=$2
 local timeout_seconds=${BOOTC_FIXTURE_WAIT_SECONDS:-240}
 [[ "$timeout_seconds" =~ ^[0-9]+$ ]] && (( timeout_seconds >= 30 && timeout_seconds <= 1800 )) || { echo "Fixture wait must be 30–1800 seconds" >&2; return 1; }
 local deadline=$((SECONDS + timeout_seconds))
 while (( SECONDS < deadline )); do
  value=$(kubectl -n "$tenant" get pvc "$name" -o json | jq -r '.metadata.annotations["bootc-volume-populator.redhat-cop.com/phase"] // ""')
  [[ "$value" != "$expected" ]] || return 0
  if [[ "$expected" == succeeded && "$value" == failed ]]; then
   echo "$name reached terminal failed instead of succeeded" >&2; return 1
  fi
  sleep 2
 done
 echo "Timed out waiting for $name phase $expected" >&2; return 1
}
