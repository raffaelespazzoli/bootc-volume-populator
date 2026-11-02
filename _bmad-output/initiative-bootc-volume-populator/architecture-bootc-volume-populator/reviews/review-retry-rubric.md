# Rubric review: credential selection and bounded retries

Date: 2026-11-01
Scope: AD-7, AD-8 and AD-13, companion technical design, initiative and PRD/addendum. R2-3 and R2-4 are explicitly deferred by the user and are not reopened in this review.

## Verdict

The update records enforceable selection, mutation and retry policies consistently across the spine and product artifacts, with the two review corrections below applied. Architecture remains draft pending existing prototype and explicitly deferred implementation contracts.

## Findings

1. **Medium — technical design still labels mutation handling open.** In `technical-design-bootc-volume-populator.md`, the paragraph under “Image resolution, retries and completion (AD-8)” ends with “How a new attempt treats edits to the datasource spec, source deletion/recreation or credential rotation remains a separate open decision.” The newly added section and AD-8 settle these policies. Replace that sentence with the settled reread-on-retry and ignore-running/success behavior and refer to AD-13. Disposition: fixed by the parent during review.
2. **Low — retry traceability omits the new governing decision.** The spine coverage-map row for R9/R10 lists AD-1/3/4/8/9 but omits AD-13. Add AD-13 so readers can locate the adopted budget/reopening contract. Disposition: fixed by the parent during review.

## Rubric assessment

- Divergence points: explicit/default/anonymous ordering, invalid-credential failure, per-attempt immutable inputs, refreshed failed-attempt inputs, budget, delays and reopening rules are specified.
- Enforceability: four total budgeted attempts, restart persistence, terminal guards and no-success reopening are testable. An attempt-local credential snapshot expresses the no-reload requirement without copying defaults into tenant namespaces.
- Product consistency: initiative, PRD and addendum reproduce the adopted policies and preserve the two-field source schema. Existing RBAC and registry permissions still apply without an extra default-credential eligibility policy.
- Deferred boundary: trusted state/protocol and failed-prime cleanup remain visibly unresolved with implementation checkpoints. No claim of implementation readiness or successful feasibility validation is introduced.
- Operational envelope: retry persistence/restart behavior is covered at policy level; no dependency-baseline change requiring a new technology verification was introduced by this update.

No critical or high finding in this scoped update.

## Recheck

The parent removed the stale mutation-open sentence and added AD-13 to R9/R10 traceability. Both fixes were verified against the updated artifacts. No remaining finding in this scoped rubric review.
