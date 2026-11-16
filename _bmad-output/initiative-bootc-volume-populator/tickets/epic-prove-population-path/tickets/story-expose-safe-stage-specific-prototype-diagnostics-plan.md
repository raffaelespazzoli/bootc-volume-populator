---
title: 'Story 1.8 — Safe stage-specific prototype diagnostics'
type: feature
ticket: 8
created: '2026-11-15'
status: built
baseline_revision: 78860eb4164fb470d3fe472f2112f5de098c0903
route: full
route_source: auto
risk: medium
review: thorough
review_source: pinned
lenses_ran: [blind-hunter, edge-case-hunter, verification-gap, intent-alignment]
review_loop_iteration: 0
context:
  - /home/rspazzol/git/bootc-volume-populator/AGENTS.md
  - /home/rspazzol/git/bootc-volume-populator/_bmad/custom/bmad-build.toml
  - /home/rspazzol/git/bootc-volume-populator/_bmad-output/initiative-bootc-volume-populator/architecture-bootc-volume-populator/shared-contracts-v1.md
  - /home/rspazzol/git/bootc-volume-populator/_bmad-output/initiative-bootc-volume-populator/architecture-bootc-volume-populator/architecture-bootc-volume-populator.md
  - /home/rspazzol/git/bootc-volume-populator/_bmad-output/initiative-bootc-volume-populator/architecture-bootc-volume-populator/technical-design-bootc-volume-populator.md
  - /home/rspazzol/git/bootc-volume-populator/docs/story-1.8-baseline/evidence.json
---

<frozen-after-approval reason="human-owned intent — do not modify unless human renegotiates">

## Intent

Make original-PVC diagnostics accurate and actionable across fixture, VM and appliance paths. First-attempt preflight currently appears as provisioning; VM/appliance failures lose their validated stage. Complete safe messages, observable waiting stages and the inspection guide without changing population authorization.

## Boundaries & Constraints

Preserve trusted records, UID/CAS guards, retry budgets, result compatibility, library ownership and cleanup independence. Never infer outcomes from arbitrary worker/API text, expose credentials, mutate binding/datasource status, or rebuild verified output. Report only positively observed scheduling/pulling state; existing transports do not expose live guest progress. Events remain best-effort transition notifications, with no durable outbox or per-poll spam. Pre-admission library waits remain library-owned and documented. Runtime packaging/trust work belongs to Story 1.14.

## I/O & Edge-Case Matrix

| Given / when | Then |
| --- | --- |
| Initial/retry preflight fails | Correct preflight stage and bounded reason; unchanged budget policy |
| Validated worker failure is observed | Preserve its stage/category; never display optional raw text |
| Scheduling or image startup waits | Report observed stage without charging attempts or guessing a transient failure |
| Retry schedules/exhausts; cleanup fails | Trusted attempt/deadline projection; primary failure/success stays intact |
| Forged metadata, stale UID or uncertain API read | No false success or fabricated durable failure; unrelated metadata preserved |

</frozen-after-approval>

## Code Map

- `internal/provider/provider.go`: projection, events, safe errors and fixture completion; extract diagnostic helpers.
- `internal/provider/{vm,appliance}.go`: validated result handling and active-worker observations; retain runtime-specific identity checks.
- `internal/state/{record,retry}.go`: initial reservation versus retry preflight; immutable failure/result and deadline semantics.
- `internal/provider/{observer,cleanup}.go`: independent observation and cleanup diagnosis; reuse protected state, not annotations.
- `internal/protocol/`: reuse closed outcome decoders; no new result transport.
- `internal/appliance/guest.go`, `internal/worker/payload/{convert,supervisor}.py`: set bounded outcome stages at known guest execution boundaries; preserve closed wire schemas and existing result-slot transport.

## Tasks & Acceptance

