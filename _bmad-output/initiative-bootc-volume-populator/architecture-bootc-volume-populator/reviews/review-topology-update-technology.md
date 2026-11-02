# Technology review — controller-namespace update — 2026-11-01

**Verdict: F1 is resolved as a design incompatibility. The updated topology and credential handoff fit the pinned library model; runtime proof and the previously identified implementation contracts remain outstanding.** No new blocking technology mismatch was found in this update.

## Checked against pinned source

Read the updated spine and technical design, then inspected `/tmp/architecture-lib-controller.go`, the previously retrieved v3.2.0 source. [Upstream versioned source](https://github.com/kubernetes-csi/lib-volume-populator/blob/v3.2.0/populator-machinery/controller.go).

- AD-2 now makes the library working namespace equal the controller namespace. Prime lookup, creation and deletion use that namespace (lines 723, 779, 998). Original requests are explicitly required to originate elsewhere, matching the ignore guard at lines 615–619. No library fork is needed merely to implement this placement.
- Provider mode waits for the prime to have a volume before `PopulateFn` (802–809); `PopulateCompleteFn` gates PV handoff (816–829). The PV claimRef is patched to the original PVC (927–958), and normal cleanup waits for prime `Lost` (965–967). The technical-design lifecycle accurately reflects this path.
- Callback failures return early (810–821), before `PopulateCleanupFn` (978–984). AD-4 correctly requires independent cleanup reconciliation for failed attempts. Original-PVC deletion can reach the library cleanup block through the deletion guard at 743; missing PVC or datasource can return earlier. Therefore provider-owned cleanup recovery must not rely solely on receiving the normal cleanup callback. This requirement is already recorded and must become implementation evidence.

## Secret handoff

The technical design correctly says that the worker pod, not the PVC, mounts Secrets. A local default Secret and local temporary copy are compatible with Kubernetes Secret volumes. Explicit user credentials are copied inward only after authorization; originals and configured defaults survive request cleanup. AD-4 requires worker termination, owned-copy deletion, retry isolation and recovery after API failure/restart. These close the topology gap without claiming namespace co-location proves security.

Kubernetes warns that workload creation rights in a namespace enable indirect access to its Secrets. The adopted tenant workload restriction and worker identity/token restrictions are therefore material, not optional. Current primary reference checked: [Kubernetes Secrets](https://kubernetes.io/docs/concepts/configuration/secret/). No mounting or isolation runtime test was performed.

## Remaining gates and evidence limits

- The selected converter still needs the previously required least-privilege, durable raw-output and VM-boot proof. This update does not resolve that gate.
- Request authorization, default eligibility, narrow Secret-read enforcement, attempt fencing, precise output evidence and status ownership remain explicit deferred contracts. Do not treat this review as implementation approval.
- No technology versions were changed. Reuse the dated version checks and compatibility caveats in [review-technology.md](review-technology.md); this review does not assert that any pin is currently latest or that the combined dependencies compile.

Disposition: accept the topology update and close the former F1 design conflict; retain target-cluster integration and security evidence gates.
