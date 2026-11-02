# F5 update — rubric and input consistency review

Date: 2026-11-01

Verdict: PASS for recording the adopted F5 status decisions, with one low-priority wording correction. This is a design-consistency review, not runtime validation or approval of the remaining prototype gates.

## Reviewed inputs

- Architecture spine, especially AD-3, AD-7, AD-8, AD-9, capability map and Deferred.
- Technical design, request lifecycle and Events and persistent request state section.
- Initiative requirements and adopted status contract.
- PRD FR-3, FR-6, FR-9, FR-10 and architecture linkage.
- User direction: events and controller-owned annotations on original PVCs.

## Findings

No critical or high findings in the adopted status contract.

- AD-9 names the original PVC as the per-request status anchor, avoiding collisions between requests sharing a datasource.
- The controller/provider owns its dedicated annotations; workers do not patch PVCs, and Kubernetes retains binding-status ownership. Conflict-aware updates preserve unrelated metadata and reject stale request/attempt updates.
- Provider completion authorizes artifact handoff; consumer success additionally requires the expected populated PV bound to the original PVC with matching claimRef UID. The binding stage remains in-progress.
- Events describe transitions and actionable errors; annotations preserve the latest phase, stage, safe reason, retryability and attempt. Optional percentages cannot establish readiness.
- Annotation metadata is explicitly not trusted for authorization or completion. Restart checks use owned worker/result evidence and actual PV/PVC state.
- The technical design, initiative adoption note and PRD linkage consistently carry the adopted decision. Exact keys/reasons remain explicitly deferred before implementation; converter feasibility and other existing gates remain open.

### Low-priority wording correction

Architecture spine AD-3 heading still reads “Treat output completion as the readiness boundary.” That heading predates AD-9 and can imply worker completion alone means consumer readiness, although its Rule now correctly refers to AD-9. Rename the heading to “Gate artifact handoff on verified output” (keep AD-3 stable). The Rule and technical lifecycle need no semantic change.

## Rubric disposition

AD-9 has stable numbering, adopted status, and Binds/Prevents/Rule. It fixes real cross-component consistency decisions without adding a datasource field or request-status CR. The user decision is captured at initiative altitude; remaining annotation vocabulary and runtime integration details are not falsely reported as implemented. No technology version changed or was revalidated by this review.

Applied: AD-3 heading now reads "Gate artifact handoff on verified output", matching its Rule and AD-9.
