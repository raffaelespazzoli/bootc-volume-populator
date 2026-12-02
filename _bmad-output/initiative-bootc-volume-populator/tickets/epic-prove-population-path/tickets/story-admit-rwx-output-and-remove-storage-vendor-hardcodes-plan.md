---
title: 'Story 1.15 — Admit RWX output and remove storage-vendor hardcodes'
type: feature
ticket: 15
created: '2026-12-01'
status: built
baseline_revision: e98370a9b6dc5ff561360ca313723bb7da875328
route: full
route_source: auto
risk: high
review: quick
review_source: pinned
lenses_ran: [quick]
review_loop_iteration: 0
context:
  - /home/rspazzol/git/bootc-volume-populator/AGENTS.md
  - /home/rspazzol/git/bootc-volume-populator/_bmad/custom/bmad-build.toml
  - /home/rspazzol/git/bootc-volume-populator/_bmad-output/initiative-bootc-volume-populator/tickets/epic-prove-population-path/tickets/story-admit-rwx-output-and-remove-storage-vendor-hardcodes.md
---

<frozen-after-approval reason="human-owned intent — do not modify unless human renegotiates">

## Intent

**Problem:** Product admission and PV checks still hardcode Trident (`csi.trident.netapp.io`), `ontap-*` class names, exact StorageClass parameter equality, and RWO-only output, so non-Trident backends and RWX Block output cannot be admitted even when the cluster is correctly configured.

**Approach:** Make admission and measured-PV checks configuration-driven (Immediate/WFFC output class names, scratch class name, optional provisioner allowlist; empty allowlist means any). Admit original+prime when they share a single access mode of RWO or RWX; keep request-owned scratch Block+RWO. Update architecture/contracts that still claim RWO/ontap-only product policy. Prove one configured RWX Block conversion through handoff and external boot on etl7; keep kind/etl7 values pointing at measured Trident classes for tests only—do not build a multi-class support matrix.

## Boundaries & Constraints

**Always:** Preserve library PVC-prime/PV handoff, credentials, attempt identity, verified completion, retry budgets, writer cessation, and deferred R2-3/R2-4 ownership rules. Scratch remains Block + ReadWriteOnce. Claim and prime must match each other on mode, class, size, and the single shared access mode. Reject mismatched claim/prime access modes, unsupported volume modes, and invalid sizes. Fixture kind path (`bootc-fixture-csi`, 1Gi Filesystem) and existing etl7 Block/Filesystem paths keep working when values name the current classes. Pin digests; no privileged controller containers; never expose credentials.

**Never:** Invent a multi-vendor support matrix or new storage backends beyond configured class names. Change consumer VM lifecycle, publish user disks, or reopen converter security gates. Delete or rewrite frozen successful request evidence. Depend on Trident parameter maps or provisioner literals in product paths. Broaden scratch to RWX. Treat kind success as etl7 proof.

## I/O & Edge-Case Matrix

| Scenario | Input / State | Expected Output / Behavior | Error Handling |
|----------|--------------|---------------------------|----------------|
| Configured non-Trident SC + matching claim/prime RWO | Candidate enabled; allowlist empty or includes provisioner; class names match Helm | Admission profile freezes configured classes; population proceeds | No error expected |
| Matching claim/prime RWX Block | Single access mode RWX on both; configured Block class | Admitted; one etl7 proof reaches verified handoff + external boot | No error expected |
| Claim/prime access mode mismatch | RWO vs RWX or unequal modes | Preflight fails closed | `UnsupportedConfiguration`; no writer |
| Wrong class / binding / volume mode / bad size | Misconfigured PVC or SC | Reject before writer | `UnsupportedConfiguration` or existing capacity reasons |
| etl7 values keep current ontap class names | Helm points at measured Trident classes | Existing Block/Filesystem paths still pass | No error expected |
| Product grep after change | Non-test Go/chart/schema (excluding stored historical JSON data in tests) | No `csi.trident.netapp.io`, `ontap-san`/`ontap-nas`, or Trident parameter-equality gates remain as product gates | Fail story if literals remain as gates |

</frozen-after-approval>

## Code Map

