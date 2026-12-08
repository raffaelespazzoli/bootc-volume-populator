# Story 1.17 spike — privileged controller-ns bootc-image-builder → raw PVC

Bounded experiment (2026-12-03). Not product adoption. Harness: `hack/prototype/story117/`.

## Result summary

| Gate | Result |
| --- | --- |
| etl7 controller-ns conversion to raw on Filesystem PVC | **Passed** (`privileged-hostpath`) |
| Independent remount verify after writer exit | **Passed** (same worker SA/SCC, read-only; restricted MCS cannot read) |
| Controller Deployment non-elevated | **Passed** (`privileged: null`, no hostPath) |
| Tenant-ns privileged denial | **Failed / residual risk** — etl7 admitted `privileged: true` under `openshift.io/scc: linux-bridge` in tenant ns |
| Kind as adoption proof | Not claimed |
| Privilege narrowing (`privileged-only`, no hostPath) | **Passed** (run `abce4fac-9aba-42b8-90aa-ed75071cb25d`) |

Successful run: `f10776de-eef8-44bf-8a0f-0f25e33a5a37`, worker `story117-f10776de`, raw **10737418240** bytes at `/output/image/disk.raw` on `ontap-san` Filesystem RWO.

## Invocation (working)

```text
podman pull --arch amd64 <amd64-manifest-digest-ref>
bootc-image-builder --type raw --rootfs ext4 --output /output <same-ref>
```

Pins used:

- builder: `quay.io/centos-bootc/bootc-image-builder@sha256:a829b782ecee4764edcac472d5672a76f20002143618fcfbd17dc1cc7319e642`
- source: `quay.io/fedora/fedora-bootc@sha256:3b80fff7ae609cc4c0ea6a1c728e32003a72719d1e0441637894a46ce840b0fe` (amd64 **manifest** digest)

## Privilege surface (working profile)

- Dedicated SCC/SA in `bootc-volume-upload`; worker `automountServiceAccountToken: false`
- `privileged: true`
- `privileged-hostpath` worked with hostPath `/dev`, `/sys`, `/lib/modules`
- **`privileged-only` also worked with no hostPath** — prefer this measured profile
- emptyDir: `/store`, `/rpmmd`, `/var/lib/containers` (required — bib `chcon root_t` fails on ontap-san PVC)
- PVC: `/output` (raw), `/scratch` (tmp)

## Lessons

1. Do not put bib `/store` on CSI PVC if `chcon` is required.
2. Pin the platform manifest digest, not the multi-arch index.
3. Remount verification must share SELinux/SCC context with the writer on this storage, or use an equivalent elevated read path.
4. Tenant privilege isolation is **not** automatic on etl7 while `linux-bridge` (or similar) can admit privileged pods.

Evidence JSON: [story-1.17-spike-evidence.json](story-1.17-spike-evidence.json). Decision memo: [story-1.17-decision-memo.md](story-1.17-decision-memo.md).
