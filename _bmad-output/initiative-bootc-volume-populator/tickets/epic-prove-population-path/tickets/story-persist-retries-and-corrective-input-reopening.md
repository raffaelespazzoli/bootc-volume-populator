---
id: 6
type: story
title: "Persist retries and corrective-input reopening"
parent: epic-prove-population-path
covers: [R5, R6, R8, R9, R10]
after: [13]
hitl: false
risk: high
---

# Persist retries and corrective-input reopening

## Description

Consume Story 1.13's Pod/guest identity, writer-cessation and retained-attempt compatibility contract. Extend the shared request record and authorized observation path with AD-13/AD-14 attempt reservation, one writer, restart adoption, durable budget/timing, failed-preflight charging and fresh worker UIDs. Implement default three retries at 30 seconds, 2 minutes and 5 minutes, supported override semantics and atomic corrected-input reopening using story 3 fingerprints. Keep accepted inputs frozen; never reopen success or reset budget on metadata edits, remote tag movement, duplicate observations or key loss. Stop old writers and confirm prior provider-resource cleanup before a new attempt; use story 5 safe reset policy. Missing trusted evidence fails closed. Supply failure state and ownership to story 7.

## Requirements

Verify: Run unit/fake-clock checks and real-controller kind failure/restart scenarios proving exactly bounded attempts, persisted retry times, preflight budget consumption, single correction consumption, stale-result rejection and no overlapping writers. Deleting trusted state or replacing the key requires recovery; verified or succeeded output remains intact.

## References

- parent — _bmad-output/initiative-bootc-volume-populator/tickets/epic-prove-population-path/epic-prove-population-path.md


## Agent Record

### Identity and baseline

Codex primary agent with planning, implementation and four independent review lenses. Exact model identifier is not exposed. Starting Git revision: `baa78a53a65873289eae25a740b5bd8badeb63c5` on `master`. Changes remain uncommitted; no Git push.

### Work completed

Implemented durable retry reservations, persisted budgets/deadlines, classified failure handling and authorized corrective-input reopening across schema-1/2/3 request records. Default policy permits three retries after the initial attempt at 30 seconds, 2 minutes and 5 minutes. Previous writers must cease and owned temporary resources must be cleaned before a fresh attempt. Success remains immutable; missing trusted evidence requires recovery.

Added a restricted output-only reset worker with exact Pod identity, persisted authorization and positive cessation/removal gates. Block reset clears the full usable device; Filesystem reset removes only the canonical guarded partial output and synchronizes its directory. Conversion retains fresh scratch and worker identities without deleting library-owned prime/PV objects. Added controller/chart configuration, pinned image packaging, lifecycle tests and target acceptance harnesses.

Included the user-authorized existing environment-policy/cache/fixture changes and the console-isolation test repair. The latter mocks file access in `test_changed_or_unknown_size_never_builds`, preserving the invalid-size and no-build assertions. Baseline evidence is retained separately in `docs/story-1.6-baseline-evidence.json`.

### Decisions and deviations

- The user included the existing dirty working tree in this story and separately authorized the baseline test repair. This is a run-specific clean-start exception.
- Image publication was initially blocked by automatic approval review; the user explicitly authorized baseline and implementation image publication, including rebuilt artifacts after review fixes. Current controller digest: `sha256:d161d844e47bb7d5acf1f740092ad6e2eacef072138e094e32ad3c0e106e4674`; reset digest: `sha256:ef697cc7352b0cf75eafe1d1406773bd06a6b8cc96f4e7d2ff12bbec507e2ffe`. Both were anonymously verified.
- Existing pinned appliance/VM OS and verifier artifacts were reused. Verifier comparison differed only in embedded Git metadata. No new guest/appliance rebuild is claimed.
- Measured retained-kind-fixture admission exceeded original harness waits. Documented bounded wait overrides were added; retry delays and acceptance assertions were preserved. No retained infrastructure was deleted.
- Target Filesystem output is capacity-sized. Corrected probes compare trusted outputBytes and scan the entire unused tail rather than require artifact-length EOF. Partial test bytes are seeded externally only after real writer cessation.
- Full target acceptance is aggregated across explicitly identified successful cases; failed/interrupted suite exits remain recorded and are not relabeled as passes.

### Verification

All commands ran from the repository root with `hack/dev-env.sh` for pinned tooling/caches. The evidence index is `docs/story-1.6-implementation-evidence.json`; durable logs and snapshots are under `docs/story-1.6-verification/`.

Passed final local gates: `make test fmt-check vet lint generate-check build helm-check`, including changed behavior, fake clocks, stale identity/result rejection, reset safety, VM retry callback ordering, harness regression tests, formatting, race/static checks, generation consistency, builds and Helm default/override rendering.

Passed final kind gates: API, integration, full credential matrix, Helm install/upgrade/uninstall/reinstall and the complete retry suite. Final retry snapshots prove literal 30/120/300-second delays, four-attempt exhaustion, restart persistence, source and selected-credential correction, metadata non-correction, successful-result preservation and missing-state fail-closed behavior. Cleanup and exact Helm-value restoration were independently audited.

Passed actual target appliance retry/reset acceptance for Block/Filesystem × Immediate/WFFC, including same request/prime identities, full unused-tail readback, verified handoff, consumer boot/shutdown, restart after completed reset and interrupted-reset fail-closed recovery. Existing appliance and VM matrix regressions also passed four positive and two negative cases each. Final single-VM regression passed verified handoff, guest boot and shutdown. Original release restoration passed; exact Helm values, controller image/mode, installation ID and key/source Secret UIDs match baseline.

### Review findings and dispositions

Thorough review ran blind-hunter, edge-case-hunter, verification-gap and intent-alignment lenses. All actionable product findings were fixed; false positives and scope limitations are documented in the plan's Review Triage Log. Fixes include excluding unused default credentials from correction fingerprints, preserving fractional retry deadlines, cancellation-safe reset mutation, durable recovery for missing/replaced reset workers, reset indexing and deletion cleanup, and active-VMI writer exclusion.

The first target retry run exposed callback ordering: Populate rejected an already-bound deleting appliance writer before Complete could observe failure/cessation. The fix preserves exact identity/spec checks and has a full callback-order regression. Later harness fixes addressed Block device-path collision, Filesystem capacity/tail checks, stale prior-cycle status during correction, and permissible monotonic writersStoppedAt cleanup after success. All affected final gates were rerun successfully; original failed logs remain available.

### Risks, blockers and deferred scope

New same-prime target retry/reset proof covers appliance mode. Legacy VM retry lifecycle has component coverage with simulated preflight/admission plus actual conversion regression coverage; a second VM target reset matrix is not claimed. Installation key loss/replacement has unit/existing credential coverage; the target administrator key was not rotated. Generalized abandonment cleanup remains Story 1.7. Filesystem crash durability and operator-free KVM provisioning are not newly established. Story 1.13 remains in-review and is not accepted by these regression results.

### Completion notes

All required gates passed. The plan is built for human review, not accepted/done, and the sprint mirror is synchronized. Git HEAD remains the recorded starting revision. Changes remain uncommitted; no commit or push is authorized by this workflow.

### Final changed-file inventory

Includes authorized existing changes, implementation, tests, workflow snapshot and retained evidence. Exact files are listed in `docs/story-1.6-verification/changed-files.json`.
