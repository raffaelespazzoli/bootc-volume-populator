#!/usr/bin/env bash
set -euo pipefail
source test/integration/common.sh
kubectl apply -f config/crd/bases/bootc-volume-populator.redhat-cop.com_bootcimages.yaml
kubectl wait --for=condition=Established crd/bootcimages.bootc-volume-populator.redhat-cop.com --timeout=60s
python3 - <<'PY' > "$state_dir/api-cases.json"
import json
cases=[{'image':'registry.example.test/fixture:v1'},{'image':''},{},{'image':4},{'image':'registry.example.test/fixture:v1','pullSecretRef':{}},{'image':'registry.example.test/fixture:v1','pullSecretRef':{'name':''}},{'image':'registry.example.test/fixture:v1','pullSecretRef':{'name':'UPPER'}}]
print(json.dumps(cases))
PY
for index in $(seq 0 6); do
 jq --argjson i "$index" --arg ns "$tenant" '{apiVersion:"bootc-volume-populator.redhat-cop.com/v1alpha1",kind:"BootcImage",metadata:{name:"api-case",namespace:$ns},spec:.[$i]}' "$state_dir/api-cases.json" > "$state_dir/api-case.json"
 if kubectl create --dry-run=server -f "$state_dir/api-case.json" >"$state_dir/api-result.txt" 2>&1; then
  [[ "$index" == 0 ]] || { echo "Invalid API case $index accepted" >&2; exit 1; }
 else
  [[ "$index" != 0 ]] || { cat "$state_dir/api-result.txt"; exit 1; }
 fi
done
