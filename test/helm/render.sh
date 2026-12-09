#!/usr/bin/env bash
set -euo pipefail
chart=charts/bootc-volume-populator
if helm template default "$chart" >/dev/null 2>&1; then
  echo 'default values unexpectedly bypassed administrator prerequisites' >&2; exit 1
fi
digest_a=$(printf 'a%.0s' {1..64})
digest_b=$(printf 'b%.0s' {1..64})
args=(
  --set installationId=11111111-1111-1111-1111-111111111111
  --set controller.image=example.test/controller@sha256:${digest_a}
  --set worker.image=example.test/converter@sha256:${digest_b}
  --set storageClassName=standard
  --set trustBundleSecretName=install-trust
)
helm lint "$chart" "${args[@]}"
helm template converter "$chart" --namespace bootc "${args[@]}" >/dev/null
if helm template converter "$chart" "${args[@]}" --set retryLimit=-1 >/dev/null 2>&1; then exit 1; fi
if helm template converter "$chart" "${args[@]}" --set logLevel=trace >/dev/null 2>&1; then echo 'invalid logLevel accepted' >&2; exit 1; fi
if helm template converter "$chart" "${args[@]}" --set worker.mode=appliance >/dev/null 2>&1; then
  echo 'retired worker.mode accepted' >&2; exit 1
fi
if helm template converter "$chart" "${args[@]}" --set resetImage=example.test/reset@sha256:${digest_a} >/dev/null 2>&1; then
  echo 'resetImage still accepted' >&2; exit 1
fi
# Tagged images are allowed; alwaysPull stays off by default.
helm template converter "$chart" "${args[@]}" \
  --set controller.image=example.test/bootc-volume-populator-controller:latest \
  --set worker.image=example.test/bootc-volume-populator-worker:latest >/dev/null
if helm template converter "$chart" "${args[@]}" --set controller.alwaysPull=maybe >/dev/null 2>&1; then
  echo 'invalid controller.alwaysPull accepted' >&2; exit 1
fi
if helm template converter "$chart" "${args[@]}" --set 'imagePullSecrets[0].name=pull' >/dev/null 2>&1; then
  echo 'imagePullSecrets still accepted' >&2; exit 1
fi
if helm template converter "$chart" "${args[@]}" --set fixture.image=x >/dev/null 2>&1; then
  echo 'legacy fixture.* values still accepted' >&2; exit 1
fi

rendered=$(mktemp)
trap 'rm -f "$rendered"' EXIT
# Converter may omit the install trust bundle and rely on system roots.
helm template converter "$chart" --namespace bootc "${args[@]}" --set-string trustBundleSecretName= > "$rendered"
if grep -q -- '--trust-bundle=' "$rendered"; then
  echo 'empty trust still rendered for converter' >&2; exit 1
fi
if grep -q 'secretName: install-trust' "$rendered"; then
  echo 'empty trust still mounted for converter' >&2; exit 1
fi
helm template converter "$chart" --namespace bootc "${args[@]}" > "$rendered"
if grep -q -- 'resources: \[virtualmachines\]' "$rendered"; then
  echo 'kubevirt RBAC still rendered' >&2; exit 1
fi
if grep -q 'imagePullSecrets:' "$rendered"; then
  echo 'imagePullSecrets still rendered' >&2; exit 1
fi
awk '/^kind: ServiceAccount/{sa=1} /^kind: /&&$2!="ServiceAccount"{sa=0} /^---/{sa=0} sa{print}' "$rendered" | grep -A12 'name: converter-bootc-worker' | grep -q 'openshift.io/required-scc: privileged'
grep -q -- '--worker-mode=converter' "$rendered"
grep -q -- '--worker-image=example.test/converter@sha256:' "$rendered"
grep -q -- '--worker-entrypoint-configmap=converter-bootc-converter-entrypoint' "$rendered"
grep -q -- '--worker-service-account=converter-bootc-worker' "$rendered"
python3 - "$rendered" <<'PY'
import sys, yaml
docs = list(yaml.safe_load_all(open(sys.argv[1])))
cm = next((d for d in docs if d and d.get("kind") == "ConfigMap" and d["metadata"]["name"].endswith("-converter-entrypoint")), None)
if cm is None or "entrypoint.sh" not in (cm.get("data") or {}):
    raise SystemExit("converter entrypoint ConfigMap missing")
if "image-builder" not in cm["data"]["entrypoint.sh"] and "SOURCE_IMAGE" not in cm["data"]["entrypoint.sh"]:
    raise SystemExit("entrypoint ConfigMap missing conversion script body")
print("converter entrypoint ConfigMap ok")
PY
grep -q -- "--reset-image=example.test/controller@sha256:${digest_a}" "$rendered"
grep -q -- '--trust-bundle=/var/run/bootc-trust/ca-bundle.crt' "$rendered"
grep -q 'secretName: install-trust' "$rendered"
if grep -q -- '--allowed-source-image=' "$rendered"; then
  echo 'empty allowedImage still rendered' >&2; exit 1
fi
if grep -q -- '--insecure-registry' "$rendered"; then
  echo 'insecureRegistry=false still rendered' >&2; exit 1
fi
if grep -q -- '--fixture-image=' "$rendered"; then
  echo 'retired fixture-image rendered' >&2; exit 1
fi
if grep -q -- '--source-pull-secret-name=' "$rendered"; then
  echo 'empty sourcePullSecretName still rendered' >&2; exit 1
fi
if grep -q -- '--worker-always-pull=' "$rendered"; then
  echo 'worker.alwaysPull=false still rendered' >&2; exit 1
