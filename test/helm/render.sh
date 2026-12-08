#!/usr/bin/env bash
set -euo pipefail
chart=charts/bootc-volume-populator
if helm template default "$chart" >/dev/null 2>&1; then
  echo 'default values unexpectedly bypassed administrator prerequisites' >&2; exit 1
fi
digest_a=$(printf 'a%.0s' {1..64})
digest_b=$(printf 'b%.0s' {1..64})
args=(
  --set resetImage=example.test/controller@sha256:${digest_a}
  --set installationId=11111111-1111-1111-1111-111111111111
  --set credentialRevisionKeySecretName=fixture-key
  --set controller.image=example.test/controller@sha256:${digest_a}
  --set worker.image=example.test/converter@sha256:${digest_b}
  --set worker.mode=converter
  --set storageClassName=standard
  --set trustBundleSecretName=install-trust
)
helm lint "$chart" "${args[@]}"
helm template converter "$chart" --namespace bootc "${args[@]}" >/dev/null
if helm template converter "$chart" "${args[@]}" --set retryLimit=-1 >/dev/null 2>&1; then exit 1; fi
if helm template converter "$chart" "${args[@]}" --set logLevel=trace >/dev/null 2>&1; then echo 'invalid logLevel accepted' >&2; exit 1; fi
if helm template converter "$chart" "${args[@]}" --set worker.mode=vm >/dev/null 2>&1; then
  echo 'vm mode still accepted' >&2; exit 1
fi
if helm template converter "$chart" "${args[@]}" --set worker.mode=appliance >/dev/null 2>&1; then
  echo 'appliance mode still accepted' >&2; exit 1
fi
if helm template converter "$chart" "${args[@]}" --set worker.image=example.test/converter:latest >/dev/null 2>&1; then exit 1; fi
if helm template converter "$chart" "${args[@]}" --set-string trustBundleSecretName= >/dev/null 2>&1; then
  echo 'converter mode accepted empty trust bundle' >&2; exit 1
fi

rendered=$(mktemp)
trap 'rm -f "$rendered"' EXIT
helm template converter "$chart" --namespace bootc "${args[@]}" --set 'imagePullSecrets[0].name=worker-pull-auth' > "$rendered"
if grep -q -- 'resources: \[virtualmachines\]' "$rendered"; then
  echo 'kubevirt RBAC still rendered' >&2; exit 1
fi
awk '/^kind: ServiceAccount/{sa=1} /^kind: /&&$2!="ServiceAccount"{sa=0} /^---/{sa=0} sa{print}' "$rendered" | grep -A12 'name: converter-bootc-worker' | grep -q 'worker-pull-auth'
awk '/^kind: ServiceAccount/{sa=1} /^kind: /&&$2!="ServiceAccount"{sa=0} /^---/{sa=0} sa{print}' "$rendered" | grep -A12 'name: converter-bootc-worker' | grep -q 'openshift.io/required-scc: privileged'
grep -q -- '--worker-mode=converter' "$rendered"
grep -q -- '--worker-image=example.test/converter@sha256:' "$rendered"
grep -q -- '--worker-service-account=converter-bootc-worker' "$rendered"
grep -q -- '--trust-bundle=/var/run/bootc-trust/ca-bundle.crt' "$rendered"
grep -q 'secretName: install-trust' "$rendered"
if grep -q -- '--fixture-image=' "$rendered"; then
  echo 'fixture-image rendered for converter mode' >&2; exit 1
fi
if grep -q -- '--source-pull-secret-name=' "$rendered"; then
  echo 'empty sourcePullSecretName still rendered' >&2; exit 1
fi
if grep -Eq -- '--(appliance|vm-appliance|candidate-|builder-archive|verifier-image)=' "$rendered"; then
  echo 'retired appliance flags still rendered' >&2; exit 1
fi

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
if "controller@" not in ctrl or "converter@" not in worker:
    raise SystemExit(f"expected distinct controller/converter pins: {ctrl=} {worker=}")
sa = next(d for d in docs if d and d.get("kind") == "ServiceAccount" and d["metadata"]["name"].endswith("-worker"))
if sa.get("automountServiceAccountToken") is not False:
    raise SystemExit("worker SA must disable token automount")
print("converter chart wiring ok")
PY

helm template converter "$chart" --namespace bootc "${args[@]}" --set sourcePullSecretName=registry-default > "$rendered"
grep -q -- '--source-pull-secret-name=registry-default' "$rendered"

# Fixture mode (kind) still supported; trust may be omitted when insecure.
fixture_args=(
  --set resetImage=example.test/controller@sha256:${digest_a}
  --set installationId=11111111-1111-1111-1111-111111111111
  --set credentialRevisionKeySecretName=fixture-key
  --set controller.image=example.test/controller@sha256:${digest_a}
  --set worker.image=example.test/fixture@sha256:${digest_b}
  --set worker.mode=fixture
  --set fixture.image=registry.example.test/fixture:v1
  --set fixture.insecureRegistry=true
  --set storageClassName=standard
  --set-string trustBundleSecretName=
)
helm template fixture "$chart" --namespace bootc-fixture "${fixture_args[@]}" > "$rendered"
grep -q -- '--worker-mode=fixture' "$rendered"
grep -q -- '--fixture-image=registry.example.test/fixture:v1' "$rendered"
grep -q -- '--insecure-fixture-registry=true' "$rendered"
if grep -q -- '--worker-resources-json=' "$rendered"; then
  echo 'converter resources rendered for fixture mode' >&2; exit 1
fi
if grep -q -- '--trust-bundle=' "$rendered"; then
  echo 'trust bundle rendered for insecure fixture' >&2; exit 1
fi
if grep -q 'openshift.io/required-scc' "$rendered"; then
  echo 'privileged SCC annotation rendered for fixture worker SA' >&2; exit 1
fi
if helm template fixture "$chart" "${fixture_args[@]}" --set-string fixture.image= >/dev/null 2>&1; then
  echo 'fixture mode accepted an empty fixture image' >&2; exit 1
fi

helm template converter "$chart" --namespace bootc "${args[@]}" --set logLevel=debug > "$rendered"
grep -q -- '--log-level=debug' "$rendered"
helm template converter "$chart" --namespace bootc "${args[@]}" \
  --set-json 'authorizedSourceSecrets=[{"namespace":"tenant","secretNames":["registry-auth"]}]' > "$rendered"
grep -q 'name: converter-bootc-selected-credentials' "$rendered"
grep -q 'namespace: tenant' "$rendered"