- `internal/storage/profile.go` — Hub: remove `parameters()`, Trident provisioner/equality gates, hardcoded Immediate `ontap-san`, RWO-only claim/prime checks, `ScratchClass=="ontap-san"` / `ScratchClassMatches` vendor checks. Extend `Options` with Immediate block class, scratch class name, optional provisioner allowlist (empty=any). Freeze configured names into `Profile`; admit shared RWO **or** RWX on claim+prime; scratch stays Block+RWO via caller.
- `internal/provider/provider.go` (`storageAllowed`, `scratchMatches`) — Fixture and candidate paths: allow RWO or RWX when claim/prime agree; scratch remains RWO.
- `internal/provider/storage.go` (`measuredPV`) — Drop hardwired `csi.trident.netapp.io`; keep claimRef/size/mode/mountOptions/nodeAffinity fail-closed checks; provisioner must satisfy allowlist policy when set.
- `internal/command/controller.go` — Remove appliance `storage==ontap-san` fatal and hardcoded scratch `Get("ontap-san")`; wire new flags into `storage.Options` / `ConfigureCandidateScratch`.
- `internal/state/vm.go` — Remove literal `ontap-san` product gate; validate legacy records against frozen profile/class fields so historical data may still contain old names without product literals.
- `charts/bootc-volume-populator/values.yaml`, `values.schema.json`, `templates/controller.yaml` — Add typed `worker.candidate.blockClassName`, `scratchClassName`, `allowedProvisioners` (lowerCamelCase); remove appliance `storageClassName: const ontap-san`; keep test-oriented default class **values** as non-gate defaults; wire flags.
- `internal/storage/profile_test.go`, `internal/provider/*_test.go`, `cmd/controller/main_test.go`, `test/helm/render.sh` — Flip RWX from pure-negative where admission now allows it; add mismatch/non-Trident positives; keep measured pins and kind hostpath cases.
- `test/prototype/story113/matrix.py` (or story15 if still the live appliance matrix) — One RWX Block etl7 case through observe → verify → consumer boot; do not expand to a full matrix.
- `_bmad-output/.../vm-contracts-v2.md` (+ brief echoes in sibling architecture docs that still claim RWO/ontap-only product policy) — Document config-driven classes and RWX-capable output; scratch remains RWO Block.
- Do **not** change: library handoff ownership, credential copy rules, MeasuredBuilder/MeasuredAppliance digest pins, kind `bootc-fixture-csi` fixture sizing, deferred R2-3/R2-4, consumer lifecycle.

## Tasks & Acceptance

**Execution:**
- [x] `internal/storage/profile.go` (+ tests) -- Replace vendor/RWO hardcodes with Options-driven class/allowlist policy; admit matching RWO or RWX on claim/prime; keep scratch policy Block+RWO at call sites -- Core admission contract.
- [x] `internal/provider/{provider,storage}.go` (+ tests) -- Align `storageAllowed`/`measuredPV`/`scratchMatches` with config-driven provisioner checks and RWX output -- Runtime enforcement must match Select.
- [x] `internal/command/controller.go` (+ `cmd/controller` tests) -- New flags; remove ontap-san startup/scratch lookup literals -- Controller must boot without vendor names.
- [x] `internal/state/vm.go` (+ tests) -- Remove ontap-san literal gate; preserve legacy decode against frozen fields -- Satisfies product grep without breaking old records.
- [x] `charts/bootc-volume-populator/{values.yaml,values.schema.json,templates/controller.yaml}` + `test/helm/render.sh` -- Typed values, schema, flag wiring; drop appliance const -- Operators configure classes; tests keep Trident **values**.
- [x] Architecture contracts (`vm-contracts-v2.md` and echoed RWO/ontap-only product claims) -- Update product policy text -- Docs must not contradict admission.
- [x] Unit/fake-client edge coverage for matrix rows -- Non-Trident allow, RWX allow, mismatch/mode/size reject -- Proves I/O matrix offline.
- [x] `test/prototype/story113` (or live appliance matrix) + Makefile target if needed -- One etl7 RWX Block handoff+boot proof with configured class -- Target acceptance; kind remains fixture-only.

**Acceptance Criteria:**
- Given configured non-Trident StorageClasses and matching claim/prime, when candidate admission runs, then unit/fake-client tests accept them and still reject access-mode mismatch, bad volume mode, and invalid size.
- Given Helm values naming the current etl7 classes, when existing Block/Filesystem paths run, then they still pass.
- Given one etl7 RWX Block PVC using the configured class, when population completes, then independent verification, original-PVC handoff, and external guest boot succeed.
- Given a product-code grep (non-test), when searching for `csi.trident.netapp.io`, `ontap-san`/`ontap-nas`, or Trident parameter-equality gates, then none remain as product gates.
- Given kind fixture values (`bootc-fixture-csi`), when local/cluster baseline suites run after the change, then they still pass on `bootc-story115-baseline`.

## Implementation Notes

2026-12-01: User approved and continued; kept full plan despite ~1748-token size. Frozen intent locked; status moved to in-progress for implementation.

Authorized baseline fix already in tree before this plan body: `test/prototype/test_vm_v2_observe.py` updated `schemaVersion` 2→3 and `result.vm`→`result.appliance` so offline observe tests match `story14/observe.py`.

Baseline gates (clean start `e98370a9b6dc5ff561360ca313723bb7da875328`; later re-verified on fresh kind `bootc-story115-baseline`):
- Local: `make fmt-check vet lint generate-check build test helm-check` → exit 0 (`/tmp/bootc-story115-baseline-clean-20261201T210651Z/local.log`)
- Cluster env: `BOOTC_FIXTURE_CLUSTER_NAME=bootc-story115-baseline`, `BOOTC_FIXTURE_STATE_DIR=$HOME/.local/state/bootc-volume-populator/story115-baseline`
- Cluster: `make test-api test-integration test-credentials test-retries test-cleanup test-diagnostics helm-test` → exit 0 (~35m; same evidence dir `cluster.log`)