fi
if grep -q 'imagePullPolicy: Always' "$rendered"; then
  echo 'controller.alwaysPull=false still rendered Always' >&2; exit 1
fi
if grep -Eq -- '--(appliance|vm-appliance|candidate-|builder-archive|verifier-image)=' "$rendered"; then
  echo 'retired appliance flags still rendered' >&2; exit 1
fi
if grep -q -- 'credential-revision-key\|revision-key\|bootc-key' "$rendered"; then
  echo 'credential revision key still rendered' >&2; exit 1
fi
# Chart default installationId is a fixed UUID; override still renders.
helm template converter "$chart" --namespace bootc \
  --set controller.image=example.test/controller@sha256:${digest_a} \
  --set worker.image=example.test/converter@sha256:${digest_b} \
  --set storageClassName=standard > "$rendered"
grep -q -- '--installation-id=00000000-0000-4000-8000-000000000001' "$rendered"

helm template converter "$chart" --namespace bootc "${args[@]}" \
  --set controller.alwaysPull=true \
  --set worker.alwaysPull=true > "$rendered"
grep -q 'imagePullPolicy: Always' "$rendered"
grep -q -- '--worker-always-pull=true' "$rendered"

# worker-resources-json must be plain object JSON after YAML decode (no surrounding quotes).
python3 - "$rendered" <<'PY'
import json, sys, yaml
docs = list(yaml.safe_load_all(open(sys.argv[1])))
dep = next(d for d in docs if d and d.get("kind") == "Deployment")
args = dep["spec"]["template"]["spec"]["containers"][0]["args"]
raw = next(a.split("=", 1)[1] for a in args if a.startswith("--worker-resources-json="))
parsed = json.loads(raw)
if not isinstance(parsed, dict) or "requests" not in parsed:
    raise SystemExit(f"worker-resources-json is not an object: {raw!r}")
ctrl = dep["spec"]["template"]["spec"]["containers"][0]["image"]
worker = next(a.split("=", 1)[1] for a in args if a.startswith("--worker-image="))
reset = next(a.split("=", 1)[1] for a in args if a.startswith("--reset-image="))
entrypoint = next(a.split("=", 1)[1] for a in args if a.startswith("--worker-entrypoint-configmap="))
if "controller@" not in ctrl or "converter@" not in worker:
    raise SystemExit(f"expected distinct controller/worker pins: {ctrl=} {worker=}")
if reset != ctrl:
    raise SystemExit(f"reset-image must equal controller.image: {reset=} {ctrl=}")
if entrypoint != "converter-bootc-converter-entrypoint":
    raise SystemExit(f"unexpected entrypoint configmap: {entrypoint=}")
sa = next(d for d in docs if d and d.get("kind") == "ServiceAccount" and d["metadata"]["name"].endswith("-worker"))
if sa.get("automountServiceAccountToken") is not False:
    raise SystemExit("worker SA must disable token automount")
print("converter chart wiring ok")
PY

# Chart default worker.image is the public image-builder-cli pin (no custom converter build).
helm template converter "$chart" --namespace bootc \
  --set installationId=11111111-1111-1111-1111-111111111111 \
  --set controller.image=example.test/controller@sha256:${digest_a} \
  --set storageClassName=standard > "$rendered"
grep -q -- '--worker-image=ghcr.io/osbuild/image-builder-cli@sha256:bbdd6df2ae3cf0146985d3d68f8236bf34c946ba838c3b5b4000d85d3d592e02' "$rendered"
grep -q -- '--worker-entrypoint-configmap=converter-bootc-converter-entrypoint' "$rendered"


helm template converter "$chart" --namespace bootc "${args[@]}" --set sourcePullSecretName=registry-default > "$rendered"
grep -q -- '--source-pull-secret-name=registry-default' "$rendered"

helm template converter "$chart" --namespace bootc "${args[@]}" --set logLevel=debug > "$rendered"
grep -q -- '--log-level=debug' "$rendered"
if helm template converter "$chart" --namespace bootc "${args[@]}" \
  --set-json 'authorizedSourceSecrets=[{"namespace":"tenant","secretNames":["registry-auth"]}]' >/dev/null 2>&1; then
  echo 'authorizedSourceSecrets still accepted' >&2; exit 1
fi
if helm template converter "$chart" --namespace bootc "${args[@]}" 2>/dev/null | grep -q 'selected-credentials'; then
  echo 'selected-credentials RBAC still rendered' >&2; exit 1
fi

# Kind/local simulated worker path uses the same chart with generic source constraints.
helm template kind "$chart" --namespace bootc-fixture-system "${args[@]}" \
  --set worker.mode=fixture \
  --set worker.image=localhost:5001/fixture@sha256:${digest_b} \
  --set source.allowedImage=localhost:5001/fixture:v1 \
  --set source.insecureRegistry=true \
  --set storageClassName=bootc-fixture-csi \
  --set-string trustBundleSecretName= > "$rendered"
grep -q -- '--worker-mode=fixture' "$rendered"
grep -q -- '--allowed-source-image=localhost:5001/fixture:v1' "$rendered"
grep -q -- '--insecure-registry=true' "$rendered"
if grep -q -- '--worker-entrypoint-configmap=' "$rendered"; then
  echo 'converter entrypoint flag rendered for fixture mode' >&2; exit 1
fi
if grep -q 'converter-entrypoint' "$rendered"; then
  echo 'converter entrypoint ConfigMap rendered for fixture mode' >&2; exit 1
fi
if grep -q -- '--fixture-image=' "$rendered"; then
  echo 'retired fixture-image rendered for kind values' >&2; exit 1
fi
echo 'kind-mode chart wiring ok'
