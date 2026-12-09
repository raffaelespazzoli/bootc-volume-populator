#!/usr/bin/env bash
set -euo pipefail
source test/integration/common.sh
run_id=${BOOTC_FIXTURE_RUN_ID:-$(python3 -c 'import uuid; print(uuid.uuid4().hex[:12])')}
[[ "$run_id" =~ ^[a-z0-9-]{1,32}$ ]]
claim="fixture-$run_id-output"
reader="fixture-$run_id-reader"
rejected="rejected-$run_id-output"
# Persist only generated DNS-safe names for the immediately following lifecycle run.
printf 'claim=%s\nreader=%s\nrejected=%s\n' "$claim" "$reader" "$rejected" > "$state_dir/run-identities.env"
# A reused override must not turn a fresh-population test into a retained-result test.
if kubectl -n "$tenant" get pvc "$claim" >/dev/null 2>&1; then echo 'Run identity already exists; choose a fresh run ID' >&2; exit 1; fi
deploy
./test/integration/api.sh
image=$(jq -r '.source.allowedImage' "$state_dir/values.json")
worker=$(jq -r '.worker.image' "$state_dir/values.json")
# Explicit tenant identity can request sources/claims only in its own namespace.
kubectl -n "$tenant" create serviceaccount tenant --dry-run=client -o yaml | kubectl apply -f -
kubectl -n "$tenant" create role tenant --verb=get,list,watch,create,update,patch --resource=persistentvolumeclaims,bootcimages.bootc-volume-populator.redhat-cop.com --dry-run=client -o yaml | kubectl apply -f -
kubectl -n "$tenant" create rolebinding tenant --role=tenant --serviceaccount="$tenant:tenant" --dry-run=client -o yaml | kubectl apply -f -
for resource in pods configmaps secrets persistentvolumeclaims; do
 for verb in create update patch delete; do
  if kubectl auth can-i "$verb" "$resource" -n "$system" --as="system:serviceaccount:$tenant:tenant"; then echo "Tenant can $verb protected $resource" >&2; exit 1; fi
 done
done
# Exercise API authorization, not just SubjectAccessReview. Sentinel contains no trusted state.
kubectl -n "$system" create configmap denial-sentinel --from-literal=sentinel=unchanged --dry-run=client -o yaml | kubectl apply -f -
function forbidden() {
 if "$@" >"$state_dir/denial-result.txt" 2>&1; then echo 'Protected mutation unexpectedly succeeded' >&2; exit 1; fi
 grep -Eq '\(Forbidden\)|is forbidden: User' "$state_dir/denial-result.txt" || { cat "$state_dir/denial-result.txt"; exit 1; }
}
actor="system:serviceaccount:$tenant:tenant"
forbidden kubectl --as="$actor" -n "$system" create configmap denied-create --from-literal=x=y
kubectl -n "$system" get configmap denial-sentinel -o json > "$state_dir/denial-sentinel.json"
forbidden kubectl --as="$actor" replace -f "$state_dir/denial-sentinel.json"
forbidden kubectl --as="$actor" -n "$system" patch configmap denial-sentinel --type=merge -p '{"data":{"sentinel":"changed"}}'
forbidden kubectl --as="$actor" -n "$system" delete configmap denial-sentinel
[[ "$(kubectl -n "$system" get configmap denial-sentinel -o jsonpath='{.data.sentinel}')" == unchanged ]]
for identity in "system:serviceaccount:$system:fixture-bootc-worker" "system:serviceaccount:$system:fixture-bootc"; do
 if kubectl auth can-i get secrets -n "$tenant" --as="$identity"; then echo 'Unexpected source-secret read permission' >&2; exit 1; fi
done
cat <<YAML | kubectl apply -f -
apiVersion: bootc-volume-populator.redhat-cop.com/v1alpha1
kind: BootcImage
metadata: {name: fixture, namespace: $tenant}
spec: {image: "$image"}
---
apiVersion: v1
kind: PersistentVolumeClaim
metadata:
  name: $claim
  namespace: $tenant
  annotations: {example.test/preserve: kept}
spec:
  storageClassName: bootc-fixture-csi
  accessModes: [ReadWriteOnce]
  resources: {requests: {storage: 1Gi}}
  dataSourceRef:
    apiGroup: bootc-volume-populator.redhat-cop.com
    kind: BootcImage
    name: fixture
