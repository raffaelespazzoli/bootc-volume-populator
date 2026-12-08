# Manual etl7 try — Story 1.17 (Block output)

Working shape: privileged worker, **no hostPath**, **`image-builder build … raw`** (migrated from deprecated `bootc-image-builder`) writes a raw image then **`dd`s it onto a Block PVC**.

Worker image: `ghcr.io/osbuild/image-builder-cli@sha256:bbdd6df2…` (amd64 manifest).

| Claim | volumeMode | StorageClass | Role |
| --- | --- | --- | --- |
| `story117-manual-try-output` | **Block** | `ontap-san` | boot disk bytes on the device |
| `story117-manual-try-scratch` | Filesystem | `ontap-san` | bib intermediate / tmp (Filesystem mode on the same class is fine for scratch) |

Output must stay **Block**. Scratch may be Filesystem on the same class when only one StorageClass is available.

## Apply builder

```bash
# needs cluster-admin (or equivalent) for SCC
kubectl --context etl7 apply -f hack/prototype/story117/manual/all.yaml

kubectl --context etl7 -n bootc-volume-upload get pvc,pod -l bootc-volume-populator.redhat-cop.com/story117-run=manual-try
kubectl --context etl7 -n bootc-volume-upload logs -f pod/story117-manual-try
```

Success log ends with `stage=verifying succeeded` / `gpt_ok`.

## Optional Block verify

```bash
kubectl --context etl7 -n bootc-volume-upload delete pod story117-manual-try --wait=true
kubectl --context etl7 apply -f hack/prototype/story117/manual/verify.yaml
kubectl --context etl7 -n bootc-volume-upload logs -f pod/story117-manual-try-verify
```

## Boot VM from the Block PVC

No `disk.img` rename — KubeVirt attaches the Block claim as the disk.

```bash
kubectl --context etl7 -n bootc-volume-upload delete pod story117-manual-try story117-manual-try-verify --wait=true --ignore-not-found
kubectl --context etl7 apply -f hack/prototype/story117/manual/vm.yaml
kubectl --context etl7 -n bootc-volume-upload get vm,vmi -l bootc-volume-populator.redhat-cop.com/story117-run=manual-try
virtctl --context etl7 -n bootc-volume-upload console story117-manual-try-boot
```

## Cleanup

```bash
kubectl --context etl7 -n bootc-volume-upload delete vm story117-manual-try-boot --wait=false --ignore-not-found
kubectl --context etl7 -n bootc-volume-upload delete pod,pvc,cm,sa -l bootc-volume-populator.redhat-cop.com/story117-run=manual-try --wait=false
kubectl --context etl7 delete scc story117-manual-try
```

Pins: `image-builder-cli` amd64 `@sha256:bbdd6df2…`, Fedora bootc amd64 `@sha256:3b80fff7…`.

If you already applied the old bib manifests, delete the previous run label first (pod/pvc/cm/sa/scc) so the new ConfigMap and image are used.
