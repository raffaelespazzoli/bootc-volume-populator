# Recovery adversarial review

Reviewed: 2026-11-02. Scope: architecture AD-14–AD-16 and the corresponding technical-design recovery contracts, against the existing AD-8/AD-9/AD-11/AD-13 rules and local v3.2.0 controller source at `/tmp/bootc-populator-v3.2.0-controller.go`. This is static design review, not runtime validation.

## Verdict

The selected direction is coherent: an internal controller-written record, conservative outcome handling, and explicit manual recovery for library-owned failed storage preserve the accepted product boundary. The findings below record the initial review. A subsequent read verified that finding 1 and the success-persistence portion of finding 3 were corrected during review. Initial-admission policy and the noncircular cleanup-obligations clarification remain required before independent implementation. They do not require a library patch, a new public API, or automatic failed-prime deletion.

## Required clarifications

### 1. Scope reservation-before-creation to provider-owned attempt resources

**Addressed during review:** AD-14 now limits the ordering to provider-owned worker/credential/scratch creation and explicitly allows the library to have provisioned the prime first.

- **Location:** AD-14 and technical design, Trusted request state: “Record the reservation before resource creation.”
- **Trigger:** An implementer places reservation logic in `PopulateFn` and assumes no request resource exists before it runs.
- **Evidence:** v3.2.0 creates the prime at controller.go 748–785, adds the original-PVC finalizer around 790–795, and only then invokes the provider at 809. The provider is not called until the prime has a volume name.
- **Consequence:** The unconditional ordering cannot be implemented by the proposed callbacks. Recovery may misclassify an ordinary newly provisioned prime with no request record as corrupt/lost state, or implementation may silently add unsupported orchestration around the library.
- **Guard:** State that reservation precedes controller preflight budget consumption and provider-owned worker/scratch/credential creation; library prime creation/finalizer attachment may precede it. Explicitly define how an ordinary library-created prime enters the request record. Do not claim provider preflight gates prime provisioning unless a separately validated integration actually does so.

### 2. Distinguish initial state creation from missing-state recovery

- **Location:** AD-14 and technical design, Trusted request state: reconstruct missing records conservatively, never assume a fresh budget.
- **Trigger:** A callback sees a PVC and no ConfigMap. This is the normal first observation, but can also follow record loss after preflight-only failures; there may be no worker evidence in either case.
- **Consequence:** Independent implementations can either permanently block every new request or reset exhausted budgets by treating every absent record as first use. Merely inspecting annotations cannot close this ambiguity because they are explicitly untrusted.
- **Guard:** Make the initial-admission versus lost-record policy an explicit shared prerequisite. Define what trusted evidence permits initial creation, and document that absence alone cannot prove an unused retry budget. When the states are indistinguishable, require operator-directed recovery under the accepted conservative policy. Include tests for first admission, preflight-only exhaustion followed by record loss, and the preexisting library prime from finding 1.

### 3. Define the noncircular success/cleanup persistence order

**Partially addressed during review:** AD-14 now requires durable success and expected-PV recording before returning true from `PopulateCompleteFn`; API-write failure blocks handoff. The callback-obligations exclusion below still needs an explicit contract.

- **Location:** AD-14 result retention, AD-16 `PopulateCleanupFn`, technical design conversion success and post-callback binding observation.
- **Trigger:** Provider completion returns true, the library changes the PV claimRef, and cleanup subsequently runs. AD-14 requires durable result persistence before worker deletion; AD-16 blocks cleanup for outstanding obligations but does not enumerate which obligations are provider-completable at that stage.
- **Evidence:** Library ordering is completion callback at 818, PV handoff around 932–958, wait for prime ClaimLost around 965–971, provider cleanup at 980–986, then prime deletion and finalizer removal at 1000–1011.
- **Consequence:** A cleanup implementation that waits for its recorded prime/finalizer obligations to disappear prevents the library operations that would discharge them. A result observer implemented only through callbacks loses progress after handoff. Both are plausible interpretations of a general obligations field.
- **Guard:** Explicitly exclude library prime/finalizer removal and final user-facing reporting from the obligations that block `PopulateCleanupFn`. Require the callback to persist accepted current-attempt evidence before deleting its worker, complete provider-owned cleanup, and return; the independent observer then tracks library cleanup and final binding. Persisting accepted success before returning `complete=true` is a simpler sufficient rule and should be preferred if compatible with the selected state machine. Test crashes between these exact transitions.

## Shared-contract prerequisites already acknowledged by the documents

These are not additional architectural objections. Preserve them as concrete implementation gates rather than filling them with independent guesses:

- **Reservation recovery:** define a pre-Pod reservation identifier, deterministic resource creation/adoption, immutable UID binding, and conditional state transitions. A Pod UID cannot identify a reservation before Pod creation; a lost create response must not create a second writer. Exercise concurrent callbacks and controller takeover.
- **Outcome acceptance:** require explicit success outcome plus successful designated conversion-container exit and validated attempt/prime/PV association. Specify handling for failure-message/zero-exit contradictions, truncated messages, absent results, unsupported versions, and positively identified infrastructure failures. Persist the controller's synthesized fallback outcome as well as valid worker outcomes before deleting diagnostic evidence. Never promote a stale result or parse logs into an outcome.
- **Retained-prime retry:** identify the exact prime and PV to reuse, confirm the previous writer stopped, validate that neither is terminating or handed off, and reset only unverified partial output under the supported file/device contract. An unusable retained prime must lead to intervention, not a competing prime or apparent success. Retain verified output through a pending or interrupted handoff.

## Paths that pass static review

- Terminal failure does not fabricate success to reach cleanup.
- Failed-prime and library-finalizer retention is explicit and consistent with unmodified v3.2.0 early returns.
- Original-PVC deletion is not incorrectly presented as guaranteed cleanup when datasource/storage preconditions fail.
- Provider-owned credential/scratch cleanup proceeds independently of the library callback, with writer termination and identity checks.
- Record retention covers request lifetime, terminal states and normal uninstall/reinstall; no Deployment ownership is introduced.
- Unsupported/malformed worker results cannot establish success; transient fallback requires positive infrastructure evidence.
- User annotations remain projections and cannot authorize success or retry-budget recovery.

No implementation, prototype, or security gate is marked passed by this review.

## Final recheck disposition

Re-read the current AD-14–AD-16 text and all three matching technical-design sections after the author's corrections. **Pass for the adopted architectural direction; no essential review fix remains.** The initial findings above are historical and are now addressed:

1. Reservation ordering explicitly covers provider-owned resources and allows the library-created prime to precede it.
2. Initial admission now binds a protected prime admission marker to the record UID before preflight budget consumption or provider work. Missing/mismatched referenced records enter recovery; ambiguous evidence requires intervention. Bound populated PVCs cannot be admitted as fresh requests after prime removal. This closes the identified preflight-only record-loss reset path without trusting user annotations.
3. Accepted success and expected PV are durable before `PopulateCompleteFn` returns true. Cleanup waits only for provider-owned writer/copy/scratch obligations; library prime/finalizer removal and final reporting are explicitly tracked independently after callback completion.

The matching paragraphs agree across both documents. Shared schemas, reservation identifiers and conditional transitions, exact first-admission evidence checks, result/category decoding, and safe retained-prime reset remain explicitly gated implementation work. Test interruption between record creation, marker publication and budget charging; test record loss with a surviving marker and ambiguous loss of multiple evidence objects. These tests validate the approved conservative policy rather than permit implicit fresh-budget recovery.

This disposition is a static architecture recheck only. It does not claim implemented behavior, passing tests, target-platform support, or security approval.
