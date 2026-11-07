#!/usr/bin/env bash
set -euo pipefail
source test/integration/common.sh
./test/integration/run.sh
source "$state_dir/run-identities.env"
uid=$(cat "$state_dir/original-uid")
pv=$(cat "$state_dir/original-pv")
record_before=$(kubectl -n "$system" get cm -l "bootc-volume-populator.redhat-cop.com/request-uid=$uid" -o json | jq -r '.items[0].metadata.uid')
key_before=$(kubectl -n "$system" get secret bootc-revision-key -o jsonpath='{.metadata.uid}')
deploy
helm uninstall "$release" --namespace "$system" --wait --timeout 120s
[[ "$(kubectl -n "$tenant" get pvc "$claim" -o jsonpath='{.metadata.uid}')" == "$uid" ]]
[[ "$(kubectl get pv "$pv" -o jsonpath='{.spec.claimRef.uid}')" == "$uid" ]]
[[ "$(kubectl -n "$system" get secret bootc-revision-key -o jsonpath='{.metadata.uid}')" == "$key_before" ]]
kubectl get crd bootcimages.bootc-volume-populator.redhat-cop.com >/dev/null
kubectl -n "$tenant" annotate pvc "$claim" bootc-volume-populator.redhat-cop.com/phase=pending --overwrite
deploy
wait_annotation "$claim" succeeded
[[ "$(kubectl -n "$system" get cm -l "bootc-volume-populator.redhat-cop.com/request-uid=$uid" -o json | jq -r '.items[0].metadata.uid')" == "$record_before" ]]
[[ "$(kubectl -n "$system" get pods -l "bootc-volume-populator.redhat-cop.com/request-uid=$uid" -o json | jq '.items|length')" == 0 ]]
kubectl -n "$tenant" delete pod "$reader" --wait=true --timeout=60s
kubectl create -f "$state_dir/reader.json"
kubectl -n "$tenant" wait --for=jsonpath='{.status.phase}'=Succeeded pod/"$reader" --timeout=180s
kubectl -n "$system" get cm -l "bootc-volume-populator.redhat-cop.com/request-uid=$uid" -o json | jq -e '[.items[].data["request.json"]|fromjson]|length==1 and .[0].phase=="succeeded" and .[0].cycle.attemptsStarted==1' >/dev/null
echo 'Baseline Helm upgrade, uninstall retention and reinstall verified.'
