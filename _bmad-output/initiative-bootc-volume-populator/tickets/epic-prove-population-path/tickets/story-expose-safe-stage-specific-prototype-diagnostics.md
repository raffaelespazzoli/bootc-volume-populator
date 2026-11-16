---
id: 8
type: story
title: "Expose safe stage-specific prototype diagnostics"
parent: epic-prove-population-path
covers: [R1, R2, R3, R6, R8, R9, R10, R12]
after: [7]
hitl: false
risk: medium
---

# Expose safe stage-specific prototype diagnostics

## Description

Complete the shared original-PVC annotation/event vocabulary across the implemented image, credential, conversion, storage, retry, unsupported-input and cleanup paths. Preserve unrelated metadata and distinguish primary population outcome from cleanup state; never mutate binding status or shared datasource population status. Expose attempt and retry timing using trusted controller state and safe bounded reason templates, ignoring arbitrary worker text. This story completes diagnostic consistency across earlier working paths and includes the user-facing inspection guide.

## Requirements

Verify: Run the diagnostic matrix against the kind controller plus representative target failures: observe pending/in-progress/succeeded/failed, stage, reason, retryability and attempt; verify unrelated metadata remains, cleanup does not reverse success, forged annotations do not grant success and canary secrets never appear in diagnostic surfaces or disk output.

## References

- parent — _bmad-output/initiative-bootc-volume-populator/tickets/epic-prove-population-path/epic-prove-population-path.md

## Agent Record

### Identity and baseline

Codex (GPT-6 family), with a delegated implementation agent, read-only investigation and four independent review lenses. Run-start HEAD and final audited HEAD are `78860eb4164fb470d3fe472f2112f5de098c0903`. The original clean-start gate passed with empty Git status before this continuous workflow's changes. The user approved the unchanged plan and continued the work.

### Implementation summary

Corrected initial preflight labeling and preserved validated failure stages across fixture, VM and appliance paths. Added fixed bounded remediation messages, observed scheduling/image-startup stages, trusted attempt/deadline event context and safe repair of stale annotations. Guest producers now persist the known failure boundary. Authorization, retry budgets, result schemas, completion checks and cleanup ownership are unchanged. Added the operator diagnostic guide, regression coverage, an independent complete-byte kind reader and a representative eight-case real target matrix.

### Changed, added and deleted files

This run's unstaged and untracked files are listed below. No files were deleted. Detailed final evidence includes an artifact hash inventory. Separate user-staged Story 1.14 epic/ticket/story changes were preserved and are excluded; the shared sprint mirror incorporates the current authoritative board.

