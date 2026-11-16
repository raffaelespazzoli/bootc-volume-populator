---
id: 7
type: story
title: "Reconcile abandoned resources and retained storage safely"
parent: epic-prove-population-path
covers: [R5, R6, R8, R9, R10]
after: [6]
hitl: true
risk: high
---

# Reconcile abandoned resources and retained storage safely

## Description

Complete independent cleanup reconciliation for success, failure, request deletion and restart, including API-error retries for owned workers, credential copies and scratch. Extend story 6 cleanup guards without competing with unchanged library prime/PV/finalizer ownership. Preserve completed output, original/default/key Secrets and trusted state until original deletion and all obligations are confirmed. Validate installation/request/attempt ownership, reject stale cleanup and expose retained failed-prime/finalizer manual recovery; ambiguous ownership requires intervention. Document and exercise the safe operator procedure with human review.

## Requirements

Verify: Run kind failure/deletion/restart tests with injected deletion errors and stale identities: owned temporary resources are eventually removed, retries cannot race an old writer, protected inputs and completed output survive, and retained library storage is diagnosed without provider deletion. Follow the documented operator recovery procedure and confirm state removal only after cleanup obligations resolve.

## References

- parent — _bmad-output/initiative-bootc-volume-populator/tickets/epic-prove-population-path/epic-prove-population-path.md

## Agent Record

### Identity and baseline

Codex; exact model deployment identifier unavailable. User approved implementation and thorough review on 2026-11-15. Starting and final HEAD: `43d3a2504a1c90fb04d1414c826b04bbbe9dc1b4`; recorded clean-start status was empty. The sibling plan remains authoritative. Built is separate from human acceptance.

### Work completed

Implemented independent bounded cleanup diagnostics, library-obligation observation and conditional request-record retirement. Persist stop intent and positive writer cessation before removing owned workers, temporary credentials or scratch. Validate installation/request/attempt and exact resource identities; preserve replacements, accepted results and completed disks. Retain state while the original UID or library storage/finalizer obligations remain. Datasource deletion alone preserves frozen admitted work.

Added fixture writer retention, VM launcher retention through durable cessation, restart-safe VM rediscovery and FIFO observer scheduling to prevent startup-record starvation. Documented and exercised exact-identity operator recovery. Added real-controller kind and live etl7 cleanup harnesses, protected-Secret assertions and independent disk readbacks. Added an explicit fixture cluster-name override for a separate fresh validation cluster while preserving the existing fixture and registry.

### Changed and added files

Final inventory relative to the repository root (no deleted files):

