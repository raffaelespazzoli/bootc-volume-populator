---
title: Persist retries and corrective-input reopening
type: feature
ticket: 6
created: '2026-11-14'
status: built
baseline_revision: baa78a53a65873289eae25a740b5bd8badeb63c5
route: full
route_source: auto
risk: high
review: thorough
review_source: pinned
lenses_ran: [blind-hunter, edge-case-hunter, verification-gap, intent-alignment]
review_loop_iteration: 0
context:
  - /home/rspazzol/git/bootc-volume-populator/AGENTS.md
  - /home/rspazzol/git/bootc-volume-populator/_bmad/custom/bmad-build.toml
  - /home/rspazzol/git/bootc-volume-populator/docs/story-1.6-baseline-evidence.json
---

<frozen-after-approval reason="human-owned intent — do not modify unless human renegotiates">

## Intent

Implement AD-13/14 durable retries and corrected-input reopening. Current state validation, storage writes and controller startup permit only one attempt. Extend these together so failures recover without resetting budgets, overlapping writers or corrupting verified output.

## Boundaries & Constraints

Default: initial attempt plus three retries, delayed 30s/2m/5m. Snapshot nonnegative administrator limits per cycle; later delays stay 5m. Failed preflight spends one reservation; polling/cleanup waits spend none. Re-read current authorized inputs for each new attempt, freeze digest/invocation within it, and consume a correction once atomically. Metadata/tag movement/inaccessible reads/key loss never grant a new budget; success never reopens.

Keep two-field BootcImage, library-owned prime/PV/finalizers, protected state, credential isolation and retained-runtime dispatch. No generalized abandonment cleanup, key migration, consumer lifecycle or user-disk publication. Preserve verified/binding output. Missing cessation/state requires recovery.

User included existing environment edits in this story, explicitly waived clean-start for this continuing run, and authorized the console-mocking baseline repair. No Git commits/pushes. Passing baseline precedes implementation; thorough review and complete final suites precede built. All changes remain for user review.

## I/O & Edge-Case Matrix

| State | Required outcome |
|---|---|
| Transient failure/restart | Same persisted deadline/budget; fresh eligible attempt only |
| Terminal/exhausted + real correction | One new cycle, fresh authorized preflight |
| Duplicate/stale event or metadata edit | No reset, extra reservation or stale completion |
| Partial output, proven cessation | Authorized reset before fresh conversion |
| Verified/bound or ambiguous ownership | Preserve disk; no reset/rebuild |

</frozen-after-approval>

## Code Map

- `internal/state/{record,store,observation}.go`: reservation, validation, CAS and fingerprints; currently freezes one attempt forever.
- `internal/provider/{provider,credentials,observer}.go`: callbacks, preflight and independent observation; reuse serialization and named Secret reads.
- `internal/provider/{recovery,vm_recovery,appliance_recovery}.go`: exact identity/cessation and cleanup; retain legacy semantics.
- `internal/{appliance,fixture}/`: exclusive file creation; legacy guest disk guards reject partitioned output. Reset must precede guest selection.

## Tasks & Acceptance

- [ ] Architecture `shared-contracts-v1.md` and `appliance-contracts-v3.md`: version retry/reset transitions and compatibility before implementation; preserve existing active schema-1/2/3 attempts.
- [ ] `internal/state/{record,store,observation}.go` and tests: injectable clock, classified failures, durable eligibility, narrow attempt/cycle transitions and correction projection; preserve immutable accepted evidence.
- [ ] `internal/provider/{provider,credentials,observer,recovery,vm_recovery,appliance_recovery}.go` and tests: authorize observations, schedule bounded requeues, finish previous cleanup before reservation, dispatch new attempts safely, reject stale results and project accurate retry metadata.
- [ ] `cmd/reset-worker/main.go`, `internal/reset/reset.go`, `internal/worker/reset.go`, `internal/provider/reset.go`, state/worker tests: implement versioned output-only reset Pod and durable identity/cessation. Fresh scratch per attempt; never delete library storage objects.
- [ ] `cmd/controller/main.go`, `charts/bootc-volume-populator/`, `build/`, `hack/kind/build-images.sh`: wire limits/reset image, pinned packaging, least privilege and typed values; keep retained invocation pins.
- [ ] `test/integration/retries.sh`, `test/prototype/story16/retries.py`, `Makefile`: add fake-clock and real-controller retry/restart/correction tests, target reset/conversion proof, and required final suites.
- [ ] `docs/kind-fixture.md`, story Agent Record, this plan and initiative `sprint-status.yaml`: review incorporated environment changes, record exact evidence/dispositions and synchronize status.