- `Makefile`
- `_bmad-output/initiative-bootc-volume-populator/architecture-bootc-volume-populator/shared-contracts-v1.md`
- `_bmad-output/initiative-bootc-volume-populator/sprint-status.yaml`
- `_bmad-output/initiative-bootc-volume-populator/tickets/epic-prove-population-path/tickets/story-expose-safe-stage-specific-prototype-diagnostics-plan.md`
- `_bmad-output/initiative-bootc-volume-populator/tickets/epic-prove-population-path/tickets/story-expose-safe-stage-specific-prototype-diagnostics.md`
- `docs/diagnostics.md`
- `docs/kind-fixture.md`
- `docs/story-1.8-baseline/cleanup-result.json`
- `docs/story-1.8-baseline/evidence.json`
- `docs/story-1.8-baseline/story18-baseline-cluster.log`
- `docs/story-1.8-baseline/story18-baseline-images-isolated.log`
- `docs/story-1.8-baseline/story18-baseline-isolated.log`
- `docs/story-1.8-baseline/story18-baseline-local-resumed.log`
- `docs/story-1.8-baseline/story18-baseline-local.log`
- `docs/story-1.8-final/candidate-cluster-publication.json`
- `docs/story-1.8-final/candidate-cluster-publication.log`
- `docs/story-1.8-final/candidate-publication-utf8.json`
- `docs/story-1.8-final/candidate-publication-utf8.log`
- `docs/story-1.8-final/candidate-publication.json`
- `docs/story-1.8-final/candidate-publication.log`
- `docs/story-1.8-final/evidence.json`
- `docs/story-1.8-final/final-audit.json`
- `docs/story-1.8-final/fixture-images-reviewed.json`
- `docs/story-1.8-final/fixture-images-reviewed.log`
- `docs/story-1.8-final/kind-diagnostic-first-attempt/provider-events.json`
- `docs/story-1.8-final/kind-diagnostic-first-attempt/restoration.json`
- `docs/story-1.8-final/kind-diagnostic-first-attempt/result.json`
- `docs/story-1.8-final/kind-diagnostics-corrected.json`
- `docs/story-1.8-final/kind-diagnostics-corrected.log`
- `docs/story-1.8-final/kind-reviewed.json`
- `docs/story-1.8-final/kind-reviewed.log`
- `docs/story-1.8-final/kind/cleanup-result.json`
- `docs/story-1.8-final/kind/diagnostics-independent-complete-byte-readback.json`
- `docs/story-1.8-final/kind/diagnostics-restoration.json`
- `docs/story-1.8-final/kind/diagnostics-result.json`
- `docs/story-1.8-final/local-bootstrap-fix.json`
- `docs/story-1.8-final/local-bootstrap-fix.log`
- `docs/story-1.8-final/local-event-gate-correction.json`
- `docs/story-1.8-final/local-event-gate-correction.log`
- `docs/story-1.8-final/local-harness-correction.json`
- `docs/story-1.8-final/local-harness-correction.log`
- `docs/story-1.8-final/local-reviewed.json`
- `docs/story-1.8-final/local-reviewed.log`
- `docs/story-1.8-final/publication/binary-sha256.json`
- `docs/story-1.8-final/publication/bootstrap/inputs.json`
- `docs/story-1.8-final/publication/bootstrap/inventory.json`
- `docs/story-1.8-final/publication/bootstrap/result.json`
- `docs/story-1.8-final/publication/cluster-composition/auth-cleanup.json`
- `docs/story-1.8-final/publication/cluster-composition/lineage.json`
- `docs/story-1.8-final/publication/cluster-composition/stages.log`
- `docs/story-1.8-final/publication/cluster-final-commands.json`
- `docs/story-1.8-final/publication/cluster-package/auth-cleanup.json`
- `docs/story-1.8-final/publication/cluster-package/published.json`
- `docs/story-1.8-final/publication/cluster-package/verification-pending.json`
- `docs/story-1.8-final/publication/cluster-resume-commands.json`
- `docs/story-1.8-final/publication/commands.json`
- `docs/story-1.8-final/publication/compilation-target.json`
- `docs/story-1.8-final/publication/guest-digest.txt`
- `docs/story-1.8-final/publication/initial-source-sha256.txt`
- `docs/story-1.8-final/publication/lineage.json`
- `docs/story-1.8-final/publication/recorded-resume.py`
- `docs/story-1.8-final/target-first-attempt/original-release.json`
- `docs/story-1.8-final/target-first-attempt/restoration.json`
- `docs/story-1.8-final/target-first-attempt/result.json`
- `docs/story-1.8-final/target-harness-corrected.json`
- `docs/story-1.8-final/target-harness-corrected.log`
- `docs/story-1.8-final/target-reviewed.json`
- `docs/story-1.8-final/target-reviewed.log`
- `docs/story-1.8-final/target/appliance-capacity.json`
- `docs/story-1.8-final/target/appliance-conversion.json`
- `docs/story-1.8-final/target/appliance-preflight.json`
- `docs/story-1.8-final/target/appliance-pulling.json`
- `docs/story-1.8-final/target/commands.json`
- `docs/story-1.8-final/target/original-release.json`
- `docs/story-1.8-final/target/protected-secret-inventory.json`
- `docs/story-1.8-final/target/restoration.json`
- `docs/story-1.8-final/target/result.json`
- `docs/story-1.8-final/target/vm-capacity.json`
- `docs/story-1.8-final/target/vm-conversion.json`
- `docs/story-1.8-final/target/vm-preflight.json`
- `docs/story-1.8-final/target/vm-pulling.json`
- `docs/story-1.8-implementation/builder-auth-probe.json`
- `docs/story-1.8-implementation/evidence.json`
- `docs/story-1.8-implementation/kind-event-regression.log`
- `docs/story-1.8-implementation/producer-tests.log`
- `docs/story-1.8-implementation/prototype-tests.log`
- `docs/story-1.8-implementation/provider-state.log`
- `docs/story-1.8-implementation/review-appliance.log`
- `docs/story-1.8-implementation/review-harness.log`
- `docs/story-1.8-implementation/review-provider.log`
- `docs/story-1.8-implementation/review-setup.log`
- `docs/story-1.8-implementation/review-vm-payload.log`
- `docs/story-1.8-implementation/scoped-pull-harness-regression.log`
- `docs/story-1.8-implementation/scoped-pull-injection.log`
- `docs/story-1.8-implementation/utf8-regression.log`
- `docs/story-1.8-implementation/wait-retry-tests.log`
- `hack/prototype/vm/experiment.py`
- `internal/appliance/diagnostics_test.go`
- `internal/appliance/guest.go`
- `internal/appliance/publication_test.go`
- `internal/provider/appliance.go`
- `internal/provider/diagnostics.go`
- `internal/provider/diagnostics_test.go`
- `internal/provider/observer.go`
- `internal/provider/provider.go`
- `internal/provider/retry_test.go`
- `internal/provider/vm.go`
- `internal/state/record.go`
- `internal/state/record_test.go`
- `internal/worker/payload/convert.py`
- `internal/worker/payload/supervisor.py`
- `test/diagnostic_helpers.py`
- `test/integration/diagnostics.py`
- `test/integration/diagnostics.sh`
- `test/prototype/story18/diagnostics.py`
- `test/prototype/story18/test_diagnostics.py`
- `test/prototype/test_diagnostic_harnesses.py`
- `test/prototype/test_diagnostic_stages.py`
- `test/prototype/test_vm_review.py`
- `test/prototype/test_vm_v2_payload.py`

