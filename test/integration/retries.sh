#!/usr/bin/env bash
set -euo pipefail
source test/integration/common.sh
run_id=${BOOTC_RETRY_RUN_ID:-$(python3 -c 'import uuid; print(uuid.uuid4().hex[:12])')}
[[ "$run_id" =~ ^[a-z0-9-]{1,32}$ ]]
name="retry-$run_id"
initial_wait=${BOOTC_FIXTURE_WAIT_SECONDS:-120}
retry_wait=${BOOTC_RETRY_WAIT_SECONDS:-900}
[[ "$initial_wait" =~ ^[0-9]+$ ]] && ((initial_wait >= 30 && initial_wait <= 1800))
[[ "$retry_wait" =~ ^[0-9]+$ ]] && ((retry_wait >= 30 && retry_wait <= 3600))
evidence="$state_dir/retries-$run_id"
mkdir "$evidence"
# Preserve deployed overrides independently of the dedicated fixture candidate.
helm get values "$release" -n "$system" -o json >"$evidence/original-values.json"
cp "$state_dir/values.json" "$evidence/fixture-values.json"
function finish_retry() {
 local code=$?
 if ! helm upgrade --install "$release" "$chart" -n "$system" -f "$evidence/original-values.json" --wait --timeout 180s >"$evidence/restore.log" 2>&1; then code=1; fi
 if ((code != 0)); then
  kubectl -n "$system" get pods,pvc,configmaps -o json >"$evidence/diagnostics.json" 2>&1 || true
  kubectl -n "$system" logs deployment/fixture-bootc --tail=100 >"$evidence/controller.log" 2>&1 || true
 fi
 exit "$code"
}
trap finish_retry EXIT
# Dedicated fixture installation: fail registry preflight with a positively transient TCP refusal.
python3 - "$evidence" <<'PY'
import json,sys
from pathlib import Path
p=Path(sys.argv[1]);v=json.loads((p/'fixture-values.json').read_text())
v['retryLimit']=3
host=v['source']['allowedImage'].split('/')[0].split(':')[0]
v['source']['allowedImage']=host+':5999/fixture:v1'
(p/'retry-values.json').write_text(json.dumps(v))
PY
helm upgrade --install "$release" "$chart" -n "$system" -f "$evidence/retry-values.json" --wait --timeout 180s
bad_image=$(jq -r '.source.allowedImage' "$evidence/retry-values.json")
node=$(kubectl get nodes -o jsonpath='{.items[0].metadata.name}')
cat <<YAML | kubectl create -f -
apiVersion: bootc-volume-populator.redhat-cop.com/v1alpha1
kind: BootcImage
metadata: {name: $name, namespace: $tenant}
spec: {image: "$bad_image"}
---
apiVersion: v1
kind: PersistentVolumeClaim
metadata:
  name: $name
  namespace: $tenant
  annotations: {volume.kubernetes.io/selected-node: "$node"}
spec:
  storageClassName: bootc-fixture-csi
  accessModes: [ReadWriteOnce]
  resources: {requests: {storage: 1Gi}}
  dataSourceRef: {apiGroup: bootc-volume-populator.redhat-cop.com, kind: BootcImage, name: $name}
YAML
uid=$(kubectl -n "$tenant" get pvc "$name" -o jsonpath='{.metadata.uid}')
function record() {
 kubectl -n "$system" get configmaps -l "bootc-volume-populator.redhat-cop.com/request-uid=$uid,bootc-volume-populator.redhat-cop.com/component=request-state" -o json | jq -er '.items | select(length==1) | .[0].data["request.json"] | fromjson'
}
deadline=$((SECONDS + initial_wait))
while ((SECONDS < deadline)); do
 if record >"$evidence/current.json" && jq -e '.cycle.nextRetryAt and .cycle.attemptsStarted==1' "$evidence/current.json" >/dev/null; then break; fi
 sleep 2
done
jq -e '.cycle.nextRetryAt and .cycle.attemptsStarted==1' "$evidence/current.json" >/dev/null
cp "$evidence/current.json" "$evidence/before-restart.json"
kubectl -n "$system" rollout restart deployment/fixture-bootc
kubectl -n "$system" rollout status deployment/fixture-bootc --timeout=180s
record >"$evidence/after-restart.json"
python3 - "$evidence" <<'PY'
import json,sys,datetime
from pathlib import Path
p=Path(sys.argv[1]);a=json.loads((p/'before-restart.json').read_text());b=json.loads((p/'after-restart.json').read_text())
assert a['request']==b['request']
# Binding may progress during restart; request and prime identity cannot change.
assert all(a['prime'][key]==b['prime'][key] for key in ('namespace','name','uid'))
if a['prime'].get('pv'):
    assert a['prime']['pv']==b['prime'].get('pv')
if b['attempt']['sequence']==1: assert b['cycle']['nextRetryAt']==a['cycle']['nextRetryAt']
else: assert b['attempt']['startedAt']>=a['cycle']['nextRetryAt']
PY
deadline=$((SECONDS + retry_wait))
while ((SECONDS < deadline)); do
 record >"$evidence/current.json"
 ordinal=$(jq -r '.attempt.sequence' "$evidence/current.json")
 cp "$evidence/current.json" "$evidence/attempt-$ordinal.json"
 if jq -e '.phase=="failed" and .reason=="RetryExhausted" and .cycle.attemptsStarted==4' "$evidence/current.json" >/dev/null; then break; fi
 sleep 5