- `Makefile`
- `_bmad-output/initiative-bootc-volume-populator/architecture-bootc-volume-populator/appliance-contracts-v3.md`
- `_bmad-output/initiative-bootc-volume-populator/architecture-bootc-volume-populator/shared-contracts-v1.md`
- `_bmad-output/initiative-bootc-volume-populator/architecture-bootc-volume-populator/vm-contracts-v2.md`
- `_bmad-output/initiative-bootc-volume-populator/sprint-status.yaml`
- `_bmad-output/initiative-bootc-volume-populator/tickets/epic-prove-population-path/tickets/story-reconcile-abandoned-resources-and-retained-storage-safely-plan.md`
- `_bmad-output/initiative-bootc-volume-populator/tickets/epic-prove-population-path/tickets/story-reconcile-abandoned-resources-and-retained-storage-safely.md`
- `docs/cleanup-recovery.md`
- `docs/story-1.7-baseline/cluster.log`
- `docs/story-1.7-baseline/evidence.json`
- `docs/story-1.7-baseline/images.log`
- `docs/story-1.7-baseline/local.log`
- `docs/story-1.7-baseline/remaining.log`
- `docs/story-1.7-final/api-current.log`
- `docs/story-1.7-final/api-reviewed.log`
- `docs/story-1.7-final/api-vm-reviewed.log`
- `docs/story-1.7-final/artifacts.json`
- `docs/story-1.7-final/cleanup-current.log`
- `docs/story-1.7-final/cleanup-final.log`
- `docs/story-1.7-final/cleanup-retry.log`
- `docs/story-1.7-final/cleanup-reviewed.log`
- `docs/story-1.7-final/cleanup-vm-final.log`
- `docs/story-1.7-final/conditional-delete-reproduction.json`
- `docs/story-1.7-final/credentials-reviewed.log`
- `docs/story-1.7-final/credentials-vm-final.log`
- `docs/story-1.7-final/evidence.json`
- `docs/story-1.7-final/fresh-api.log`
- `docs/story-1.7-final/fresh-cleanup.log`
- `docs/story-1.7-final/fresh-credentials.log`
- `docs/story-1.7-final/fresh-fixture-ready.log`
- `docs/story-1.7-final/fresh-fixture-setup.log`
- `docs/story-1.7-final/fresh-fixture.json`
- `docs/story-1.7-final/fresh-helm.log`
- `docs/story-1.7-final/fresh-integration.log`
- `docs/story-1.7-final/fresh-kind-conditional-delete-outcomes.json`
- `docs/story-1.7-final/fresh-kind-protected-secret-mismatches.json`
- `docs/story-1.7-final/fresh-kind-remaining-volumes.json`
- `docs/story-1.7-final/fresh-kind-result.json`
- `docs/story-1.7-final/fresh-restoration.json`
- `docs/story-1.7-final/fresh-resume.sh`
- `docs/story-1.7-final/fresh-retries-final.log`
- `docs/story-1.7-final/fresh-retries.log`
- `docs/story-1.7-final/fresh-retry-checkpoints.json`
- `docs/story-1.7-final/fresh-setup.sh`
- `docs/story-1.7-final/images-current.log`
- `docs/story-1.7-final/images-fairness.log`
- `docs/story-1.7-final/images-reviewed.log`
- `docs/story-1.7-final/images-vm-final.log`
- `docs/story-1.7-final/images-vm-reviewed.log`
- `docs/story-1.7-final/integration-reviewed.log`
- `docs/story-1.7-final/integration-vm-final.log`
- `docs/story-1.7-final/kind-checkpoints.json`
- `docs/story-1.7-final/kind-conditional-delete-outcomes.json`
- `docs/story-1.7-final/kind-remaining-volumes.json`
- `docs/story-1.7-final/kind-result.json`
- `docs/story-1.7-final/live-vm-retention-observation.json`
- `docs/story-1.7-final/local-current.log`
- `docs/story-1.7-final/local-denial-final.log`
- `docs/story-1.7-final/local-fairness.log`
- `docs/story-1.7-final/local-final.log`
- `docs/story-1.7-final/local-fixture-final.log`
- `docs/story-1.7-final/local-harness-final.log`
- `docs/story-1.7-final/local-retry-harness-final.log`
- `docs/story-1.7-final/local-retry-harness-host-final.log`
- `docs/story-1.7-final/local-reviewed.log`
- `docs/story-1.7-final/local-secret-final.log`
- `docs/story-1.7-final/local-vm-final.log`
- `docs/story-1.7-final/local-vm-reviewed.log`
- `docs/story-1.7-final/local.log`
- `docs/story-1.7-final/platform-secret-rotation-metadata.json`
- `docs/story-1.7-final/queue-fairness-live.json`
- `docs/story-1.7-final/retry-assertion-review.json`
- `docs/story-1.7-final/target-case-evidence.json`
- `docs/story-1.7-final/target-cleanup-final.log`
- `docs/story-1.7-final/target-cleanup-live.log`
- `docs/story-1.7-final/target-cleanup-reviewed.log`
- `docs/story-1.7-final/target-live-a-restoration.json`
- `docs/story-1.7-final/target-original-release.json`
- `docs/story-1.7-final/target-protected-secret-inventory.json`
- `docs/story-1.7-final/target-protected-secret-mismatches.json`
- `docs/story-1.7-final/target-restoration.json`
- `docs/story-1.7-final/target-result.json`
- `docs/story-1.7-implementation/evidence.json`
- `docs/story-1.7-implementation/images-current.log`
- `docs/story-1.7-implementation/images.log`
- `docs/story-1.7-implementation/kind-interrupted.log`
- `docs/story-1.7-implementation/kind-reviewed-superseded.log`
- `docs/story-1.7-implementation/matrix-audit.log`
- `docs/story-1.7-implementation/story17-stale-snapshot-green.log`
- `docs/story-1.7-implementation/story17-stale-snapshot-red.log`
- `docs/story-1.7-implementation/story17-unit-eighth.log`
- `docs/story-1.7-implementation/story17-unit-eleventh.log`
- `docs/story-1.7-implementation/story17-unit-fifth.log`
- `docs/story-1.7-implementation/story17-unit-fourth.log`
- `docs/story-1.7-implementation/story17-unit-initial.log`
- `docs/story-1.7-implementation/story17-unit-ninth.log`
- `docs/story-1.7-implementation/story17-unit-second.log`
- `docs/story-1.7-implementation/story17-unit-seventh.log`
- `docs/story-1.7-implementation/story17-unit-sixth.log`
- `docs/story-1.7-implementation/story17-unit-tenth.log`
- `docs/story-1.7-implementation/story17-unit-third.log`
- `hack/dev-env.sh`
- `hack/kind/setup-storage.sh`
- `hack/kind/setup.sh`
- `internal/provider/cleanup.go`
- `internal/provider/cleanup_test.go`
- `internal/provider/credentials_test.go`
- `internal/provider/observer.go`
- `internal/provider/observer_test.go`
- `internal/provider/provider.go`
- `internal/provider/provider_test.go`
- `internal/provider/recovery.go`
- `internal/provider/retry_test.go`
- `internal/provider/review_test.go`
- `internal/provider/vm.go`
- `internal/provider/vm_stop_retention_test.go`
- `internal/state/cleanup.go`
- `internal/state/cleanup_test.go`
- `internal/state/record.go`
- `internal/state/retry.go`
- `internal/state/store.go`
- `internal/worker/pod.go`
- `test/cleanup_helpers.py`
- `test/integration/cleanup.py`
- `test/integration/cleanup.sh`
- `test/integration/common.sh`
- `test/integration/retries.sh`
- `test/prototype/story17/cleanup.py`
- `test/prototype/test_cleanup_helpers.py`

