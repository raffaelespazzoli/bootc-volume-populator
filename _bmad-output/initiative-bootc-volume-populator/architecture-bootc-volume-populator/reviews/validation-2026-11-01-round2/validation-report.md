> **Decision update — 1 November 2026:** R2-1 credential selection and R2-2 input-change/retry policy are adopted in AD-7, AD-8 and AD-13. R2-3 and R2-4 are explicitly deferred by the user, not resolved. R2-5/R2-6 and prototype gates remain follow-ups. The findings and fingerprints below describe the original review snapshot, not the updated documents.

# Architecture review — round 2

**Verdict: Coherent for focused prototype work; no new topology conflict. Four shared contracts remain to settle before independently implementing the affected components.**

Round 2 · 1 November 2026 · current AD-1 through AD-12. Three fresh independent reviews covered the full spine, technical design and requirement alignment. All R1–R12 and C1–C8 have architectural coverage; this is not a claim that implementation acceptance tests have passed.

Structural lint: PASS, zero findings. No build, target-cluster, conversion, VM boot or Helm tests ran. F9 policy was recorded before this review; no other architecture decisions were changed during validation.

Triage: one High, three Medium, two Low. These are planning findings, not demonstrated deployed vulnerabilities.

## R2-1 · High — Define who may use which credentials

Location: AD-4, AD-7, AD-12; Deferred credential enforcement.

The former default-Secret exposure into tenant namespaces is fixed. A separate policy is still open: does authority come from namespace membership, an administrator grant, or requester permissions? Which repositories may use the default credential? Two controllers could enforce different entitlements while both claiming to authorize a request.

**Next:** Choose the authorization principal and default-credential eligibility model before implementing enforcement. Registry endpoint/credential scoping follows that model. This does not reopen inward Secret copying.

Owner / timing: Architecture/security; before credential implementation.
Reviewer coverage: Rubric 1; adversarial A1.

## R2-2 · Medium — Define input changes and recovery from terminal failure

Location: AD-3, AD-8; Deferred worker/API contract.

Per-attempt tag re-resolution is settled. What remains is whether retries use datasource edits, replacement source UIDs, or rotated credentials, and what allows a terminally failed request to try again. The pinned library calls PopulateFn repeatedly and requeues incomplete/error outcomes; its callback interface has no separate terminal result.

**Next:** Specify source/credential mutation semantics and the durable terminal guard plus reopening trigger. Keep the agreed distinction between an existing attempt and a new attempt. Exact backoff numbers can be implementation settings.

Owner / timing: Architecture/engineering; before API/provider/worker split.
Reviewer coverage: Rubric 2; adversarial A2; technology T2.

## R2-3 · Medium — Select the shared attempt/result record and failure protocol

Location: AD-8, AD-9, AD-11, AD-12.

The invariants are sound: only current-attempt success permits handoff, results survive cleanup, annotations are not trusted proof. The retained-pod versus durable-equivalent choice and retention lifetime remain unselected. Worker failure categories also need compatible handling when a result is old, missing, unknown or lost to a crash/OOM.

**Next:** Choose the trusted current-attempt/result representation and persistence/deletion ordering before independent controller, worker and cleanup implementation. Define a small versioned or otherwise compatible failure contract and safe unknown/missing-result fallback; do not parse logs or mistake missing evidence for success.

Owner / timing: Architecture/engineering; before independent worker/recovery work.
Reviewer coverage: Rubric 3; adversarial A3/A4.

## R2-4 · Medium — Assign failed-prime and finalizer cleanup responsibility

Location: AD-1, AD-4, AD-11, AD-12; pinned library syncPvc.

Independent Secret cleanup and scratch cleanup are documented. Ownership of failed output-prime/PV and original-PVC finalizer handling needs a precise boundary. In v3.2.0, source lookup precedes cleanup, and callback errors/incomplete results return before normal cleanup. A missing datasource can therefore prevent reaching the normal library cleanup path. This is not a claim that recovery is absent: AD-11 already accepts manual intervention for missing inputs.

