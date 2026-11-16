---
title: Reconcile abandoned resources and retained storage safely
type: feature
ticket: 7
created: '2026-11-15'
status: built
baseline_revision: 43d3a2504a1c90fb04d1414c826b04bbbe9dc1b4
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
  - /home/rspazzol/git/bootc-volume-populator/docs/story-1.7-baseline/evidence.json
---

<frozen-after-approval reason="human-owned intent — do not modify unless human renegotiates">

## Intent

Complete cleanup after success, failure, original/source deletion and restart. Close gaps in record retirement, abandoned library-obligation observation and fixture-writer stopping; preserve disks and credentials with actionable recovery diagnostics.

## Boundaries & Constraints

Apply AD-14–16 and retained runtime contracts: exact ownership, positive writer cessation, confirmed removal and API-error retries. Preserve accepted results, completed/verified output, source/default/key Secrets and unrelated resources. Retain state while the original UID exists, including termination; retire only after deletion and all obligations resolve.

Never change the library, delete its primes/PVs/finalizers, fake population success, force-delete writers, infer ownership from labels, or add consumer lifecycle. Callback completion covers provider obligations; independently observe library obligations. Ambiguity requires intervention. Datasource deletion alone never cancels an admitted attempt; preserve frozen inputs. No commits or pushes. Baseline gates precede implementation; full final gates and thorough review precede built. Human acceptance remains separate.

## I/O & Edge-Case Matrix

| State | Required outcome |
|---|---|
| Active writer + abandonment | Request stop; persist cessation before removing dependencies |
| API failure/restart | Retain obligations; retry without extra writers or lost evidence |
| Replaced resource/stale attempt | Preserve replacement; expose bounded recovery diagnosis |
| Verified output awaiting handoff | Preserve result/output; never reset or claim premature success |
| Original gone + retained library storage | Keep record; report exact operator obligations |
| Original gone + obligations resolved | Fresh identity checks and conditional record deletion |

</frozen-after-approval>

## Code Map

- `internal/provider/observer.go`: independent reconciliation, request locks and abandonment branch.
- `internal/provider/{provider,recovery,vm_recovery,appliance_recovery,reset}.go`: reuse runtime dispatch, crash-window recovery, spec matching and cessation.
- `internal/state/{record,store}.go`: validated records/CAS and immutable results; no retirement operation. `internal/worker/pod.go`: fixture writer construction.

## Tasks & Acceptance

- [x] Architecture companions `shared-contracts-v1.md`, `vm-contracts-v2.md`, `appliance-contracts-v3.md`: define compatible cleanup/retirement/fixture-stop extensions first; read PRD, architecture and technical design.
- [x] `internal/state/{record,store}.go` and tests: add optional versioned, bounded cleanup diagnostics independent of population outcome, and conditional retirement; test compatibility, conflicts and immutable success evidence.
- [x] `internal/worker/pod.go`, `internal/provider/{provider,recovery,vm_recovery,appliance_recovery,reset,observer}.go` and tests: complete abandonment stop/cessation, retryable cleanup, library-obligation observation and record retirement. Preserve legacy matching; ambiguous cessation requires recovery.
- [x] `test/integration/cleanup.sh`, `test/integration/cleanup.py`, `Makefile`: add real-controller kind deletion/failure/restart, injected API-delete-error, stale-identity, verified-output and operator-recovery cases. Use isolated fault injection, no production fault switches.
- [x] `test/prototype/story17/cleanup.py`, `Makefile` (`test-story17`): prove appliance/VM/reset abandonment ordering on isolated live runtime fixtures; preserve installation and protected inputs, collect diagnostics, and restore deployment. Distinguish kind simulation from target evidence.
- [x] `docs/cleanup-recovery.md`, story Agent Record, this plan and sprint mirror: document and exercise exact-identity operator recovery; retain human-review checkpoint, evidence and limitations.

Acceptance:
- Given success, terminal failure, source/original deletion or restart, when reconciliation repeats through API failures, then owned temporaries eventually disappear after proven cessation without another writer.
- Given stale identities or missing cessation, when cleanup runs, then replacements and output survive and a bounded recovery diagnosis persists without changing population results.
- Given a live/terminating original or unresolved library obligations, when cleanup finishes, then trusted state remains; given original deletion and resolved obligations, fresh observations permit conditional retirement.
- Given a verified or succeeded disk, when cleanup and restart occur, then independent readback matches and original/default/key Secrets retain their identities.
- Given retained failed storage, when the documented operator procedure is exercised on isolated fixtures, then library boundaries and reclaim-policy limits remain visible and retirement follows confirmed resolution.

## Implementation Notes

2026-11-15: User approved the unchanged draft and directed continuation in this session. Frozen intent is locked. Continuing the same build run; recorded clean-start/baseline gates remain applicable. Implementation started; no commits or pushes.

