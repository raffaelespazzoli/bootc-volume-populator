#!/usr/bin/env bash
set -euo pipefail
chart=charts/bootc-volume-populator
if helm template default "$chart" >/dev/null 2>&1; then
  echo 'default values unexpectedly bypassed administrator prerequisites' >&2; exit 1
fi
args=(--set resetImage=example.test/reset@sha256:$(printf 'a%.0s' {1..64}) --set installationId=11111111-1111-1111-1111-111111111111 --set credentialRevisionKeySecretName=fixture-key --set controller.image=example.test/controller@sha256:$(printf 'a%.0s' {1..64}) --set worker.image=example.test/worker@sha256:$(printf 'b%.0s' {1..64}) --set fixture.image=registry.example.test/fixture:v1 --set storageClassName=standard)
helm lint "$chart" "${args[@]}"
helm template fixture "$chart" --namespace bootc-fixture "${args[@]}" >/dev/null
helm template fixture "$chart" --namespace bootc-fixture "${args[@]}" --set retryLimit=0 --set fixture.insecureRegistry=true >/dev/null
if helm template fixture "$chart" "${args[@]}" --set retryLimit=-1 >/dev/null 2>&1; then exit 1; fi
if helm template fixture "$chart" "${args[@]}" --set worker.image=example.test/worker:latest >/dev/null 2>&1; then exit 1; fi

rendered=$(mktemp)
trap 'rm -f "$rendered"' EXIT
helm template fixture "$chart" --namespace bootc-fixture "${args[@]}" --set 'imagePullSecrets[0].name=worker-pull-auth' > "$rendered"
grep -q -- 'resources: \[virtualmachines\]' "$rendered"
# Both the worker ServiceAccount and controller Pod receive the existing pull setting.
awk '/^kind: ServiceAccount/{sa=1} /^kind: /&&$2!="ServiceAccount"{sa=0} /^---/{sa=0} sa{print}' "$rendered" | grep -A8 'name: fixture-bootc-worker' | grep -q 'worker-pull-auth'

vmargs=(--set storageClassName=ontap-san --set worker.mode=vm --set worker.applianceImage=quay.io/example/appliance@sha256:$(printf 'c%.0s' {1..64}) --set worker.builderImage=quay.io/example/builder@sha256:$(printf 'd%.0s' {1..64}) --set worker.verifierImage=quay.io/example/verifier@sha256:$(printf 'e%.0s' {1..64}))
# VM source resolution does not consume the fixture-only source reference.
helm template fixture "$chart" "${args[@]}" "${vmargs[@]}" --set-string fixture.image= >/dev/null
if helm template fixture "$chart" "${args[@]}" --set-string fixture.image= >/dev/null 2>&1; then
  echo 'fixture mode accepted an empty fixture image' >&2; exit 1
fi
helm template fixture "$chart" "${args[@]}" "${vmargs[@]}" \
  --set worker.candidate.enabled=true \
  --set worker.candidate.filesystemClassName=ontap-nas \
  --set worker.candidate.blockWffcClassName=story15-san-wffc \
  --set worker.candidate.filesystemWffcClassName=story15-nas-wffc > "$rendered"
grep -q -- '--candidate-block-wffc-class=story15-san-wffc' "$rendered"
grep -q -- '--candidate-filesystem-wffc-class=story15-nas-wffc' "$rendered"
grep -q -- '--candidate-scratch-bytes=42949672960' "$rendered"
for invalid in 'worker.candidate.enabled=invalid' 'worker.candidate.sourceDigest=deprecated' 'worker.candidate.scratchBytes=513' 'worker.candidate.scratchBytes=-1' 'worker.candidate.blockWffcClassName=Invalid_Class'; do
  if helm template fixture "$chart" "${args[@]}" "${vmargs[@]}" --set "$invalid" >/dev/null 2>&1; then
    echo "Invalid candidate value accepted: $invalid" >&2; exit 1
  fi
done

# Appliance mode retains legacy VM recovery privileges but supplies only packaged runtime data.
applianceargs=("${vmargs[@]}" --set worker.mode=appliance --set worker.runtimeSHA256=$(printf 'f%.0s' {1..64}))
helm template fixture "$chart" "${args[@]}" "${applianceargs[@]}" --set-string fixture.image= > "$rendered"
grep -q -- '--worker-mode=appliance' "$rendered"
grep -q -- '--appliance-profile=restricted-kvm-v1' "$rendered"
grep -q -- '--appliance-resources-json=' "$rendered"
grep -q -- 'resources: \[virtualmachines\]' "$rendered"
for invalid in 'worker.runtimeSHA256=short' 'worker.securityProfile=privileged' 'worker.resources.requests.unknown=1' 'worker.applianceImage=quay.io/example/appliance:latest'; do
  if helm template fixture "$chart" "${args[@]}" "${applianceargs[@]}" --set "$invalid" >/dev/null 2>&1; then
    echo "Invalid appliance value accepted: $invalid" >&2; exit 1
  fi
done

if helm template fixture "$chart" "${args[@]}" --set resetImage=example.test/reset:latest >/dev/null 2>&1; then exit 1; fi
helm template fixture "$chart" "${args[@]}" --set retryLimit=5 >/dev/null
