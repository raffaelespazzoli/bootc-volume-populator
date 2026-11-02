# Epic 1 shared-contract rubric review

Date: 2026-11-02
Verdict: Conditional pass for story decomposition after two small contract clarifications. No critical/high finding; no prototype evidence is required to plan the experiment stories.

Reviewed the current initiative, Epic 1, AD-1–AD-17, technical design, new shared-contracts-v1.md and actual tracked diff, using the PO validation checks and architecture reviewer gate. This is document/refinement review, not implementation closure or technology compatibility verification.

## Essential clarifications

1. **Medium — finish the persisted correction-observation shape.** `shared-contracts-v1.md` trusted-record table specifies `inputObservation` only as prose, unlike the other versioned fields. Its subsequent rule requires explicitly representing missing source/Secret and selected-default changes. Independent implementations could encode absence and configuration changes differently, losing or inventing a corrective-input trigger after restart. Define its JSON fields, presence/missing states, and whether an observation is optional before first preflight; define `cycle.terminal` as a boolean (or an explicit enum) at the same time. This is a technical convention already authorized by AD-14/AD-17, not a new policy decision. Disposition: autofix before marking refinement complete.

2. **Medium — specify the old-attempt cleanup barrier.** The record holds a single `attempt` and a single cleanup object, and requires identities to remain until deletion is verified. Explicitly require confirmation of provider-owned worker/copy/scratch cleanup before replacing those fields for the next attempt/cycle, or provide a retained cleanup-obligation collection. Merely stopping the previous writer does not prevent overwriting the identity of a Secret whose deletion failed. The simplest compatible convention is a cleanup barrier before replacing attempt state; library-owned prime/finalizer retention must not block retries. Disposition: autofix before marking refinement complete.

## Checks passed

- R1–R12 and C1–C8 are retained with parent references and bounded baseline/prototype acceptance evidence; production generalization and release ownership remain in later epics.
- Shared decisions have a single contract home under AD-17, referenced by the initiative and Epic 1. Technical-design supersession explicitly retires earlier open spellings/encoding language.
- API identity, two-field spec, source/claim namespace rule, protected controller namespace, no worker token, authorized credential copying and no fallback remain intact.
- Current-attempt verification precedes provider completion, and expected-PV/claim-UID binding precedes reported success; annotations do not become trusted state.
- Manual recovery for retained library primes/finalizers remains explicit; provider cleanup does not steal library ownership.
- Unproven converter, storage, security and version compatibility are execution/acceptance gates. They do not block writing experiment stories or waive requirements for actual acceptance.
- Platform baseline, fixture tracer, least-certain converter work, later integration and refactor sequencing are identified. Story-set checks (entry completeness, hitl tracer setup, dependency graph and refactor entry) become applicable during slicing; no story list exists yet.
- No implementation, runtime test, support or Epic 1 completion claim is made.

After the two clarifications, the rubric supports `refined: true` for Epic 1. Prototype/security/storage gates must remain explicitly open and the epic remains uncompleted.

## Follow-up disposition

Rechecked 2026-11-02 after the refinement fixes. Both original rubric findings are resolved: the record now declares boolean `cycle.terminal` and the InputObservation shape/absence states/optionality, and provider worker/copy/scratch cleanup must finish before replacing old attempt identities. The atomic consumed-input checkpoint prevents the same observed correction from repeatedly creating cycles after restart. Standalone `restartPolicy: Never` and the bounded container count also make the outcome contract clearer without weakening the attempt budget.

One explicit user policy choice remains pending: credential-content fingerprint comparison versus reopening on every selected Secret revision. The current comparison-policy placeholder and existing metadata-only revision paragraph must be reconciled to the user's selected policy before the contract is described as fully settled. This follow-up does not select either policy or authorize a new key-management mechanism. Subject to resolving that pending choice consistently, the other reviewed contracts pass the decomposition rubric; no additional rubric fixes are required.

## Final author disposition

Final author verification: user approved controller-only keyed content comparison; all comparison-policy placeholders and metadata-revision reopening text replaced. Epic refinement is complete; runtime gates remain open.