**Next:** State what automatic cleanup may do versus what is deliberately left for manual recovery, particularly for the prime/PV/finalizer. Verify the selected library path and preserve completed output. Do not require drain-on-uninstall; that risk was explicitly accepted.

Owner / timing: Architecture/engineering; before cancellation/failure cleanup work.
Reviewer coverage: Technology T1; adversarial A5.

## R2-5 · Low — Decide aggregate resource admission before pilot use

Location: AD-12; storage/resource gates.

Sizing each request does not limit total concurrent workers, scratch claims or output allocations in the shared controller namespace. The prime may be allocated before provider preflight. Reviewers suggested a shared admission/budget policy; this is an operational follow-up, not a new blocker to prototype work.

**Next:** Choose platform quotas, bounded concurrency/admission, or an explicitly trusted-tenant operating model before multi-tenant pilot use. Derive numerical limits from measurements. Parent triage lowers adversarial Medium to Low because this is pilot-operating policy rather than a new contradicted requirement.

Owner / timing: Platform/engineering; before shared pilot.
Reviewer coverage: Adversarial A6; parent triage.

## R2-6 · Low — Complete capability-map references

Location: Capability to Architecture Map.

The prose includes AD-12 credential and capacity validation, but several affected capability-map rows still omit AD-12. Earlier F10 also noted indirect C6/C8 traceability. This does not change the design semantics.

**Next:** Add the missing references during the next document update; no new product decision needed. Validation intent leaves the spine unchanged beyond the authorized F9 policy recording.

Owner / timing: Architecture; next document update.
Reviewer coverage: Carried F10; parent consistency check.

## Accepted evidence gates

- F3: prototype the restricted worker, image staging, raw output, durability and VM boot.
- AD-12: measure scratch/output sizing and validate storage topology and Image Builder file/device mapping.
- F9: verify pinned build dependencies at scaffold time and platform/worker/Helm combinations before support claims.
- AD-11: test adoption, retention and recovery without reversing accepted uninstall risks.

## Earlier findings

- **F1: Resolved.** Controller-namespace prime and worker placement matches the pinned library.
- **F2: Original exposure fixed; policy remains.** No outward default-Secret copy. R2-1 isolates the still-open authorization policy.
- **F3: Accepted prototype gate.** Least-privilege Image Builder conversion, durability and VM boot remain unproven.
- **F4: Partially resolved.** Per-attempt digest and worker identity adopted; R2-2/R2-3 retain narrower open contracts.
- **F5: Resolved at design level.** Original-PVC events/annotations and bound expected-PV readiness adopted.
- **F6: Resolved at design level.** BootcImage API identity adopted.
- **F7: Resolved at design level.** Retention on uninstall and handoff risk accepted. R2-4 concerns active-controller failure cleanup, not a reversal of uninstall policy.
- **F8: Resolved at design level.** Controller preflight and two-volume responsibilities adopted. Sizing and builder path mapping still need tests.
- **F9: Policy accepted.** Initial version baselines; compatibility checks during scaffolding/prototype/release. No demand to use latest releases.
- **F10: Editorial follow-up.** Remaining traceability cleanup is R2-6.

## Review evidence

- [Round-two rubric review](../review-round2-rubric.md)
- [Round-two technology review](../review-round2-technology.md)
- [Round-two adversarial review](../review-round2-adversarial.md)
- [Pinned library source: source lookup and callback/cleanup ordering](https://github.com/kubernetes-csi/lib-volume-populator/blob/v3.2.0/populator-machinery/controller.go#L615)

## Reviewed source fingerprints

- `architecture-bootc-volume-populator.md`: `d56f1a1dee1ddc947d99b1d2e8b67d65f3e55d4925722b28feb2f847efbe45a6`
- `technical-design-bootc-volume-populator.md`: `bebbaaff81f0c78a8a1943ec612abe1adea7ae8d0aa7f2e4f06bef5200e65f78`
- `.memlog.md`: `ef3df0c8200dd7bfea13f7282f4bf24092fae7564ffe3bb17a1457ce1e480faa`