Acceptance:
- Given transient failures, when callbacks repeat and controllers restart, then exactly four default attempts occur at persisted eligible times; zero/above-three overrides behave as specified.
- Given failed preflight or cleanup errors, when reconciliation repeats, then preflight charges once and cleanup delays never consume another attempt.
- Given stopped requests, when inputs change or events duplicate, then only a real authorized correction opens one cycle; metadata/tag/key-loss cases do not.
- Given retained partial output, when a retry starts, then exact old writers/readers have ceased, owned temporaries are settled, reset finishes, and only one fresh writer runs.
- Given interrupted/stale reset, smaller changed-image output or hostile filesystem entries, when recovery runs, then no overlapping writer, stale tail, unsafe unlink or false success occurs.
- Given verified/succeeded or missing trusted state, when inputs/configuration change, then completed output survives and ambiguous requests require recovery.
- Given supported Block/Filesystem profiles, when target retry conversion completes, then independent verification, exact handoff and external boot pass; legacy active attempts retain their contracts.

## Implementation Notes

Implemented the versioned retry extension, provider scheduling/correction/reset lifecycle, restricted reset binary/image, chart wiring and kind/target harnesses. Full local gates passed before review; cluster and target gates remain outstanding. Pre-review audit corrected the Filesystem target probe to verify exact smaller artifact length without demanding zero backup-GPT bytes. Focused probe and Populate reset-ordering tests passed.

Matrix audit: transient/restart and terminal/correction rows are covered by `TestPreflightRetryRestartAndCorrection` and `TestRetryBudgetDeadlineAndRestart`; duplicate/stale/metadata by these plus `TestResetRequiresExactTerminationAndDeletion`; partial output ordering and verified/bound protection by `TestPopulateWaitsForResetCessationAndRemovalAndPreservesVerifiedOutput`; ambiguous ownership by `TestResetRefusesOtherActiveOutputUsers`. All covering tests ran and passed in delegated focused checks and/or the full local run. Actual kind/target suites remain required final gates.

## Plan Change Log

## Review Triage Log

### Review pass 1

All four lenses ran by inspection. Verdicts below precede grouping; grouped duplicate default-selection findings share one patch. All code remedies are narrow corrections of demonstrated paths with no new product configuration/API. Final gate findings remain open until execution; no acceptance is claimed.

