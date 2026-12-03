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
if helm template fixture "$chart" "${args[@]}" --set logLevel=trace >/dev/null 2>&1; then echo 'invalid logLevel accepted' >&2; exit 1; fi
if helm template fixture "$chart" "${args[@]}" --set logLevel= >/dev/null 2>&1; then echo 'empty logLevel accepted' >&2; exit 1; fi
if grep -Ei 'logLevel|log-level' charts/bootc-volume-populator/crds/bootc-volume-populator.redhat-cop.com_bootcimages.yaml; then
  echo 'BootcImage CRD exposes logLevel' >&2; exit 1
fi
if helm template fixture "$chart" "${args[@]}" --set worker.image=example.test/worker:latest >/dev/null 2>&1; then exit 1; fi

rendered=$(mktemp)
trap 'rm -f "$rendered"' EXIT
helm template fixture "$chart" --namespace bootc-fixture "${args[@]}" --set 'imagePullSecrets[0].name=worker-pull-auth' > "$rendered"
if grep -q -- 'resources: \[virtualmachines\]' "$rendered"; then
  echo 'kubevirt RBAC still rendered' >&2; exit 1
fi
# Both the worker ServiceAccount and controller Pod receive the existing pull setting.
awk '/^kind: ServiceAccount/{sa=1} /^kind: /&&$2!="ServiceAccount"{sa=0} /^---/{sa=0} sa{print}' "$rendered" | grep -A8 'name: fixture-bootc-worker' | grep -q 'worker-pull-auth'

if helm template fixture "$chart" "${args[@]}" --set worker.mode=vm >/dev/null 2>&1; then
  echo 'vm mode still accepted' >&2; exit 1
fi
if helm template fixture "$chart" "${args[@]}" --set-string fixture.image= >/dev/null 2>&1; then
  echo 'fixture mode accepted an empty fixture image' >&2; exit 1
fi
applianceargs=(--set storageClassName=ontap-san --set trustBundleSecretName=install-trust --set worker.mode=appliance --set worker.applianceImage=quay.io/example/appliance@sha256:$(printf 'c%.0s' {1..64}) --set worker.builderArchiveSHA256=$(printf 'd%.0s' {1..64}) --set worker.verifierImage=quay.io/example/verifier@sha256:$(printf 'e%.0s' {1..64}) --set worker.runtimeSHA256=$(printf 'f%.0s' {1..64}))
helm template fixture "$chart" --namespace bootc-fixture "${args[@]}" "${applianceargs[@]}" \
  --set worker.candidate.enabled=true \
  --set worker.candidate.blockClassName=ontap-san \
  --set worker.candidate.filesystemClassName=ontap-nas \
  --set worker.candidate.scratchClassName=ontap-san \
  --set worker.candidate.blockWffcClassName=story15-san-wffc \
  --set worker.candidate.filesystemWffcClassName=story15-nas-wffc \
  --set-json 'worker.candidate.allowedProvisioners=["csi.example.io"]' > "$rendered"
grep -q -- '--candidate-block-class=ontap-san' "$rendered"
grep -q -- '--candidate-scratch-class=ontap-san' "$rendered"
grep -q -- '--candidate-allowed-provisioners=csi.example.io' "$rendered"
grep -q -- '--candidate-block-wffc-class=story15-san-wffc' "$rendered"
grep -q -- '--candidate-filesystem-wffc-class=story15-nas-wffc' "$rendered"
grep -q -- '--candidate-scratch-bytes=42949672960' "$rendered"
grep -q -- '--worker-mode=appliance' "$rendered"
grep -q -- '--log-level=info' "$rendered"
grep -q -- '--builder-archive-sha256=' "$rendered"
grep -q -- '--trust-bundle=/var/run/bootc-trust/ca-bundle.crt' "$rendered"
grep -q -- 'secretName: install-trust' "$rendered"
if grep -q -- '--builder-image=' "$rendered"; then
  echo 'builder registry pull flag still rendered' >&2; exit 1
fi
for invalid in 'worker.candidate.enabled=invalid' 'worker.candidate.sourceDigest=deprecated' 'worker.candidate.scratchBytes=513' 'worker.candidate.scratchBytes=-1' 'worker.candidate.blockWffcClassName=Invalid_Class' 'worker.candidate.blockClassName=' 'worker.candidate.scratchClassName=Invalid_Class' 'worker.runtimeSHA256=short' 'worker.securityProfile=privileged' 'worker.resources.requests.unknown=1' 'worker.applianceImage=quay.io/example/appliance:latest' 'worker.builderArchiveSHA256=short' 'trustBundleSecretName='; do
  if helm template fixture "$chart" "${args[@]}" "${applianceargs[@]}" --set "$invalid" >/dev/null 2>&1; then
    echo "Invalid appliance value accepted: $invalid" >&2; exit 1
  fi
done

if helm template fixture "$chart" "${args[@]}" --set resetImage=example.test/reset:latest >/dev/null 2>&1; then exit 1; fi
helm template fixture "$chart" "${args[@]}" --set retryLimit=5 >/dev/null
helm template fixture "$chart" --namespace bootc-fixture "${args[@]}" --set logLevel=debug > "$rendered"
grep -q -- '--log-level=debug' "$rendered"
if grep -q -- '--log-level=info' "$rendered"; then echo 'debug render kept info' >&2; exit 1; fi
helm template fixture "$chart" --namespace bootc-fixture "${args[@]}" > "$rendered"
if grep -q 'selected-credentials' "$rendered"; then
  echo 'empty authorizedSourceSecrets still rendered tenant grants' >&2; exit 1
fi
helm template fixture "$chart" --namespace bootc-fixture "${args[@]}" \
  --set-json 'authorizedSourceSecrets=[{"namespace":"tenant","secretNames":["registry-auth"]}]' > "$rendered"
grep -q 'name: fixture-bootc-selected-credentials' "$rendered"
grep -q 'namespace: tenant' "$rendered"
grep -A6 'kind: RoleBinding' "$rendered" | grep -q 'name: fixture-bootc'
grep -A20 'kind: Role$' "$rendered" | grep -q 'registry-auth'
if helm template fixture "$chart" "${args[@]}" --set-json 'authorizedSourceSecrets=[{"namespace":"tenant","secretNames":[]}]' >/dev/null 2>&1; then
  echo 'empty secretNames accepted' >&2; exit 1
fi