### Implementation matrix audit

2026-11-15: Parent independently ran the six-row focused audit with `source hack/dev-env.sh; timeout 180 go test -count=1 -v -timeout 120s ./internal/state ./internal/provider -run 'Test(FixtureAbandonmentPersistsStopAndCessationBeforeDependencies|CleanupErrorsRetainObligationsAndStopWriterFirst|MissingOrReplacedFixtureWriterRetainsDependencies|InterruptedHandoffPreservesVerifiedOutput|ObserverRetiresOnlyAfterOperatorResolvesLibraryStorage|RetirementRequiresFreshAbsenceAndConditionalDelete)$'`; exit 0. Evidence: `docs/story-1.7-implementation/matrix-audit.log`.

| Frozen matrix row | Executed passing tests |
| --- | --- |
| Active writer + abandonment | TestFixtureAbandonmentPersistsStopAndCessationBeforeDependencies |
| API failure/restart | TestFixtureAbandonmentPersistsStopAndCessationBeforeDependencies; TestCleanupErrorsRetainObligationsAndStopWriterFirst |
| Replaced resource/stale attempt | TestMissingOrReplacedFixtureWriterRetainsDependencies |
| Verified output awaiting handoff | TestInterruptedHandoffPreservesVerifiedOutput |
| Original gone + retained library storage | TestObserverRetiresOnlyAfterOperatorResolvesLibraryStorage |
| Original gone + obligations resolved | TestObserverRetiresOnlyAfterOperatorResolvesLibraryStorage; TestRetirementRequiresFreshAbsenceAndConditionalDelete |

These component tests supplement the required kind/live runtime gates; they do not substitute for them.

## Plan Change Log

## Review Triage Log

| Finding | Verdict | Evidence and route |
| --- | --- | --- |
| Blind 1: target BootcImage DELETE version | high | Confirmed helper hardcodes v1 while the served API is v1alpha1; first live case fails. Patch: use the object's apiVersion. |
| Blind 2: failed retry cleanup bypasses diagnostic reconciliation | medium | retryAttempt returns cleanup errors before advancing; observer only accepts selected error strings, leaving a still-failed record without the new diagnostic. Patch: reconcile fresh failed state independently of public error string. |
| Blind 3: identity mismatch reported as cessation | medium | All ErrRecovery values map to WriterCessationRequired, including confirmed different resource UIDs. Patch: identify a mismatched recorded resource using fresh reads before selecting the existing bounded reason. Do not change deletion authorization. |
| Blind 4: retained PV on terminating original not selected as diagnosis | low | Confirmed LibraryObligation waits for original absence. The original finalizer/record remain protected and documented operator step 6 explicitly inspects PV/backend obligations; no storage or state is lost. Reject additional branching for simultaneous diagnostic precedence in this low-impact case. |
| Blind 5: kind restoration can be skipped by cleanup failure | high | Diagnostic subprocess timeouts and policy-removal errors escape finally before Helm restoration. Patch nested finally and independent fault-removal attempts. |
| Blind 6: stale-identity harness accepts unrelated diagnosis | medium | Predicate accepts any nonempty cleanupDiagnostic, including a pre-existing deletion error. Patch exact mismatch reason and resource UID assertion. |
| Blind 7: credential payload preservation untested | medium | UID-only snapshots do not detect in-place Secret mutation. Patch in-memory payload comparisons for protected source/default/key and unrelated secrets; never write payloads or fingerprints to evidence. Include tenant namespace. |
| Blind 8: protected secrets skipped by name prefix | medium | Target loop excludes arbitrary credentials-/payload- names without ownership proof. Patch exclusion by exact recorded disposable-resource identities. |
| Blind 9: diagnostic transition stability untested | medium | Syntax tests do not exercise repeated/changed/cleared diagnostic observation. Patch focused lifecycle test including stable and refreshed timestamps. |
| Blind 10: story Agent Record stale | low | Confirmed planning checkpoint text is stale; parent owns required final record synchronization. Patch records after verification, preserving incomplete gates honestly. |
| Edge 1: target DELETE version | high | Same verified endpoint defect as Blind 1; grouped patch. |
| Edge 2: never-started fixture Pod cannot provide terminal container proof | medium | Confirmed never-scheduled or terminal-without-container evidence can remain pending indefinitely. Frozen policy prohibits inventing cessation from absence. Patch explicit bounded recovery diagnosis for unavailable cessation after stop request, test retained dependencies, and document intervention; do not synthesize safe-stop proof or release the finalizer. |
| Edge 3: failed retry missing diagnosis | medium | Same verified control-flow gap as Blind 2; grouped patch. |
| Verification 1: original-PVC annotation/event lifecycle untested | medium | Pre-verified lens evidence accepted: record-only tests cannot detect absent/stale public projection. Patch provider assertions for diagnosis/event, clearance, unchanged population outcome and unrelated annotations. |
| Intent 1: ownership-bounded completion retains obligations | false | Frozen intent expressly preserves library ownership and requires retirement only after all obligations resolve. Automatic deletion of every resource is excluded. |
| Intent 2: permanently absent source does not finish library handoff | false | Frozen contract explicitly preserves admitted work on source deletion and prohibits changing library behavior. Harness source restoration honestly exposes the library prerequisite; permanent-source-absence success is not claimed. |
| Intent 3: fake-client tests are not operational evidence | false | Component scope is explicit; kind and target gates remain required and incomplete, not claimed as passed. |
| Intent 4: new harnesses lack completed acceptance | false | Correct observation of current gate state, not a completion claim. Full final gates and DNS-dependent target run remain outstanding. |
| Intent 5: target readback covers Block/ontap-san only | false | Isolated representative cleanup/runtime acceptance is planned; no universal storage compatibility claim is made. Existing conversion matrices remain separate evidence. |
| Intent 6: credential UIDs do not prove bytes | medium | Same verified gap as Blind 7; grouped patch. |
| Intent 7: generic provider diagnostics lack exact identity | medium | Same verified wrong-UID classification as Blind 3; grouped patch. Unknown/API-uncertain failures remain bounded rather than inventing resource identities. |