done
jq -e '.phase=="failed" and .reason=="RetryExhausted" and .cycle.attemptsStarted==4 and (.attempt.worker==null)' "$evidence/current.json" >/dev/null
kubectl -n "$tenant" annotate bootcimage "$name" example.test/metadata-only=true
kubectl -n "$tenant" annotate pvc "$name" bootc-volume-populator.redhat-cop.com/phase=pending --overwrite
sleep 10
record >"$evidence/metadata-only.json"
jq -e '.cycle.number==1 and .cycle.attemptsStarted==4' "$evidence/metadata-only.json" >/dev/null
# Correcting the source is one atomic new cycle; changing allowed fixture configuration alone is not.
helm upgrade --install "$release" "$chart" -n "$system" -f "$evidence/fixture-values.json" --wait --timeout 180s
image=$(jq -r '.source.allowedImage' "$evidence/fixture-values.json")
kubectl -n "$tenant" patch bootcimage "$name" --type=merge -p "{\"spec\":{\"image\":\"$image\"}}"
# The prior terminal projection may remain visible until correction is observed.
# Judge failure only in the new cycle; never treat the old exhausted cycle as new failure.
deadline=$((SECONDS + initial_wait))
while ((SECONDS < deadline)); do
 record >"$evidence/corrected.json"
 if jq -e '.cycle.number==2 and .phase=="succeeded"' "$evidence/corrected.json" >/dev/null; then break; fi
 if jq -e '.cycle.number>=2 and .phase=="failed"' "$evidence/corrected.json" >/dev/null; then echo 'Corrected cycle failed' >&2; exit 1; fi
 sleep 2
done
jq -e '.cycle.number==2 and .cycle.attemptsStarted==1 and .attempt.sequence==5 and .result.verified==true' "$evidence/corrected.json" >/dev/null
kubectl -n "$tenant" annotate bootcimage "$name" example.test/duplicate-event=true --overwrite
sleep 6
record >"$evidence/final.json"
jq -e '.phase=="succeeded" and .attempt.sequence==5' "$evidence/final.json" >/dev/null
printf 'Real-controller retry/restart/exhaustion/correction evidence: %s\n' "$evidence"
# Missing protected state never authorizes fresh admission on a witnessed prime.
missing="$name-missing"
cat <<YAML | kubectl create -f -
apiVersion: bootc-volume-populator.redhat-cop.com/v1alpha1
kind: BootcImage
metadata: {name: $missing, namespace: $tenant}
spec: {image: "registry.invalid/unsupported:v1"}
---
apiVersion: v1
kind: PersistentVolumeClaim
metadata:
  name: $missing
  namespace: $tenant
  annotations: {volume.kubernetes.io/selected-node: "$node"}
spec:
  storageClassName: bootc-fixture-csi
  accessModes: [ReadWriteOnce]
  resources: {requests: {storage: 1Gi}}
  dataSourceRef: {apiGroup: bootc-volume-populator.redhat-cop.com, kind: BootcImage, name: $missing}
YAML
wait_annotation "$missing" failed
missing_uid=$(kubectl -n "$tenant" get pvc "$missing" -o jsonpath='{.metadata.uid}')
# Controller may bump the protected record between read and delete; retry only Conflict on the exact UID.
deleted=0
for _ in 1 2 3 4 5 6 7 8; do
  kubectl -n "$system" get configmaps -l "bootc-volume-populator.redhat-cop.com/request-uid=$missing_uid,bootc-volume-populator.redhat-cop.com/component=request-state" -o json | jq -e '.items|select(length==1)|.[0]' >"$evidence/missing-state-before.json"
  record_name=$(jq -r '.metadata.name' "$evidence/missing-state-before.json")
  jq '{apiVersion:"v1",kind:"DeleteOptions",preconditions:{uid:.metadata.uid,resourceVersion:.metadata.resourceVersion}}' "$evidence/missing-state-before.json" >"$evidence/missing-state-delete.json"
  if out=$(kubectl delete --raw "/api/v1/namespaces/$system/configmaps/$record_name" -f "$evidence/missing-state-delete.json" 2>&1); then
    deleted=1
    break
  fi
  printf '%s\n' "$out" >"$evidence/missing-state-delete.err"
  if ! grep -q 'Conflict\|the ResourceVersion in the precondition' "$evidence/missing-state-delete.err"; then
    cat "$evidence/missing-state-delete.err" >&2
    exit 1
  fi
  sleep 1
done
((deleted == 1))
kubectl -n "$tenant" annotate pvc "$missing" bootc-volume-populator.redhat-cop.com/phase=pending --overwrite
sleep 10
# The marker is retained and no replacement protected record or writer is allowed.
kubectl -n "$system" get configmaps -l "bootc-volume-populator.redhat-cop.com/request-uid=$missing_uid,bootc-volume-populator.redhat-cop.com/component=request-state" -o json | jq -e '.items|length==0' >/dev/null
kubectl -n "$system" get pods -l "bootc-volume-populator.redhat-cop.com/request-uid=$missing_uid" -o json | jq -e '.items|length==0' >/dev/null
kubectl -n "$system" get pvc -l "bootc-volume-populator.redhat-cop.com/request-uid=$missing_uid,bootc-volume-populator.redhat-cop.com/component=prime" -o json >"$evidence/missing-state-prime.json"
jq -e '.items|length==1 and .[0].metadata.annotations["bootc-volume-populator.redhat-cop.com/request-record-uid"]!=null' "$evidence/missing-state-prime.json" >/dev/null

# Reuse the private registry, resourceNames grants and secret helpers with fresh scoped resources.
BOOTC_CREDENTIAL_RETRY_ONLY=1 BOOTC_CREDENTIAL_RETRY_EVIDENCE="$evidence/selected-credential" python3 test/integration/credentials.py "$state_dir" "$system" "$tenant"