YAML
# Reader supplies WaitForFirstConsumer node selection and later verifies exact persisted bytes.
# Recreate only this disposable reader on reruns; never patch defaulted immutable Pod fields.
kubectl -n "$tenant" delete pod $reader --ignore-not-found --wait=true --timeout=60s
cat <<YAML | kubectl create -f -
apiVersion: v1
kind: Pod
metadata: {name: $reader, namespace: $tenant}
spec:
  restartPolicy: Never
  automountServiceAccountToken: false
  securityContext:
    runAsNonRoot: true
    runAsUser: 65532
    runAsGroup: 65532
    seccompProfile: {type: RuntimeDefault}
  containers:
  - name: reader
    image: "$worker"
    args: [--verify-only, --output, /output/disk.raw]
    securityContext:
      allowPrivilegeEscalation: false
      readOnlyRootFilesystem: true
      capabilities: {drop: [ALL]}
    volumeMounts: [{name: output, mountPath: /output, readOnly: true}]
  volumes:
  - name: output
    persistentVolumeClaim: {claimName: $claim, readOnly: true}
YAML
wait_annotation $claim succeeded
kubectl -n "$tenant" wait --for=jsonpath='{.status.phase}'=Succeeded pod/$reader --timeout=180s
uid=$(kubectl -n "$tenant" get pvc $claim -o jsonpath='{.metadata.uid}')
pv=$(kubectl -n "$tenant" get pvc $claim -o jsonpath='{.spec.volumeName}')
[[ "$(kubectl get pv "$pv" -o jsonpath='{.spec.claimRef.uid}')" == "$uid" ]]
[[ "$(kubectl -n "$tenant" get pvc $claim -o json | jq -r '.metadata.annotations["example.test/preserve"]')" == kept ]]
kubectl -n "$system" wait --for=delete pod -l "bootc-volume-populator.redhat-cop.com/request-uid=$uid" --timeout=120s
# Remove/recreate the reader after writer deletion; this is persistence evidence.
kubectl -n "$tenant" get pod $reader -o json | jq 'del(.metadata.uid,.metadata.resourceVersion,.metadata.creationTimestamp,.metadata.managedFields,.status,.spec.nodeName)' > "$state_dir/reader.json"
kubectl -n "$tenant" delete pod $reader --wait=true --timeout=60s
kubectl create -f "$state_dir/reader.json"
kubectl -n "$tenant" wait --for=jsonpath='{.status.phase}'=Succeeded pod/$reader --timeout=180s
# User-forged projection cannot reset the trusted completed attempt.
kubectl -n "$tenant" annotate pvc $claim bootc-volume-populator.redhat-cop.com/phase=pending --overwrite
wait_annotation $claim succeeded
kubectl -n "$system" get configmaps -l "bootc-volume-populator.redhat-cop.com/request-uid=$uid" -o json | jq -e '[.items[].data["request.json"]|fromjson]|length==1 and .[0].cycle.attemptsStarted==1 and .[0].result.verified==true' >/dev/null
printf '%s\n' "$uid" > "$state_dir/original-uid"
printf '%s\n' "$pv" > "$state_dir/original-pv"
echo 'Simulated fixture handoff, persisted bytes and tenant denial verified.'

# A forged success on a stopped, unpopulated request must be repaired from trusted state.
node=$(kubectl -n "$tenant" get pod $reader -o jsonpath='{.spec.nodeName}')
cat <<YAML | kubectl apply -f -
apiVersion: bootc-volume-populator.redhat-cop.com/v1alpha1
kind: BootcImage
metadata: {name: invalid-fixture, namespace: $tenant}
spec: {image: "unqualified:v1"}
---
apiVersion: v1
kind: PersistentVolumeClaim
metadata:
  name: $rejected
  namespace: $tenant
  annotations:
    volume.kubernetes.io/selected-node: "$node"
spec:
  storageClassName: bootc-fixture-csi
  accessModes: [ReadWriteOnce]
  resources: {requests: {storage: 1Gi}}
  dataSourceRef:
    apiGroup: bootc-volume-populator.redhat-cop.com
    kind: BootcImage
    name: invalid-fixture
YAML
wait_annotation $rejected failed
kubectl -n "$tenant" annotate pvc $rejected bootc-volume-populator.redhat-cop.com/phase=succeeded --overwrite
wait_annotation $rejected failed
rejected_uid=$(kubectl -n "$tenant" get pvc $rejected -o jsonpath='{.metadata.uid}')
[[ -z "$(kubectl -n "$tenant" get pvc $rejected -o jsonpath='{.spec.volumeName}')" ]]
kubectl -n "$system" get configmaps -l "bootc-volume-populator.redhat-cop.com/request-uid=$rejected_uid" -o json | jq -e '[.items[].data["request.json"]|fromjson]|length==1 and .[0].phase=="failed" and .[0].result==null and .[0].cycle.attemptsStarted==1 and .[0].attempt.worker==null' >/dev/null