| Parent follow-up 1: helper tests outside default discovery | medium | Confirmed make test discovers test/prototype only. Patch move helper tests into that harness and verify normal discovery. |
| Parent follow-up 2: Helm bookkeeping mistaken for protected credentials | medium | Helm upgrades intentionally rewrite existing release-storage Secret payloads; new all-Secret snapshots would report expected bookkeeping as corruption. Patch exclude only exact this-release storage identities using namespace/type/owner/release/revision markers; test similarly named unrelated credentials remain protected. |

| Parent runtime follow-up: replacement probe mounts Lost prime | medium | Pinned lib-volume-populator controller.go:927–969 rebinds the PV and waits for prime ClaimLost before cleanup. The replacement probe mounts that prime and would never terminate. Patch to a storage-free read-only probe; preserve replacement identity/result/dependency assertions. Reviewed kind run gracefully interrupted with restoration; rerun corrected harness. |

| Parent runtime follow-up: startup observer records can starve | high | Live replacement remains protected but its record stays revision 8 with an old diagnosis after restart. Pinned controller-runtime v0.23.0 defaults to priority scheduling: initial-list events get -100, live events get 0, and retries preserve priority without aging. Constant retained-request work can indefinitely starve restart adoption. Patch observer UsePriorityQueue=false while preserving limits/backoff; prove real-handler fairness with deterministic regression, rebuild images and rerun final gates. No metadata probe or trusted-state edit was made. |

| Parent harness follow-up: retired record leaves linked PV unasserted | medium | Runtime harness saved remaining linked PV objects but did not fail if any remained after record retirement. Patch explicit empty-list assertion before success; this proves Kubernetes object absence only, not backend disposal. |

| Parent runtime follow-up: conditional deletion immediately after admission-fault removal fails | medium | Final cleanup-current passed verified-output/readback and running-abandonment cases, then failed the old terminal Pod DELETE immediately after deleting the isolated admission policy/binding. Raw stderr was not retained, so the exact error is unknown. Patch a bounded helper that rereads exact identity/RV and retries only conflicts, disappearance races and the specific injected denial; unexpected errors fail with sanitized categories. Tests cover fresh RVs, replacement rejection, bounded retries and payload-free diagnostics. Exact original release restoration and fault absence verified; full cleanup rerun required. |

| Parent real-API follow-up: injected VAP denial uses Invalid text | medium | cleanup-retry failed closed as unexpected-error. A separate harmless real-API reproduction confirmed kubectl emits `The pods … is invalid: … ValidatingAdmissionPolicy … denied request: isolated cleanup test delete failure`, without `(Forbidden)`. Patch recognizes that exact denial and structured Status reasons, preserving bounded retries/fresh UID+RV checks and rejection of unrelated errors. Corrected helper passed real API withdrawal with a residual denial then successful deletion; diagnostic resources confirmed absent. Full local gate passed; full cleanup rerun remains required. |