- [x] `internal/provider/diagnostics.go`, provider/runtime callers and `internal/state/record.go`: centralize bounded reason/remediation templates, correct initial/worker stages, project reliable waiting states and transition events; audit recovery projection without inventing failure on API uncertainty.
- [x] Corresponding `internal/provider/*_test.go`, `internal/state/*_test.go`: table-test the matrix, hostile optional text, conflict/stale UID rejection, stale-field removal and event idempotency.
- [x] `test/integration/diagnostics.{sh,py}`, `Makefile`: add real-controller diagnostic matrix and canary checks, including independently read persisted bytes; reuse credential/retry/cleanup helpers without production fault switches.
- [x] `test/prototype/story18/diagnostics.py`, `Makefile`: test representative preflight, guest pulling/conversion and capacity failures across VM/appliance on etl7; use pinned candidate controller, fresh requests and existing measured worker profiles; restore release values and verify protected identities.
- [x] `docs/diagnostics.md`, `docs/kind-fixture.md`, shared contract: document annotation/event commands, reasons/actions, runtime attempt identities, retry timing, cleanup and observability limits; retain compatibility.
- [x] Story Agent Record, this plan and `sprint-status.yaml`: retain evidence, thorough review dispositions and honest status.

Acceptance: Given real fixture requests and representative target failures, when diagnostic transitions occur, then observers see pending/in-progress/succeeded/failed, correct stage/reason, attempt and retry timing. Given cleanup failure or forged annotations, when reconciled, then verified success and unrelated metadata survive while forged readiness is rejected. Given credential canaries and hostile result text, when diagnostics/logs and persisted output are inspected, then neither plaintext nor encoded canaries appear. Given repeated unchanged observations, then no provider event spam occurs. Kind evidence is explicitly simulated.

## Implementation Notes

2026-11-16: User approved the unchanged plan and continued in this chat. Frozen intent is locked. HEAD remains the run-start revision; existing plan/evidence and separately staged Story 1.14 edits are preserved. The prior clean-start and passing baseline evidence apply to this continuous workflow run.

2026-11-16 implementation refinement: producer audit found both VM and appliance guests labeled all failures converting. Approved diagnostic scope now includes fixed stage emission at pull/build/verification boundaries. VM uses a bounded guest-local stage value read by its supervisor; appliance tracks its own execution boundary. No log classification or new external result transport. Payload/runtime hashes change; after review, rebuild/publish the packaged guest and candidate lineage using `hack/worker-appliance/build-go.py`, then validate fresh pinned artifacts. Story 1.14 packaging/trust consolidation remains separate.

2026-11-16 matrix audit: passing provider/state package runs cover initial/retry preflight (`TestPreflightRetryRestartAndCorrection`), validated failure stages and hostile text (`TestGuestFailureDiagnosticStages`, `TestFixtureHostileOptionalFailurePreservesStage`), repeated observed waits without budget/failure mutation (`TestObservedWaitsPreserveAttemptAndBudget`), trusted retry deadlines and cleanup outcome independence (`TestCleanupProjectionAndClearancePreserveOutcome`), and forged/stale metadata or API uncertainty (`TestDiagnosticTransitionsAndStaleFields`, `TestReconcileReadFailureRetriesWithoutDurableFailure`). Exact commands and exits are in `docs/story-1.8-implementation/evidence.json`. Final cluster acceptance remains outstanding.

## Plan Change Log

## Review Triage Log

