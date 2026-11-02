# F4 update — rubric and input consistency review

Date: 2026-11-01

Verdict: PASS for recording the accepted F4 decisions; the architecture remains draft and F4 is only partially closed pending its named worker-contract decisions.

## Reviewed inputs

- Architecture spine, especially AD-2, AD-3, AD-4, AD-7, AD-8, capability map and Deferred.
- Technical design, source contract, request flow and AD-8 section.
- Initiative Requirements R1–R12, Constraints C1–C8 and adopted retry note.
- User decisions supplied for this update: resolve tags per attempt; pass digest-only source references to workers; new attempts may use changed tags; fresh Pod UID distinguishes attempts; worker success follows successful conversion and PVC output; datasource mutation and file/block integration remain open.

## Findings

No critical or high findings in this update. No contradictory retry rule was found in the reviewed current documents.

- The attempt/request distinction is explicit: the original PVC UID anchors the request; a fresh worker Pod UID identifies an attempt. A controller reconciliation/restart does not silently re-resolve an existing attempt.
- Tag inputs can change image digest on a new attempt; digest inputs stay fixed. Clean changed-digest retries and a single writer prevent incompatible output reuse.
- Completion is tied to the current worker result, with retained pod status or an equivalent durable result. Credential deletion is independent of retaining completion information. No separate evidence file or VM boot is imposed on each request.
- Requirements R4–R6 and R10 remain intact: raw output, persistence, partial-output rejection and safe retries are not weakened. Acceptance VM boot remains a prototype/release requirement, rather than a per-request verification step.
- Remaining decisions are visible and gated before worker stories: datasource edits/replacement, credential rotation, durable state representation and exact file/device mapping/output checks. These are not falsely declared settled by AD-8.

## Rubric disposition

AD-8 is a real cross-component invariant with Binds/Prevents/Rule, stable numbering and adopted status. It controls the controller/worker divergence points at initiative altitude. Existing namespace, credential and product boundaries remain consistent. No technology version was changed; this review does not revalidate existing version pins or converter feasibility. Operational and storage dimensions remain explicitly deferred. Full implementation readiness is not claimed.
