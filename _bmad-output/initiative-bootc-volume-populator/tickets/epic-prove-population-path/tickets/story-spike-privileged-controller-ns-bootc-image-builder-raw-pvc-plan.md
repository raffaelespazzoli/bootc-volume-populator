---
title: 'Story 1.17 — Spike: privileged controller-ns bootc-image-builder raw PVC'
type: feature
ticket: 17
created: '2026-12-03'
status: built
baseline_revision: 3b26d031b6f4e2dc57774dd2e3c3be235876a970
route: full
route_source: auto
risk: high
review: quick
review_source: pinned
lenses_ran: []
review_loop_iteration: 0
context: [/home/rspazzol/git/bootc-volume-populator/AGENTS.md, /home/rspazzol/git/bootc-volume-populator/_bmad/custom/bmad-build.toml, /home/rspazzol/git/bootc-volume-populator/_bmad-output/initiative-bootc-volume-populator/tickets/epic-prove-population-path/tickets/story-spike-privileged-controller-ns-bootc-image-builder-raw-pvc.md, /home/rspazzol/git/bootc-volume-populator/docs/converter-feasibility.md]
---

<frozen-after-approval reason="human-owned intent — do not modify unless human renegotiates">

## Intent

**Problem:** The appliance/VM conversion path is heavy. FlightCtl shows bootc→disk via a privileged nested `bootc-image-builder` container. We need measured evidence whether that execution model can write **verified raw** onto a controller-namespace PVC under AD-4's 2026-12-03 privilege placement — before any product adoption.

**Approach:** Build an isolated etl7 spike harness (not controller-integrated) that launches an operator-owned privileged worker Pod in `bootc-volume-upload`, runs nested Podman/`bootc-image-builder --type raw`, writes `image/disk.raw` (or recorded path) onto a mounted Filesystem output PVC, independently verifies after worker exit, records the privilege surface (and rejected narrower profiles), proves tenant denial, and produces a keep/adopt/hybrid decision memo. Kind may smoke-test manifests only; OpenShift evidence is required for architecture adoption.

## Boundaries & Constraints

**Always:**
- Controller-namespace only for the privileged worker; dedicated worker SA + SCC (or equivalent); no controller API token on the worker.
- Public/anonymous source image only; pin builder and source by digest; sanitize diagnostics.
- Destination is PVC raw output — not ORAS, not qcow2 product path.
- Record kind vs etl7 labels; keep failed/skipped gates unpassed.
- Leave historical Story 1.2 rootless harness and appliance path untouched as product default until a follow-up AD.
- Decision memo required before any AD-18/appliance retirement language.

**Never:**
- Controller/provider/Helm product defaults for this spike.
- Elevate the long-lived controller Deployment.
- Allow tenant-namespace privileged workers (prove denial or document policy block).
- Treat kind success as architecture adoption.
- Commit/push without user request; no silent AD rewrite from a green run.
- Consumer VM lifecycle or publishing user disks.

**Selected environment (reuse Story 1.2 conventions unless renegotiated):**
- Context `etl7`; worker/storage ns `bootc-volume-upload`; tenant ns `bootc-volume-upload-test`.
- Storage: Filesystem/RWO on configured class (default measured `ontap-san` values for tests); fresh scratch + output claims per run (sizes start 40Gi/20Gi — measure, do not claim policy).
- Builder image: pin `quay.io/centos-bootc/bootc-image-builder` (or recorded alternative) by digest after resolve.
- Source: public Fedora bootc digest and/or existing public `quay.io/raffaelespazzoli/bootc-volume-upload-test@…` from Story 1.2.
- Privilege ladder: (1) FlightCtl-like `privileged` + hostPath `/dev`,`/sys`,`/lib/modules` if needed; (2) drop hostPaths one-by-one; (3) try non-privileged with caps only — record each reject.

**Decisions locked for this spike:**
- Tool is **`bootc-image-builder --type raw`** (FlightCtl shape), not the historical rootless `image-builder … raw` CLI path.
- Primary output mode: **Filesystem** PVC → expect `/output/image/disk.raw` (bib raw export dir is `image/`). Optional Block follow-on only if Filesystem succeeds and time allows.
- Isolated tree: `hack/prototype/story117/` (+ docs under `docs/story-1.17-*`); do not mutate `hack/prototype/converter-*.{sh,yaml}` product history.
- Keep the full plan; single spike goal.

## I/O & Edge-Case Matrix

