---
id: 17
type: story
title: "Spike: privileged controller-ns bootc-image-builder raw PVC"
parent: epic-prove-population-path
covers: [R4, R5, R7, R8, R12]
after: [16]
hitl: true
risk: high
---

# Spike: privileged controller-ns bootc-image-builder raw PVC

## Description

Bounded spike, not product adoption. Evaluate a FlightCtl-style execution model for our product boundary: an operator-owned worker Pod in the **controller namespace** runs nested privileged Podman/`bootc-image-builder` (or the pinned image-builder equivalent), converts an authorized public bootc image to **raw**, and writes/verifies that artifact on a mounted PVC prime (Filesystem and/or Block — record which). Destination is the PVC, not an ORAS registry upload.

This spike may use the elevated controller-namespace worker privilege scope adopted 2026-12-03 in AD-4 / AGENTS.md. It does **not** silently retire the current appliance/VM worker path or AD-18. Green kind evidence cannot substitute for OpenShift profile evidence. Production switch requires an explicit follow-up architecture decision after this spike's pass/fail record.

Out of scope: controller integration, Helm product defaults, credential matrices beyond anonymous/public, consumer VM lifecycle, publishing user disks, tenant-namespace privileged workloads.

## Requirements

Verify:

1. Worker runs only in the protected controller namespace on a dedicated worker SA/SCC (or equivalent); controller Deployment remains non-privileged; tenant-namespace attempt to create the same privileged shape is denied or documented as blocked by installation policy.
2. Documented invocation pulls/stages a public bootc image and runs conversion with **raw** output parameters (not FlightCtl's qcow2/ORAS path).
3. Verified raw bytes land on the mounted PVC prime and survive worker exit; record volumeMode, path/device mapping, and verification method.
4. Record the exact privilege surface used: privileged bit, capabilities, hostPath mounts (`/dev`, `/sys`, `/lib/modules`, etc.), devices, SELinux/seccomp, and any nested Podman requirements. Prefer the narrowest profile that works; list rejected narrower attempts.
5. Label results: kind vs OpenShift/Virtualization target. Kind success alone does not pass the spike for architecture adoption.
6. Produce a short decision memo: keep appliance path, adopt privileged nested-builder Pod path (with AD reopen), or hybrid — with evidence links. No silent AD rewrite from a green run.

## References

- parent — `_bmad-output/initiative-bootc-volume-populator/tickets/epic-prove-population-path/epic-prove-population-path.md`
- privilege rule — architecture AD-4 (2026-12-03 amendment); `AGENTS.md` Policy
- FlightCtl reference shape — nested privileged `bootc-image-builder` in imagebuilder-worker (adapt flags/output; do not copy ORAS referrer product behavior)
- prior elevation note — initiative Notes 2026-11-11 controller-ns worker elevation

## Notes

- Decision: 2026-12-08 — **CUT / promote as foundation.** User ordered **full adopt** of this execution model as the product conversion worker (operator namespace only). Spike remains non-integrated evidence; living AD + controller/Helm integration are separate follow-up stories (cut after these board edits). Memo's hybrid recommendation is superseded for product direction; etl7 feasibility evidence stands. Pre-existing cluster SCC sprawl (e.g. `linux-bridge`) is out of product scope per user.

## Agent Record

### Identity and baseline

Baseline revision: `3b26d031b6f4e2dc57774dd2e3c3be235876a970`. Plan approved 2026-12-03 and executed the same day.

### Implementation summary

Added isolated harness `hack/prototype/story117/`. On etl7, privileged controller-ns `bootc-image-builder --type raw` wrote verified 10Gi `image/disk.raw` to ontap-san Filesystem PVC. `privileged-only` (no hostPath) also passed. Controller stayed non-privileged. Tenant privileged create was admitted via `linux-bridge` SCC (residual risk). Decision memo: **hybrid** (later superseded for product direction by 2026-12-08 full adopt). Docs: `docs/story-1.17-spike.md`, `docs/story-1.17-spike-evidence.json`, `docs/story-1.17-decision-memo.md`. Uncommitted pending user review.

### Verification

etl7 success run `f10776de-…` + remount; narrowing run `abce4fac-…`. Kind not used as adoption proof.