| Live VM follow-up: launcher disappears before cessation is saved | high | Live appliance abandonment passed; VM stop removed VMI/launcher before the observer could persist positive cessation. Dependencies correctly stayed retained. Add exact validated launcher retention before Once→Halted and release only after saved positive cessation; keep legacy missing evidence recovery-required. Live run gracefully interrupted; original revision 42 restored and exact values/readiness verified. |
| Live harness follow-up: current chart rejects original pre-reset values | high | Restoration with current schema failed because original release lacks required resetImage. Verified original Helm revision 42 values match saved original, then rollback succeeded. Harness now snapshots original revision/chart and rolls back with exact values/chart checks. |
| Focused blind and edge review: stop intent can prevent delayed launcher discovery | high | Confirmed initial observation may lack launcher/VMI or fail transiently, yet stop intent is persisted. Retention then fails and later reconciliations skip discovery. Patch validated rediscovery while stop intent is pending and actual strategy remains Once; regressions now cover early abandonment and transient discovery failure across restart; blind and edge finding resolved, blind reviewer confirmed correction. |
| Focused verification review: restart after retention but before Halted untested | medium | Add VM update failure after successful retention, restart and retry; verify same VM halts, own finalizer is not duplicated, other metadata survives, and dependencies remain until durable cessation. Implemented; verification reviewer confirmed coverage. |

| Live preservation follow-up: platform-managed Secret rotation invalidates byte-stability assumption | medium | Live run b passed all functional cases and both readbacks, then failed the all-Secrets payload comparison. Exact mismatching identity is unknown because the initial payload map was in memory only. Metadata independently confirms OpenShift pull-secret-controller data rotation on 52 exact SA-owned identities. Preserve strict source/default/key/user-Secret byte checks; allow only .dockercfg rotation for exact initial/final SA ownership, live references, binding annotations and manager field ownership. Save identity-only inventories and safe mismatch categories, never payloads/hashes. Full live rerun required. |
| Focused blind review: rotation owner can change consistently | medium | Original exception discarded SA identity; corrected snapshot retains and compares original SA name/UID. Regression rejects reassignment or SA replacement even with otherwise valid references. Reviewer confirmed fix. |
| Focused blind review: retained credential selections omitted | medium | Corrected protected-name discovery traverses current and prior/output-owner input/observation and retry correction records. Regression keeps retained credentials byte-protected after datasource changes; reviewer confirmed fix. |

| Final retry harness follow-up: normal PV binding progress rejected | medium | Fresh retry restart preserved exact request/prime identities, attempt and deadline but added the newly bound PV identity. Whole-prime snapshot equality incorrectly rejected this. Compare exact namespace/name/UID and preserve any preexisting PV identity; allow only newly observed binding. Focused verifier found no residual issue; synthetic checks reject prime/PV replacement. Full local and retry reruns passed. |

All surviving implementation entries have direct corrections using existing state/diagnostic contracts, without a new public surface or changed ownership/cessation rules. They route to patch. No intent_gap or bad_plan entry; no deferred implementation defect in this pass.

## Verification

Baseline evidence is in `docs/story-1.7-baseline/evidence.json`: clean start, local/race/static/generation/build/Helm rendering, API, integration, credentials, retries and actual Helm lifecycle passed. The combined baseline timed out after API/integration/credentials; original values were restored and remaining retry/Helm suites passed separately. No baseline product fix or destructive recovery occurred.

Final source is reviewed with all four lenses and focused follow-up reviews; every accepted finding is recorded above and corrected. `local-retry-harness-host-final` passed the complete local gate after the final harness correction; `api-vm-reviewed`, `integration-vm-final`, and `cleanup-vm-final` passed on the reviewed controller. The kind cleanup gate proved independent readback, running abandonment, exact replacement preservation, operator recovery and conditional retirement with zero linked PV objects. Evidence: `docs/story-1.7-final/evidence.json` and `kind-result.json`.

`target-cleanup-final` passed the complete live etl7 suite on controller digest `sha256:c90627289021fea2e53a343336f33e0a01c26786ca710414ca65e2dc769cd7fe`: appliance/VM/reset abandonment, datasource absence preserving admitted work, real Block/ontap-san output, independent readbacks across restart, and protected-Secret assertions. The VM launcher was retained through terminal observation before cessation persistence. Platform-managed .dockercfg rotation is narrowly distinguished from protected source/default/key payloads using exact owner identities and live ownership evidence; no Secret payloads or hashes are saved. Exact original Helm revision/chart/values were restored, with independent identity/image/readiness verification. Evidence: `target-result.json`, `target-case-evidence.json`, `target-restoration.json`, and `target-protected-secret-mismatches.json`.

A separate `bootc-story17-final` kind fixture uses the same pinned node/CSI/images with a fresh installation/key to avoid the historical retained-request backlog. The original fixture, registry, credentials and retained data are preserved; its ordinary values and ready rollout were independently verified after graceful interruption of the superseded credential run. Fresh API/integration/cleanup/credential/retry/Helm lifecycle gates all passed. Initial storage image downloads exceeded the first readiness wait; non-destructive readiness retry passed. No existing infrastructure was deleted or replaced.

Earlier failed and interrupted runs remain explicit in the ledger and are not counted as passing gates. All final gates passed. Story Agent Record and sprint mirror synchronized; HEAD remains the recorded baseline. Built, pending human acceptance. All work remains uncommitted for human review; no commits or pushes.