| Finding | Verdict / route | Evidence and disposition |
| --- | --- | --- |
| Blind 1: events omit stage/deadline | low / patch | `project` triggers on stage/deadline while `populationMessage` only includes reason/ordinal. Add bounded stage and trusted deadline to the existing template. |
| Blind 2: kind restores current chart | medium / patch | Its finally invokes upgrade against checkout; equal user values do not preserve original templates. Substitute existing revision restoration helper, as target already does. |
| Blind 3: restoration mismatch passes | medium / patch | `valuesEqual` is serialized without assertion. Existing helper raises on mismatched values/chart; same root cause as Blind 2. |
| Blind 4: retained test Secret/RBAC | low / rejected | Retention is real, but selected test inputs intentionally remain with retained requests; the exact-name controller grant adds no tenant access and the copied source credential already exists in the same namespace. Everyday harm is negligible; safe deletion requires extra lifecycle/UID guards and would remove an input of retained requests. No cleanup complexity added. |
| Blind 5: target metadata scan incomplete | medium / patch | Only selected original-PVC annotation values enter history. Scan complete freshly read PVC metadata and request-owned resource metadata before persistence. |
| Blind 6: target output canary not scanned | false / rejected | No target-canary disk pass is claimed: implementation evidence explicitly lists this limitation and target result distinguishes negative requests from separate complete-byte kind readback. The approved plan requires persisted-output inspection, supplied by the independent fixture reader; representative target cases are failures. Keep this distinction explicit in final evidence; prior target suites are not this canary's proof. |
| Blind 7: no live kind scheduling/pull wait case | low / rejected | Additional cluster wait coverage is absent, but exact-identity real entry points are covered through structured fake API observations, with runtime expansion below. A new live scheduling/fault/recovery scenario adds orchestration rather than a direct correction; unlikely additional defect over these stable API status semantics does not justify that complexity here. |
| Blind 8: failure snapshot before restoration | medium / patch | Target loop retains records but omits current scoped Pods/events on timeout; kind fallback snapshots run after Python finally. Reuse existing bounded sanitized capture before restoration, preserving primary error and restoration. |
| Blind 9: guest producer result plumbing coverage | medium / patch | VM helper test bypasses `supervisor.main`; existing slot harness can directly assert each failed stage. Appliance result publication tests already execute `commitGuestResult`, but need decoded stage assertions. Live guest pulling/conversion acceptance remains a required final gate, not a unit pass. |
| Blind 10: stale Agent Record | low / patch | Record still says implementation has not started. Parent refreshes current progress and final records; no product fix required. |
| Verification 1: schema-2/3 active waits untested | medium / patch | Pre-verified evidence: wait matrix constructs only fixture workers; extend the existing matrix with discovered VM launcher/appliance fixtures and unchanged identity/budget assertions. |
| Verification 2: supervisor result-slot stage untested | medium / patch | Pre-verified evidence: actual slot harness never supplies stage input or asserts persisted stage. Same root cause as Blind 9 VM portion. |
| Intent 1: cross-runtime wait visibility | medium / patch | Same concrete gap as Verification 1; expand existing runtime matrix. Live guest progress remains explicitly excluded by frozen constraints. |
| Intent 2: failure stage end-to-end evidence | medium / patch | Same producer-slot coverage gap as Verification 2/Blind 9; final target execution remains pending and required. |
| Intent 3: target attempt/deadline projection assertions | medium / patch | Target captures these fields but asserts only phase/stage/reason. Add direct equality to trusted attempt identity/ordinal and absence of deadline with retryLimit=0. |
| Intent 4: target versus fixture leakage evidence | false / rejected | This is the documented evidence boundary, not a contrary claim: independent complete simulated bytes plus target negative diagnostic scans. No partial target-byte scan is represented as passed. |
| Intent 5: operational acceptance outstanding | false / rejected | Final gates intentionally follow review; plan remains in-review, no built/acceptance claim. Execute all required gates after patches. |
| Intent 6: Story 1.14 planning in diff | false / rejected | Separate user-staged planning changes appeared after clean start; preserved untouched and excluded from this implementation. They are not diagnostic implementation scope expansion. |

All four lenses completed; edge-case hunter returned no findings. Grouped patches: event context, kind exact restoration, target surface/failure evidence and assertions, runtime wait tests, producer result-slot tests, and parent record refresh. These are direct corrections/assertions using existing paths and helpers, add no product surface or speculative guard, and require no frozen-intent change. No deferred entries.

2026-11-16 review patches completed: closed event context, exact kind Helm rollback, full scoped metadata/status capture before restoration, target attempt/deadline assertions, all-runtime wait matrix and persisted failed-stage slot tests. Focused checks passed; parent inspected corrected code and tests. Full final gates are now running.