| Finding | Verdict | Route and evidence/disposition |
|---|---|---|
| Blind 1: unused default reopens explicit credentials | high | patch: Corrected compares DefaultSecretName even when selection is explicit; normalize the unused default and assert no cycle reset. |
| Blind 2: reset configuration persists across cycles | false | Reset capability is retained in the request extension; adopted AD-13 requires refreshing source/selected credentials and retry limit, not replacing reset infrastructure. A failed/incomplete reset deliberately cannot advance, so changing an image is not an authorized recovery from ambiguous reset. |
| Blind 3: subsecond delay truncation | medium | patch: FailAt truncates both observation and deadline to RFC3339 seconds; retain fractional times and independent policy assertions. |
| Blind 4: filesystem cancellation can report success | medium | patch: filesystem execution does not consult the signal context and main does not check it before reporting; add cancellation checks with tests. |
| Blind 5: missing reset lacks recovery projection | medium | patch: resetOutput returns ErrRecovery before persisting/projection; record bounded failure without fabricating cessation or permitting recreation. |
| Blind 6: reset event index absent | low | patch: relatedResources omits reset deterministic name; bounded requeue prevents starvation, but direct name indexing is a simple correction. |
| Blind 7: kind restoration reads local values | medium | patch: current release overrides can differ from values.json; capture deployed values independently of test candidate values. |
| Blind 8: target Block tail only last sector checked | medium | patch: seed interior unused-tail markers and verify the complete unused tail, preserving full-device reset requirement. |
| Blind 9: arbitrary filesystem readiness sleep | medium | patch: wait boundedly for exact writer guest-start marker (emitted after exclusive file creation), then interrupt with exact UID. |
| Blind 10: story record planning text stale | low | patch (parent): refresh record at final checkpoint with actual implementation/review/verification results; current stale planning statements will not survive completion. |
| Blind 11: new cluster/target evidence absent | medium | final gate: suites are required and remain outstanding; run and record them before built. |
| Edge 1: unused default changes correction | high | patch: same demonstrated defect as Blind 1; same normalization and regression test. |
| Edge 2: original deletion bypasses reset lifecycle | high | patch: observer calls cleanup on missing/deleting claim, which dispatches runtime cleanup without inspecting retry.reset. Include exact reset cessation/finalizer/removal before reporting cleanup success, retaining all library-owned storage. |
| Verification 1: retry duration assertion circular | medium | patch: replace helper-derived expected delays with literal 30s/2m/5m table including later retries. |
| Verification 2: active VMI branch untested | medium | patch: advertise VMI discovery, supply active VMI without visible launcher and assert no reset Pod creation. |
| Intent 1: restart test surface | medium | final gate: unit reconstructions do not replace actual kind restart test; running cluster suite includes it. |
| Intent 2: writer/disk tests use fake clients/local files | medium | final gate: target same-prime reset proof remains mandatory. |
| Intent 3: artificial partial data and target proof | false | Harness explicitly labels seeded fixture bytes after real cessation; it does not claim naturally occurring converter artifacts or unexecuted success. Preserve this limitation in final evidence. |
| Intent 4: credential correction cluster breadth | medium | verification: extend real kind retry scenario to selected credential content correction/metadata non-correction, using isolated test credentials; unit comparison alone is insufficient for end-to-end reopening. |
| Intent 5: legacy VM retry target breadth | limitation | Follow-up confirmed the frozen scope does not require a second target reset matrix in VM mode. Added `TestVMRetryCallbacksRequireCleanupAndSamePrimeReset` for schema-2 exact cessation, retained-VMI blocking, cleanup, reset absence and fresh VM identity. Existing target VM conversion regressions remain mandatory. Claim appliance same-prime target validation only; new VM retries have component coverage, not actual target reset proof. |
| Intent 6: verified output real protection | medium | final gate: execute target duplicate correction after success and compare trusted result/output; component guards alone are not target evidence. |
| Intent 7: ancillary scope/stale records | low | patch (parent): scope explicitly includes environment edits and baseline repair; refresh stale story text before completion. |

Initial counts: high 3, medium 14, low 3, false 2, maybe-false 1. The maybe-false item is now resolved as a disclosed coverage limitation with an added schema-2 regression. No finding has yet been deferred; pending target/publication evidence is not a pass.

### Target verification finding

High / patch: the first actual same-prime case exposed `ensureAppliance` rejecting the already-bound exact writer solely because the test requested deletion. The library invokes Populate before Complete, so this prevents terminal failure/cessation from being recorded. Retained exact worker UID `042e1ba8-6230-41c2-9c15-d1c892e319ae` and logs are in `/tmp/story16-target-interruption-diagnostics`; run evidence is `/tmp/story16-final-retries`. The run was gracefully interrupted for restoration, not counted as passing. Fix preserves unknown/replaced-writer rejection and adds the full callback-order regression before rebuilding and rerunning final gates.

The second target run passed the repaired failure/cessation/cleanup path, then failed its external Block fixture because `/output` is a directory in the builder image. The harness now maps Block at `/dev/bootc-output`; six local harness tests pass. Original deployment restoration passed for both unsuccessful runs. Run 3 uses fresh identities and retained evidence; no target success is inferred from these repairs.

Run 3 passed Block/Immediate end to end. Filesystem/Immediate passed reset, conversion, independent verification and handoff, then exposed a harness assumption: `createFilesystemOutput` intentionally sizes the file to available capacity, while the probe compared its length with artifact bytes. Corrected proof must compare file length with trusted `outputBytes` and scan the entire unused tail for zeros. No product change is indicated by this mismatch; the successful retained file will receive the corrected read-only probe and boot checks. Remaining profiles run under fresh identities with explicit case selection; aggregate acceptance must cite all four profiles and the interrupted-reset case without representing a partial run as a complete matrix.