### Decisions and deviations

Preserve AD-14–16, exact identity, positive cessation and library ownership. Missing, replaced or never-started writers without positive evidence remain recovery-required; never infer cessation from absence. Cleanup diagnostics cannot alter accepted population outcomes. Provider cleanup never deletes library-owned primes, PVs or finalizers.

Live testing exposed VM launcher disappearance before cessation could be persisted. Retention now protects the exact validated launcher before Halted, and only the provider finalizer is released after durable positive proof. Pending stops rediscover validated runtime identity across transient failures and restart. FIFO scheduling fixes observed startup-record starvation without changing retry limits or backoff.

Harness corrections include object API versions, robust restoration through independent cleanup errors, exact conditional deletion with bounded retries for the observed injected admission denial, storage-free replacement probes and assertion of zero linked PV objects. etl7 restoration uses the captured deployed Helm revision/chart rather than applying old values to a changed schema.

Protected source/default/key/user credentials remain byte- and identity-checked in memory. Only .dockercfg rotation on exactly verified OpenShift service-account-owned pull credentials is permitted; original/final owner name/UID, binding, references and managed field evidence are required. No credential payloads or hashes are retained. Live run b's precise mismatching identity was not captured; platform rotation metadata motivated a narrowed assertion and a complete successful rerun, not reclassification of that failed run.

The original kind fixture accumulated retained-request backlog. A separate pinned `bootc-story17-final` fixture completed all final regressions with a fresh installation/key; original credentials, retained data and registry were preserved. Initial pinned CSI image downloads exceeded readiness timeout; a non-destructive readiness retry passed. The first fresh retry run exposed an overly strict harness snapshot comparison: a prime gained a PV binding during restart without changing identity or deadline. The reviewed assertion preserves exact request/prime identities and any preexisting PV identity while allowing newly observed binding; the final retry rerun passed. Existing infrastructure was not deleted or replaced. Controller publication and etl7 mutations had explicit user authorization.

### Verification

Baseline commands/exits and logs: `docs/story-1.7-baseline/evidence.json`. Local/race/static/generation/build/Helm-render checks, API, integration, credentials, retries and actual Helm lifecycle passed. The combined baseline timed out after earlier suites; the remaining gates passed separately after verified restoration.

Implementation evidence: `docs/story-1.7-implementation/evidence.json`; all six frozen matrix rows passed the parent audit. The stale-observer regression failed against old code and passed after correction. Thorough review used blind, edge-case, verification-gap and intent-alignment lenses, followed by focused review of VM retention and Secret preservation corrections. Every accepted finding was corrected; no unresolved implementation finding was deferred.

Final commands, durations, exits and logs: `docs/story-1.7-final/evidence.json`. `local-retry-harness-host-final` passed 165 Python tests, Go tests/race checks, formatting, vet/lint, generation consistency, build and Helm render/lint. Fresh API, integration, cleanup, credential, durable retry and Helm lifecycle gates all passed. Full cleanup also passed on the original kind fixture. Cleanup covered injected API errors, restarts, exact replacement protection, source/original deletion, independent readbacks, operator recovery and conditional retirement with zero linked PV objects. Kind uses simulated conversion.

`target-cleanup-final` passed live etl7 appliance/VM/reset abandonment and datasource-deletion preservation, real Block/ontap-san output and two independent readbacks across restart. It verified 77 protected Secret identities: 25 strict payload checks and 52 narrowly verified platform-managed rotating credentials, with zero mismatches. Reviewed controller digest: `sha256:c90627289021fea2e53a343336f33e0a01c26786ca710414ca65e2dc769cd7fe`. Exact original Helm revision/chart/values, installation identity, controller image and ready rollout were restored and independently checked. Target evidence is retained in the final evidence directory.

Earlier failed/interrupted/superseded runs remain explicitly non-passing in the ledger. They are not substituted for the final successful runs. The source-only diff fingerprint and artifact pins are in `artifacts.json`; evidence/documentation are excluded from that hash to avoid recursion.

### Review findings and dispositions

The plan's Review Triage Log records each finding, verdict, correction and follow-up verification. Corrections include diagnostic projection, retry-path reconciliation, stale snapshots, exact replacement classification, restoration, unavailable cessation, secret preservation, observer fairness and durable VM stop ordering. All accepted findings are resolved; frozen intent and ownership boundaries remain unchanged.

### Risks, blockers and deferred work

No required verification gate is blocked or skipped. Human review/acceptance of the operator procedure remains outstanding. Live cleanup evidence is representative Block/ontap-san validation, not universal storage compatibility. Kubernetes PV object absence does not prove physical backend erasure. Ambiguous legacy runtime state deliberately retains resources for recovery. The additional validation fixture remains available; original fixture resources and retained data are preserved.

### Completion notes

Built and thoroughly reviewed; not human-accepted. HEAD unchanged; no commits or pushes. **uncommitted; awaiting user review and commit**.
