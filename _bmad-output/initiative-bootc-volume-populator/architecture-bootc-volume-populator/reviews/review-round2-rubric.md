# Round 2 — full spine rubric and requirements reconciliation

Date: 2026-11-01. Scope: current AD-1–AD-12 spine, technical design, initiative R1–R12/C1–C8, PRD and addendum. Review only; no source design changes.

## Verdict

Substantially coherent and suitable for scoped prototype work, but not yet a complete contract for independently implementing controller, worker and recovery components. Three acknowledged open design seams remain; compatibility and converter feasibility are separately deferred evidence gates, not new policy defects. No requirement is wholly missing. Accepted uninstall retention, handoff risk, tag resolution per attempt, original-PVC feedback, API identity, and controller preflight/two-volume ownership are preserved.

## Findings

### R2-RUB-1 — High — request authorization is still a policy question, not only a test gate

Evidence: architecture spine AD-4/AD-7; Deferred lines 204 and 206; technical design lines 62 and 147–151; initiative Notes explicitly asks which enforcement policy authorizes explicit Secret reads and default credential use.

Placement prevents exposing the default Secret to tenant pods, but does not say which tenant requests may use which default credential repository permissions or explicit Secret. One implementer can authorize namespace membership while another requires per-requester Secret access; both might claim compliance with “authorize the reference.” The identity against which authorization is evaluated is not fixed. Tests cannot establish a policy that has not been selected. This is the remaining R2/R8/C4 contract, not a reopening of controller namespace placement or accepted credential-copy retention.

Closure: choose the request authorization principal and allowed Secret/repository/default-credential scope before implementing authorization. Then derive enforcement and negative tests. Discuss; retain as explicit security design blocker, distinct from runtime SCC prototype evidence.

### R2-RUB-2 — Medium — retry input mutation semantics still permit incompatible implementations

Evidence: technical design line 115; spine AD-8 and Deferred lines 203/205.

The chosen rule correctly freezes a digest within an attempt and permits tags to resolve again on a later attempt. It does not decide whether retry rereads a changed image field or Secret reference, treats a deleted/recreated source with the same name as the original, or refreshes rotated credentials. API, preflight and retry components can independently choose snapshot versus current spec. This is already acknowledged, not a newly discovered reversal of AD-8.

Closure: settle source UID/spec and credential refresh semantics across attempts, including how a user repairs a terminal failure. Do not impose a request-wide digest freeze; keep the adopted tag behavior. Discuss before worker/retry stories are independently built.

### R2-RUB-3 — Medium — authoritative attempt/result storage must be chosen before splitting recovery and cleanup

Evidence: technical design lines 119, 131–133; spine AD-8/AD-9 and Deferred line 203.

The invariants are good: retain the current successful result through handoff and cleanup, and never trust user-editable PVC annotations alone. Two allowed implementation alternatives remain (retain successful pod versus persist an equivalent result), without one common authoritative record/lifetime chosen. Recovery could expect the pod while cleanup deletes it after persisting a different representation, preventing final readiness reporting after restart. UID-based association of pre-created credentials and scratch also needs to participate in this shared record.

Closure: select the authoritative record and lifetime for accepted source/digest, current pod UID, expected PV and successful result; specify the point at which cleanup may remove it and how restart reconstructs associations. Exact field spellings can follow in a shared internal contract. Discuss before recovery, worker and feedback stories split. This does not require another user-created CR or an external evidence service.

## Rubric

| Criterion | Assessment |
|---|---|
| Named paradigm / altitude | Pass: declarative provider orchestration, request workers, initiative-level boundaries. |
| Real divergence points | Mostly pass; remaining authorization, mutation and durable-state seams above. |
| Rules enforce stated prevention | Pass as invariants; enforcement for AD-4 and representation for AD-8/9 remain unresolved. |
| Deferred items cannot cause divergence | Not yet: three findings distinguish open decisions from experiments. Metadata prefix/reason/ownership keys must also be agreed before producers/consumers, as the document already requires. |
| Technology fit/currentness | Initial baselines explicitly not current/latest or tested. Accepted F9 policy moves verification to implementation; this lens makes no independent current-version claim. |
| Brownfield / parent conformity | No implementation conventions or parent spine supplied; no conflict identified. |
| Requirements coverage | Every R/C covered below; coverage is not proof of test success. |
| Operational/environmental breadth | Pass: Helm, target cluster, storage, recovery, uninstall, compatibility and observability addressed or explicitly gated. |
| Terse spine | AD rules are long, but no correctness defect follows; avoid further expansion by extracting shared internal contracts during implementation planning. |

## R1–R12 reconciliation

| Requirement | Coverage | Remaining closure |
|---|---|---|
| R1 image reference | AD-7/8/10/12 | Schema validation; mutation semantics (R2-RUB-2). |
| R2 scoped credentials | AD-4/7/12 | Authorization policy (R2-RUB-1), security tests. |
| R3 source-to-PVC | AD-1/2/9/10 | Target cluster integration evidence. |
| R4 bootable raw | AD-3/5/6/8 | Explicit F3 prototype/VM boot gate. |
| R5 durable output/readiness/capacity | AD-3/8/9/12 | Output verification and sizing prototype; authoritative result (R2-RUB-3). |
| R6 restart/partial output | AD-3/8/11/12 | Durable recovery record and interruption tests. |
| R7 least privilege | AD-4/5/6 | Explicit feasibility/security evidence gate. |
| R8 request isolation | AD-2/4/7/12 | Authorization policy and negative tests. |
| R9 states/diagnostics | AD-3/9/11/12 | Shared keys/reasons and internal failure encoding before producer/consumer work. |
| R10 retries | AD-3/8/9/12 | Mutation semantics and transient failure tests. |
| R11 Helm lifecycle | AD-5/11 | Accepted uninstall policy; chart defaults and lifecycle tests in implementation. |
| R12 support documentation | AD-5/12 | Evidence-backed matrix and resource envelope before support claims. |

## C1–C8 reconciliation

| Constraint | Coverage |
|---|---|
| C1 target 4.22 | AD-5; tested z-stream matrix deferred explicitly. |
| C2 raw only | AD-3/6/8. |
| C3 privilege gate | AD-4/6; prototype cannot waive prohibition. |
| C4 no credential leakage | AD-4/7/9/11/12; sanitized logs supplementary, unsafe excerpts suppressed. |
| C5 storage matrix | AD-5/12 and evidence-backed storage deferral. |
| C6 measured resources | Storage/resources deferral; no invented SLO. |
| C7 no VM lifecycle | AD-5; boot acceptance tests do not expand product boundary. |
| C8 Go/Kubebuilder | Stack/structural seed and implementation enforcement gate; compatible combination verification accepted under F9. |

## Gates that are not new findings

Least-privilege converter feasibility, VM boot, file/block writing, scratch/output sizing and scheduling, library topology/PV handoff, dependency build compatibility, chart compatibility/default CRD behavior, and release support matrix are explicitly test-driven work. The user accepted their timing. Normal uninstall leaves workers/prime/scratch/temporary copies and accepts interrupted handoff; do not reintroduce drain/cleanup-before-uninstall requirements. F1/F5/F6/F7/F8 policy decisions remain adopted; F2 placement issue is resolved while authorization enforcement remains independently open; F4 remains partially open at the seams above.