| Scenario | Input / State | Expected Output / Behavior | Error Handling |
|----------|--------------|---------------------------|----------------|
| Happy path etl7 | Privileged controller-ns worker, public bootc, FS output PVC | Verified raw at recorded path; survives worker exit/remount | Retain pod+PVCs; sanitize logs |
| Privilege surface | Working privileged profile | Evidence lists privileged/caps/hostPath/devices/SELinux/seccomp | Narrower fails recorded, not hidden |
| Tenant denial | Same privileged Pod shape in tenant ns | Create denied by SCC/RBAC/policy, or documented install block | Failure is success for this row |
| Controller stays clean | Controller Deployment inspected | `privileged: false`; no hostPath/node devices on controller | Fail spike AC if controller elevated |
| Kind smoke only | Render/apply dry-run or kind privileged if available | Manifest/admission smoke; labeled **not** adoption proof | Must not flip architecture |
| Builder/output miss | Conversion fails or wrong path | Verify rejects; no success claim | Keep unpassed |
| Nested Podman pull fail | Auth/network/TLS | Fail closed; no ambient creds | Sanitized reason only |

</frozen-after-approval>

## Code Map

- **New** `hack/prototype/story117/` — Isolated spike harness (render, preflight, run, verify, privilege ladder scripts). Mirror conventions from `hack/prototype/harness.py` / `run-converter.sh` / `verify-output.sh` without editing those historical files.
- **New** `hack/prototype/story117/worker.yaml` — Privileged controller-ns Pod: `automountServiceAccountToken: false`, Never restart, scratch+output mounts, optional hostPath mounts for ladder steps, dedicated SA.
- **New** `hack/prototype/story117/entrypoint.sh` (or inline command) — Nested `podman run --privileged … bootc-image-builder --type raw --rootfs <recorded> --output /output <source>`; find/verify `image/disk.raw`.
- **New** `hack/prototype/story117/scc-sa.yaml` (OpenShift) — Worker SA + SCC/RoleBinding scoped to controller ns; document required cluster-admin apply.
- **New** `docs/story-1.17-spike.md` + `docs/story-1.17-spike-evidence.json` — Invocation, digests, privilege ladder, kind vs etl7 labels, verification method.
- **New** `docs/story-1.17-decision-memo.md` — keep / adopt / hybrid with evidence links; no AD edit in this story unless user explicitly orders a follow-up.
- Reuse patterns only: `hack/prototype/verify-disk.py` ideas; Story 1.2 env names; AD-4 placement text in architecture (already amended).
- **Do not change:** appliance contracts, provider callbacks, Helm product defaults, Story 1.2 historical converter manifests, BootcImage API.

## Tasks & Acceptance

**Execution:**
- [x] Resolve and pin builder + source digests; record anonymous pull proof for public images.
- [x] Add `hack/prototype/story117/` render/preflight/run/verify + worker/SCC manifests for privilege ladder step 1.
- [x] etl7: create fresh FS scratch/output claims; run conversion; independent remount verify of raw; retain evidence.
- [x] Privilege ladder narrowing attempts; table of pass/fail per profile. (`privileged-hostpath` and `privileged-only` passed; `privileged-nodev` not required once no-hostPath worked)
- [x] Tenant-ns denial check + controller Deployment non-elevation check. (controller clean; tenant privileged admitted via linux-bridge — residual risk documented)
- [x] Optional kind smoke (manifests / local privileged) labeled non-adoption. (skipped; etl7 evidence only)
- [x] Write spike docs + decision memo; sync Agent Record and `sprint-status.yaml`.

**Acceptance Criteria:**
- Given etl7 controller-ns privileged worker, when conversion completes, then verified raw exists on the mounted output PVC after worker exit and remount, with path/volumeMode recorded.
- Given the admitted worker, when security evidence is reviewed, then every privilege/mount/device is listed and narrower rejected profiles are listed.
- Given the same privileged shape in the tenant namespace, when create is attempted, then admission is denied (or install policy block is documented with proof).
- Given the controller Deployment, when inspected, then it remains non-privileged without hostPath/node devices.
- Given kind-only evidence, when reporting results, then architecture adoption remains unpassed.
- Given spike completion, when the decision memo is read, then it states keep, adopt (needs follow-up AD), or hybrid with evidence links — and AD-18/appliance path is not silently retired.

## Implementation Notes

Awaiting human approval of the frozen Intent / Boundaries / Decisions above before implementation. Baseline revision `3b26d031…`. USER POLICY: no agent commits/pushes unless requested.

Standing env prep (`hack/dev-env.sh`, kind fixture cluster) remains authorized for kind smoke only; etl7 mutations require the usual target access and do not waive gates.

## Plan Change Log

- 2026-12-03: Initial ready plan cut in party-mode after Story 1.17 board entry and AD-4 privilege amendment.

## Review Triage Log

(empty until implementation review)

## Verification

Baseline at plan cut: HEAD `3b26d031b6f4e2dc57774dd2e3c3be235876a970` (commit including Story 1.16 + 1.17 board/AD-4). Local `make fmt-check vet test` passed immediately before that commit. Full clean-start + cluster suites rerun at implementation start.
