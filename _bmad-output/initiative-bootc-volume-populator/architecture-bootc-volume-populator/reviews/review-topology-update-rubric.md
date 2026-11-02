# Topology update — independent rubric review

Date: 2026-11-01

Verdict: the adopted topology and credential direction are consistently expressed in AD-2/AD-4/AD-7 and the technical design. No new critical/high inconsistency found in this update. Keep the architecture draft: this is design reconciliation, not evidence that the existing implementation/security gates have passed.

## Findings

### Medium — reconcile the PRD's still-open credential statements with its architecture linkage

The PRD's section 4.1 and FR-2 still label namespaced Secret references as assumptions; section 9 item 5 asks which references and namespace boundaries are supported; section 10 repeats the assumption. Its new Architecture linkage and adopted AD-7 already settle name-only same-user-namespace references, inward temporary copies, and the default mount. A reader starting with the requirements could reopen decisions that the user has made.

Action: autofix the obsolete assumption/open-question wording, referring to AD-7 for the adopted mechanism and retaining authorization enforcement/default eligibility as open. The brief's earlier credential assumption can be marked superseded by the adopted companion rather than rewriting historical research.

### Low — the PRD still directs a bcvk-first prototype

Section 9 item 1 says to start with bcvk, whereas AD-6 and the updated addendum explicitly supersede that priority with Image Builder. This predates the topology choice but remains an input-reconciliation mismatch in a document touched by this update.

Action: point section 9 item 1 to the current adopted converter direction and preserve the feasibility gate.

## Rubric coverage

- Divergence points: original datasource/PVC remain in the user namespace; prime and worker share the controller/library working namespace; requests there are excluded. Request identity uses original namespace and immutable UID.
- Enforceability: the updated rules specify direct default mounting, authorized inward copies, ownership checks, no arbitrary metadata copying, no worker Secret API/controller identity, and a protected controller namespace. Policy implementation remains an explicit gate.
- Cleanup: both documents require stopping workers and removing temporary copies on success, failure, deletion, cancellation and restart, with retries on API errors; the original/default Secrets are protected. Failure cleanup explicitly does not depend on the library success callback.
- Requirements: R2/R7/R8/C3/C4 remain binding; the namespace decision does not silently waive least privilege or credential isolation. Initiative and addendum reconcile the adopted update.
- Deferred contracts: source/API/status, attempt fencing, output evidence, authorization enforcement, provisioning and converter feasibility remain visible and prevent treating this draft as implementation-ready. They are not newly closed by namespace co-location.
- Operational envelope: namespace protection, provisioning/handoff checks, Helm lifecycle and populated-volume preservation remain covered. Storage/security/compatibility measurements remain open.
- Stable decisions: AD IDs and adopted converter direction are preserved. No parent invariant is weakened by the update.
- Technology: no new version is introduced by this update; fresh technology validation and deterministic lint belong to the other gate checks. This review does not claim runtime verification.

## Applied reconciliation

The parent applied both reported wording fixes: PRD §4.1, FR-2, §9.5 and §10 now distinguish adopted credential mechanics from remaining enforcement gates, and §9.1 uses the adopted Image Builder prototype direction. Brief credential references were aligned as well. No capability acceptance criteria were weakened.
