---
id: 15
type: story
title: "Admit RWX output and remove storage-vendor hardcodes"
parent: epic-prove-population-path
covers: [R3, R5, R11, R12]
after: [14]
hitl: true
risk: high
---

# Admit RWX output and remove storage-vendor hardcodes

## Description

After Story 1.14, make product admission and PV checks storage-agnostic: remove hardcoded Trident provisioner, ontap-* class names and exact StorageClass parameter equality from controller/provider/storage/chart product paths. Drive output and scratch class selection from typed Helm/controller configuration (Immediate and WFFC class names, scratch class name, optional provisioner allowlist empty meaning any). Admit original and prime PVCs that share a single access mode of ReadWriteOnce or ReadWriteMany; keep request-owned scratch Block and ReadWriteOnce. Update architecture/contracts that still claim RWO-only or ontap-only product policy. Do not build a multi-class support matrix; prove one configured RWX Block conversion through handoff and external boot on the existing target, and keep kind/etl7 values pointing at the measured Trident classes for tests only.

## Requirements

Verify: Unit and fake-client tests accept non-Trident StorageClasses and RWX when configured, and still reject mismatched claim/prime access modes, unsupported volume modes and invalid sizes. With Helm values set to the current etl7 classes, existing Block/Filesystem paths still pass. On etl7, one RWX Block request using the configured class completes conversion, independent verification, original-PVC handoff and external guest boot. Grep of product (non-test) code shows no remaining csi.trident.netapp.io, ontap-san/ontap-nas or Trident parameter equality gates.

## References

- parent — _bmad-output/initiative-bootc-volume-populator/tickets/epic-prove-population-path/epic-prove-population-path.md

## Agent Record

### Identity and baseline

Auto (Composer) via `/bmad-build story 1.15`. Canonical baseline Git revision: `e98370a9b6dc5ff561360ca313723bb7da875328` (clean-start gate). HEAD remains that revision; all implementation is uncommitted. User approved the full plan, authorized the baseline observe-fixture repair, authorized story-specific kind recreate (`bootc-story115-baseline`), and confirmed etl7/quay authentication for the RWX proof. No commits or pushes.

### Implementation summary

Replaced Trident/`ontap-*`/RWO-only product gates with configuration-driven admission: Helm/controller `blockClassName`, `scratchClassName`, and optional `allowedProvisioners` (empty = any). Claim+prime may share RWO or RWX; scratch stays Block/RWO. Frozen `Profile` now includes `AllowedProvisioners` so measured PV checks cannot drift with live Candidate options. Architecture/contract echoes updated to match. etl7 proved one RWX Block handoff + external consumer boot with controller `@sha256:c3b0bf498038dd67cee886583548054531c6056d2a0bdbec75dc6ee19823593d`.

### Changed, added and deleted files

Modified (relative to baseline): `internal/storage/profile.go`, `profile_test.go`; `internal/provider/{provider,storage}.go`, `storage_test.go`; `internal/command/controller.go`; `internal/state/vm.go`, `vm_test.go`; `cmd/controller/main_test.go`; `charts/bootc-volume-populator/{values.yaml,values.schema.json,templates/controller.yaml}`; `test/helm/render.sh`; `test/prototype/{story113/matrix.py,story15/matrix.py,story16/retries.py,test_vm_v2_observe.py}`; architecture docs `vm-contracts-v2.md`, `architecture-bootc-volume-populator.md`, `technical-design-bootc-volume-populator.md`, `shared-contracts-v1.md`, `vm-worker-architecture.md`; plan + sprint-status. No product files deleted. Added: none beyond plan/status records.

### Decisions and deviations

Kept measured Trident class **values** as non-gate defaults for kind/etl7 tests. Froze allowlist on `Profile` after quick-review finding (contract already required freeze). Used isolated kind `bootc-story115-baseline` and DNS resolv.conf fix for CoreDNS search-domain credential flakes. Focused etl7 RWX matrix case rather than a multi-class support matrix. Optional restore of prior etl7 Helm pins not performed in this run.

### Baseline and final verification

Baseline (clean tree at `e98370a9…`): local `make fmt-check vet lint generate-check build test helm-check` exit 0; kind suites exit 0 on `bootc-story115-baseline` — plan Implementation Notes / `/tmp/bootc-story115-baseline-clean-20261201T210651Z/`.

Final post-patch:
- Local exit 0 — `/tmp/bootc-story115-final-postpatch-local.log`
- Kind exit 0 — `/tmp/bootc-story115-final-postpatch-cluster.log` (`BOOTC_FIXTURE_CLUSTER_NAME=bootc-story115-baseline`)
- Product grep clean for Trident/ontap gates outside tests/values defaults
- etl7 RWX proof OK — claim `story115-rwx-00f88260-block-rwx-immediate` uid `30f5f56d-ba20-4c1d-b2a9-11ea20c7ecde`; evidence `/tmp/bootc-story115-etl7-rwx-20261202T140207Z/`

### Review findings and dispositions

Quick lens [9ae64a90…](9ae64a90-0f0d-41b3-ae94-c1c48556f33b): five medium findings all patched (allowlist freeze, volume-mode tests, provider fake-client RWX/non-Trident/allowlist cases, sibling doc echoes). No deferred review findings. No intent_gap/bad_plan loopback.

### Risks, blockers and deferred work

None blocking. Kind remains fixture-simulated; target RWX evidence is a single configured Block class proof, not a multi-vendor matrix. Prior deferred RWX note in `deferred-work.md` already marked SUPERSEDED by this story. etl7 release may still carry Story 1.15 controller digest until operator restores prior pins.

### Completion notes

Plan status `built`. Uncommitted; awaiting user review and commit. Sprint mirror updated for story 1.15 `built`.