## Design Notes

Reset is itself a writer. Persist authorization against request/prime/PV, prior cessation and new sequence; retain exact reset Pod UID/spec/result/termination before conversion. Use an output-only restricted Go Pod: remove only canonical partial files with symlink/type/link checks and directory sync; clear full usable Block contents before fresh guest guards. Interrupted/ambiguous reset fails closed. Preserve exclusive creation, fresh scratch and all verified output. Target proof is required; historical fresh-claim tests do not prove same-prime reset.

## Verification

Baseline commands from repository root, after sourcing `hack/dev-env.sh`, all exited 0:
`make test fmt-check vet lint generate-check build helm-check`;
`make test-api test-integration test-credentials helm-test`;
`make test-story113`, `make test-story15`, `make test-story14` with exact fresh identities/pins in `docs/story-1.6-baseline-evidence.json`. Original target Helm values restored and identities checked. Initial console failure and its authorized repair remain recorded.

After implementation and last review fix, rebuild tested images; rerun these applicable complete suites plus new retry/reset suites. Retain ordered commands, exits and sanitized diagnostics. No skipped/failed required gate permits built. Complete Agent Record/status mirror and audit HEAD unchanged. At the earlier checkpoint, thorough review fixes were complete and final cluster verification was in progress. Full local gates passed after the target-discovered callback fix. The first target retry run failed and restored the original deployment successfully; a fresh run uses controller digest `sha256:d161d844e47bb7d5acf1f740092ad6e2eacef072138e094e32ad3c0e106e4674` and the approved reset digest `sha256:ef697cc7352b0cf75eafe1d1406773bd06a6b8cc96f4e7d2ff12bbec507e2ffe`. That earlier checkpoint claimed no target pass; final results are recorded below.

### Earlier verification checkpoint (superseded by final completion audit)

All local gates and kind API/integration/credentials/Helm lifecycle/retry gates have passed on the reviewed product sources. The successful retry command and restoration/cleanup audit are retained in `docs/story-1.6-verification/kind-retries.log` and `kind-retries/final-audit.json`. Persisted 30/120/300-second delays, four-attempt exhaustion, restart preservation, source and selected-credential correction, metadata-only non-reopening, duplicate protection and missing-state fail-closed behavior are established. Earlier timeout/stale-status/cleanup-field harness failures remain recorded; assertions were corrected without changing product behavior or skipping checks.

Actual target same-prime retry/reset acceptance passed for Block/Filesystem × Immediate/WFFC, plus completed-reset restart recovery and interrupted-reset fail-closed recovery. `docs/story-1.6-verification/target-retries/aggregate-result.json` cross-checks exact identities and cites the mixed-run evidence. All four cases include full unused-tail readback and external boot/shutdown. Filesystem output remains capacity-sized; its unused tail is verified zero rather than incorrectly requiring artifact-length EOF. Seeded partial bytes are explicitly external test fixtures after real cessation.

The existing target appliance and VM regression suites remain in progress; this checkpoint does not authorize built/completion. No commits or Git pushes.

### Final completion audit

All seven approved task groups are complete. The frozen approved checklist is preserved unchanged; this completion record supplies their final status. Thorough review findings are resolved or explicitly documented as false positives/scope limitations, with no open actionable product finding.

Final local, kind API/integration/credentials/Helm lifecycle/retry, target appliance same-prime retry/reset, existing appliance matrix, VM matrix and single-VM regression gates passed. The final target runner and original release restoration each exited zero. Exact original Helm values, controller image, worker mode, installation ID and key/source Secret UIDs match their baseline. Evidence: `docs/story-1.6-implementation-evidence.json` and `docs/story-1.6-verification/target-restoration-audit.json`. Earlier failures remain historical records rather than acceptance passes.

Story Agent Record and generated sprint mirror are synchronized. Plan is built for human review, not accepted/done; Story 1.13 remains in-review. Generalized abandonment cleanup remains Story 1.7. Target same-prime retry proof covers appliance mode; VM retry sequencing has component coverage and actual conversion regressions. HEAD remains `baa78a53a65873289eae25a740b5bd8badeb63c5`; all changes remain uncommitted and no Git push occurred.
