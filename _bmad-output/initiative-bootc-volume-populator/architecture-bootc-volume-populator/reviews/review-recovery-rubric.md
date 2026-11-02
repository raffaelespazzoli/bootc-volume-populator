# Recovery decision rubric and source-preservation review

Date: 2026-11-02

Verdict: **Pass on adopted policy and scope; reconciliation fixes required before calling all companions aligned.** This is a document review, not implementation or prototype validation.

## Scope and evidence

Read the complete current architecture spine, technical design, initiative, four epic documents, parent PRD and PRD addendum. Reviewed against the six user-approved recovery directions and the subsequent explicit selection of unchanged-library cleanup option 2 supplied with this review task. These are preexisting untracked planning files; this review does not claim a Git before/after diff or runtime test evidence. The library source citation in the spine was treated as recorded design evidence, not independently revalidated by this rubric review.

On the coordinating agent's subsequent instruction, replaced only the identical obsolete R2-3/R2-4 deferral paragraph in the parent PRD and addendum with the adopted AD-14–AD-16 direction, including unchanged-library manual recovery limits. No functional requirement, constraint, success metric, historical research or other paragraph was changed. The findings below describe the reviewed snapshot; the coordinating agent is reconciling the epic findings separately.

## Required fixes

1. **P2 — Remove active instructions to revisit already adopted policy.** `tickets/epic-prove-population-path/epic-prove-population-path.md:17` still orders an explicit revisit of R2-3/R2-4 before prototype implementation, and its acceptance row at line 71 still says “After R2-3/R2-4 are explicitly resolved.” `tickets/epic-authorized-population/epic-authorized-population.md:17` and `tickets/epic-recover-population/epic-recover-population.md:52` retain equivalent prospective resolution gates. These are active descriptions/acceptance/dependency statements, not merely preserved decision history, and conflict with the new adopted-policy text. Replace them with the actual remaining gates: define shared AD-14/AD-15 schemas and vocabulary, apply AD-16, and validate the integration. Keep the old decision history if clearly superseded; do not delete evidence of the prior user deferral.

2. **P2 — Propagate the new durable record into lifecycle acceptance.** `tickets/epic-supported-operations/epic-supported-operations.md:26` explicitly enumerates retained runtime resources but omits the AD-14 ConfigMap. Neither that acceptance bullet nor the recovery epic's “Done when” list requires request-lifetime retention, deletion only after request deletion plus confirmed cleanup, or continued retention for unresolved prime/finalizer obligations. Add these to the relevant acceptance checks, including uninstall/reinstall and missing/inconsistent record cases. Otherwise the chart/recovery handoff can pass the listed lifecycle evidence while losing the very retry/terminal/completion state AD-14 introduced. This adds evidence for an adopted contract, not new scope.

## Rubric results

| Criterion | Result | Evidence |
| --- | --- | --- |
| User decision fidelity | Pass | AD-14 justifies the conditional ConfigMap choice with pre-worker failures and post-worker results. Conservative reconstruction, no fresh budget from missing state, and operator intervention are explicit. |
| Worker outcome boundary | Pass | AD-15 uses a versioned bounded structured termination result; controller owns retry classification; missing/malformed/unknown results never establish success; logs are diagnostic only. |
| Cleanup ownership | Pass | AD-16 explicitly keeps the library unchanged, separates provider workers/copies/scratch from library prime/PV/finalizer ownership, and rejects false success, forced finalizer removal and automatic original-PVC deletion. |
| Accepted limitation | Pass | Failed prime/finalizer retention and operator intervention are explicit, including deletion paths blocked by missing datasource/storage prerequisites. Reinstall does not promise reclamation. |
| Completion and retention safety | Pass at policy level | Current attempt identity, persisted outcome before worker deletion, expected PV binding, no overwriting verified output, and unresolved obligations retaining the record are stated. Detailed schemas and enforcement remain implementation gates. |
| Parent source preservation | Pass | Initiative R1–R12 and C1–C8 remain intact. Epic 1 reproduces parent requirements/constraints and retains its bounded prototype responsibility; production and release ownership remain in later epics. |
| Scope | Pass | No new datasource fields, request-status CR, VM lifecycle, library fork, backend disposal guarantee, or privilege waiver appears. Internal ConfigMap state is within the approved decision. |
| Document consistency | Needs fixes | Active obsolete policy gates and incomplete lifecycle acceptance propagation are listed above. Historical deferral notes are explicitly superseded and are acceptable as history. |
| Prototype honesty | Pass | Architecture/design remain draft; epic `refined: false` is retained; kind fixture proof is distinguished from real conversion and target-cluster security/boot evidence. |

## Minor editorial observation

The technical-design front matter still says `updated: 2026-11-01` although its new recovery section is dated 2026-11-02. Update the date when reconciling. Adding AD-14–AD-16 to the capability map and the internal record to component illustrations would improve discoverability, but the normative prose already establishes the contract.

## Remaining gates preserved

No approval is inferred for implementation, passing tests, supported platform combinations or a completed prototype. Shared record/result schemas, annotation/reason/ownership conventions, library integration checks, actual output validation and the target OpenShift least-privilege/conversion/VM-boot gates remain open. The review does not recommend reopening the user's chosen policies merely to settle their implementation details.