2026-11-16 final-build repair: candidate bootstrap exited 1 when a byte-limited `guest-console-log` stream split UTF-8. Retained failed publication evidence. Corrected only that diagnostic command decoding to replacement mode; API JSON/other commands remain strict. Real-subprocess regressions passed. This prerequisite tooling correction changes the build source hash, so a fresh full build is required; no old failed artifact is accepted. Full local checks rerun; ongoing kind suites are unaffected by this bootstrap-only file.

2026-11-16 publication execution refinement: the second bootstrap passed, but host API-stream export made slow progress through nonzero disk data. Interrupted only that exporter, retaining its nonzero exit and partial file as unaccepted evidence. Continued the repository's existing restricted cluster packager/composer/finalizer path against the same exact stopped bootstrap identities. Original source fingerprint, compilation target and binary hashes are preserved and checked; no production packaging design change or Story 1.14 work is introduced. Cluster publication must complete full anonymous raw/outer verification and temporary credential cleanup before target use.

2026-11-16 target harness correction: the first live run passed appliance preflight, then its nonexistent builder digest was correctly rejected by measured storage admission at preflight. This failed injection does not prove guest pulling diagnostics. Exact original revision/values and protected Secrets were restored. Retain the failed run and correct only test setup before rerunning all target cases with fresh identities.

2026-11-16 target injection repaired: preserve the measured builder digest and use a separate selected test Secret with invalid auth scoped only to its repository. Valid source credentials remain unchanged. Offline credential selection and a real Skopeo registry probe verified the setup; guest outcome assertions remain unchanged. Full local checks passed again (`local-harness-correction.json`); all eight fresh target cases are rerunning. No production source changed, and the accepted published source fingerprint still matches.

2026-11-16 kind gate correction: all existing final API/integration/credentials/retry/cleanup/Helm targets passed, then the new diagnostic event test incorrectly counted an independent cleanup transition and could race the repair event write. Retained failure events show only the two expected count-one population events. Corrected only the test to await initial/repair notifications, exclude cleanup transitions, sort identity/count snapshots and still reject duplicates. Eight focused regressions passed; full local checks and affected `test-diagnostics` rerun. Previously passed suites are unaffected.

## Verification

No agent commits or pushes. Clean start passed at the baseline revision; subsequent staged Story 1.14 changes are external and must be preserved. Baseline gates precede implementation; complete final suites follow the last review fix. Never set built on a failed/skipped gate. The user approved and continued on 2026-11-16. This continuous build run has completed implementation, all four review lenses, accepted corrections and all required final gates.

From repository root, source `hack/dev-env.sh`. Local baseline `make fmt-check vet lint generate-check build test helm-check` exited 0. Original fixture `make test-api test-integration test-credentials test-retries test-cleanup helm-test` exited 2 on integration timeout; the request later succeeded without source changes. Reusing the existing `bootc-story17-final` fixture, image rebuild and the entire cluster command exited 0. Exact commands, environment overrides, ordering and logs: `docs/story-1.8-baseline/evidence.json`. Backlog throughput remains unproven; no product fix was made.

Final: rerun those complete local and cluster commands, plus new `make test-diagnostics` and `make test-story18`, with sanitized evidence. Target candidate publication/deployment must preserve installation/key/selected Secrets and restore prior configuration. Required unavailable target evidence blocks completion. Thorough independent review is required before final gates; only then complete records and set built, uncommitted for user acceptance.

Final acceptance: all required suites passed with the corrected test-only reruns described in `docs/story-1.8-final/evidence.json`. Eight target cases and release/Secret restoration passed; kind complete-byte proof remains explicitly simulated. Agent Record is complete; no deferred findings or unresolved gate. Plan built, not done, with changes uncommitted for user review. The generated sprint mirror is refreshed from the authoritative board and final HEAD is unchanged.