### Decisions and deviations

- Reused the existing dedicated `bootc-story17-final` fixture with its own installation/key and bounded waits. The original fixture's 387 retained records exceeded its default baseline wait, but its request later succeeded without source changes. No cluster, credentials or retained data was deleted/replaced for recovery; backlog throughput remains unproven.
- Kept events best-effort, without a durable outbox. Report platform startup observations only; guest substages become visible through validated persisted outcomes, not a new live progress transport.
- Fixed a prerequisite bootstrap console decoder: byte-limited guest console logs may split UTF-8, so only that diagnostic stream uses replacement decoding. API JSON and other command output remain strict; regression tests cover both.
- A fresh bootstrap passed, but slow host disk export was interrupted and its partial file retained as unaccepted evidence. Continued the existing restricted cluster packaging/composition path from the exact accepted bootstrap, checking source/binary provenance. Full anonymous raw/outer verification and deletion of temporary publication credential copies passed. This is not Story 1.14 packaging/trust redesign.
- The first target pulling injection changed the measured builder digest and correctly failed storage preflight. Replaced only test setup with a separately selected, repository-scoped invalid builder credential while preserving valid source credentials and the admitted builder pin. A sanitized real registry probe and fresh full target run validate the correction.
- The first kind event-idempotency assertion counted a legitimate cleanup event and could race the repair notification. Corrected only the test to await the known population notifications, exclude cleanup transitions and compare sorted identities/counts. Duplicate population events still fail. Reran the affected suite and full local checks; earlier passing kind suites were unaffected.

### Baseline and final verification

Exact commands, repository working directory, timestamps/ordering, exit codes and retained logs are recorded in `docs/story-1.8-baseline/evidence.json`, `docs/story-1.8-implementation/evidence.json` and `docs/story-1.8-final/evidence.json`.

- Baseline: complete local checks and the dedicated kind API/integration/credentials/retries/cleanup/Helm lifecycle suites passed before implementation. The original fixture timeout is retained as a failed attempt, not a pass.
- Final local: `source hack/dev-env.sh; make fmt-check vet lint generate-check build test helm-check` passed after the last test correction, including race-enabled Go tests and all prototype regressions (`local-event-gate-correction.json`).
- Final kind: `make test-api test-integration test-credentials test-retries test-cleanup helm-test test-diagnostics` passed all existing suites before failing the new test-only event assertion. After correcting it, `make test-diagnostics` exited zero (`kind-diagnostics-corrected.json`). This supplies complete final suite coverage; the failed aggregate invocation remains recorded as exit 2. Evidence includes real-controller simulated conversion, handoff/readback, tenant denials, credentials/rotation, retry/restart/exhaustion/correction, cleanup fault and identity cases, actual Helm upgrade/uninstall/reinstall, safe diagnostics and complete-byte canary proof.
- Final etl7: `make test-story18` passed all eight fresh negative cases: appliance and VM preflight, guest pulling, insufficient capacity and conversion rejection. Pinned candidate source fingerprint matches the final production source. Original-PVC projection, attempt identity/ordinal, retry deadline absence, scoped metadata/events/log canaries and owned cleanup were checked. Original Helm chart/values and protected Secret identities/data were restored and verified.
- Thorough review: all four lenses completed; accepted findings fixed and verified. No findings deferred. Final whitespace check, board/mirror validation and unchanged-HEAD audit completed as recorded in the final evidence.

### Review findings and dispositions

The plan's Review Triage Log records each finding before grouping. Accepted corrections covered event stage/deadline context, exact Helm restoration and mismatch failures, full metadata/failure capture before restoration, target attempt/deadline assertions, all-runtime observed-wait coverage and actual producer result-slot stage tests. Edge-case review found no additional issues. Extra live scheduling fault orchestration and deletion of retained selected test inputs were rejected as unnecessary scope; the target disk-canary limitation is explicit, not represented as a pass. Final live-test setup issues and their fixes are documented above. None deferred.

### Remaining risks and completion notes

Kind conversion and complete-byte output canary proof are simulated. Target acceptance covers representative negative runtime diagnostics; partial target output disks were not scanned for the new canary, and previous suites do not establish its absence. Live guest substage progress and durable event delivery remain outside scope. Original-fixture backlog performance is unproven. Retained test requests and their selected inputs remain available for inspection. No unresolved implementation/review/test blocker remains. Story 1.14 remains separate.

Built for user acceptance; not marked done and the epic remains open. All changes are **uncommitted; awaiting user review and commit**. No commits or pushes were made.
