#!/usr/bin/env bash
set -euo pipefail
chart=charts/bootc-volume-populator
if helm template default "$chart" >/dev/null 2>&1; then
  echo 'default values unexpectedly bypassed administrator prerequisites' >&2; exit 1
fi
args=(--set installationId=11111111-1111-1111-1111-111111111111 --set credentialRevisionKeySecretName=fixture-key --set controller.image=example.test/controller@sha256:$(printf 'a%.0s' {1..64}) --set worker.image=example.test/worker@sha256:$(printf 'b%.0s' {1..64}) --set fixture.image=registry.example.test/fixture:v1 --set storageClassName=standard)
helm lint "$chart" "${args[@]}"
helm template fixture "$chart" --namespace bootc-fixture "${args[@]}" >/dev/null
helm template fixture "$chart" --namespace bootc-fixture "${args[@]}" --set retryLimit=0 --set fixture.insecureRegistry=true >/dev/null
if helm template fixture "$chart" "${args[@]}" --set retryLimit=-1 >/dev/null 2>&1; then exit 1; fi
if helm template fixture "$chart" "${args[@]}" --set worker.image=example.test/worker:latest >/dev/null 2>&1; then exit 1; fi

rendered=$(mktemp)
trap 'rm -f "$rendered"' EXIT
helm template fixture "$chart" --namespace bootc-fixture "${args[@]}" --set 'imagePullSecrets[0].name=worker-pull-auth' > "$rendered"
# Both the worker ServiceAccount and controller Pod receive the existing pull setting.
awk '/^kind: ServiceAccount/{sa=1} /^kind: /&&$2!="ServiceAccount"{sa=0} /^---/{sa=0} sa{print}' "$rendered" | grep -A8 'name: fixture-bootc-worker' | grep -q 'worker-pull-auth'