2026-12-02: Implementation subagent completed uncommitted product/chart/test/doc changes. Final local gates exit 0 (`/tmp/bootc-story115-final-local.log`). Product grep clean outside values defaults. Kind final suites exit 0 after DNS search-domain fix (`credentials-after-dns.log`, `remaining.log`). Parent staged diff: `/tmp/bootc-story115-impl-20261202T023748Z.diff`.

Matrix audit (parent): offline rows covered by `TestAdmissionAcceptsConfiguredNonTridentAndRWX` / `TestAdmissionRejectsUnknownAndUndersizedInputs` (ran in local suite). Product-grep row covered. Kind fixture path covered by final kind suites.

2026-12-02: etl7 reachable; published controller `quay.io/raffaelespazzoli/bootc-volume-upload-worker@sha256:c3b0bf498038dd67cee886583548054531c6056d2a0bdbec75dc6ee19823593d`, Helm-upgraded `story14` with candidate `blockClassName`/`scratchClassName`/`allowedProvisioners`. Focused RWX Block proof passed: claim `story115-rwx-00f88260-block-rwx-immediate` (uid `30f5f56d-ba20-4c1d-b2a9-11ea20c7ecde`), accessModes RWX, phase succeeded, verified, external consumer boot, audit OK. Evidence `/tmp/bootc-story115-etl7-rwx-20261202T140207Z/`. Matrix audit cleared.

2026-12-02: Review patches applied — freeze `AllowedProvisioners` on `Profile`; measured checks use frozen list; volume-mode + provider fake-client coverage; sibling architecture echoes updated. Focused `go test ./internal/storage/ ./internal/provider/` exit 0 (`/tmp/bootc-story115-reverify-20261202.txt`). Post-patch local gates `make fmt-check vet lint generate-check build test helm-check` exit 0 (`/tmp/bootc-story115-final-postpatch-local.log`). Product grep clean. Diff rewritten `/tmp/bootc-story115-review-20261202T142101Z.diff`. Kind final suites on `bootc-story115-baseline` exit 0 (`/tmp/bootc-story115-final-postpatch-cluster.log`). HEAD remains `e98370a9b6dc5ff561360ca313723bb7da875328`; uncommitted.

## Plan Change Log

## Review Triage Log

- 2026-12-02 quick [Quick review Story 1.15](9ae64a90-0f0d-41b3-ae94-c1c48556f33b)
  - medium → patch — `Profile` omits frozen allowlist; `measuredPV`/`checkMeasuredStorage` re-read live `Candidate.AllowedProvisioners` — verified: contract/Design require freeze per attempt; live tighten can fail closed accepted work — patched: frozen on Select; ClaimsMatch/measured paths use Profile
  - medium → patch — same root cause as above (ClaimsMatch drops provisioner check without frozen field) — patched with allowlist freeze
  - medium → patch — `TestAdmissionRejectsUnknownAndUndersizedInputs` lacks volume-mode mismatch/unsupported case despite AC/matrix — code rejects; test evidence missing — patched: mismatch + unsupported mode cases added
  - medium → patch — provider fake-client suite still Trident/RWO-only after `storageAllowed`/`measuredPV` RWX/allowlist changes — AC asks unit/fake-client coverage — patched: `TestMeasuredAdmissionAcceptsNonTridentRWXAndRejectsAllowlist`
  - medium → patch — sibling docs (`architecture-bootc-volume-populator.md`, `technical-design-…`, `shared-contracts-v1.md`, `vm-worker-architecture.md` Story 1.4 echo) still say Block/RWO-only initial profile while `vm-contracts-v2.md` was updated — patched: config-driven RWO-or-RWX wording

## Design Notes

Mirror existing candidate naming: add `blockClassName` (Immediate Block output), `scratchClassName`, and `allowedProvisioners` (list; empty means any). Keep `filesystemClassName` / `*WffcClassName` / `scratchBytes`. `storageClassName` remains the fixture allowlist and chart field; appliance mode must not require the `ontap-san` schema const—scratch comes from `scratchClassName`. Defaults in `values.yaml` may still show measured Trident names for operator convenience; they are not code gates. Frozen `Profile` continues to store the concrete class names/UIDs used for the attempt so restarts do not re-read mutable Helm defaults as authority.

## Verification

**Commands:**
- `make fmt-check vet lint generate-check build test helm-check` -- exit 0; includes new storage/RWX unit cases
- `BOOTC_FIXTURE_CLUSTER_NAME=bootc-story115-baseline BOOTC_FIXTURE_STATE_DIR=$HOME/.local/state/bootc-volume-populator/story115-baseline make test-api test-integration test-credentials test-retries test-cleanup test-diagnostics helm-test` -- exit 0 on the story fixture
- `rg -n 'csi\\.trident\\.netapp\\.io|ontap-san|ontap-nas'` -- zero hits in product paths (`internal/`, `cmd/` except tests, chart templates/schema gates); test values/evidence may still name classes
- etl7: one configured RWX Block matrix/proof command (story113-style) -- verified handoff + external boot; record identities/evidence paths

**Manual checks (if no CLI):**
- Confirm architecture contract wording no longer states RWO-only / ontap-only as the product admission policy
