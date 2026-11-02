# Epic 1 shared-contract adversarial review

Reviewed 2026-11-02 against shared-contracts-v1.md, AD-1–AD-17, technical design and epic-prove-population-path. Planning review only; no implementation or platform validation.

## Essential findings

1. **P1 — Corrective-input observation is still an unspecified wire contract.** `shared-contracts-v1.md:75,81` describes `inputObservation` in prose rather than defining JSON fields and absence/error states. The accepted `input` cannot substitute for it when preflight fails before source/credential resolution. Two independent recovery implementations can encode a missing Secret differently, or update “last examined” before durably reopening and thereby consume the correction without granting its new cycle. Define the exact source/spec/credential-selection observation, distinguish absent/unreadable/not-yet-observed, and define the atomic comparison-and-consumption checkpoint. Require restart fixtures for failed preflight, missing-to-present input, a correction consumed during automatic retry, and terminal reopening exactly once per observed change.

2. **P2 — Metadata-only credential reopening expands the adopted correction policy.** `shared-contracts-v1.md:81` explicitly allows any selected Secret resourceVersion change, including metadata-only updates, to reopen terminal requests with a fresh budget. AD-13 instead says a relevant datasource or selected-credential configuration change reopens the request. A label-only update or metadata reconciler can therefore repeatedly fund unchanged failing conversions. This is not a contradiction for active cycles or success (both are explicitly protected), but it is a policy choice requiring alignment: either explicitly adopt any Secret revision as a conservative correction signal in AD-13 and document/test the operational consequence, or define a credential-relevant change test without persisting credential material. Do not present the broader rule as merely an encoding detail.

## Boundaries that held

- Current line 79 blocks replacing the singular attempt/resource references until provider cleanup is confirmed, so API cleanup failures cannot silently lose prior-attempt ownership debt.
- Monotonic attempt sequences survive fresh cycle ordinals; worker UID plus digest/prime/PV matching rejects stale outcomes. Result persistence precedes successful callback return, and final binding checks remain separate.
- Missing state behind an existing prime witness does not grant a fresh retry budget. Unknown state/result versions fail closed. Bound originals are excluded from fresh admission.
- AD-16 intentionally retains failed library storage/finalizer obligations and permits manual recovery. This accepted limitation is not a defect to fix with provider deletion, fake success or a library patch.
- Converter flags, raw-output validation and least-privilege feasibility remain explicit experiments; they are not missing prerequisites for writing the experiment stories.

Address findings 1–2 before declaring the shared recovery contract closed for independent consumers. No stories or implementation changes were made by this review.

## Final-change disposition

Re-reviewed the user-approved keyed-content comparison revision on 2026-11-02. Finding 2 is resolved: resourceVersion and metadata are excluded from correction detection, while keyed content/type changes are explicit. The controller-only immutable installation key, retention, key-check mismatch handling and no-reset rule preserve the intended budget boundary. Finding 1 is substantially resolved by the exact observation object and atomic consumption checkpoint. Standalone Never-restart workers and bounded container count also remove ambiguity about in-Pod retries and outcome-message allocation.

**One narrow clarification remains before pass:** the source observation currently says UID/spec fields are present only when “read and validated.” Retain schema-readable UID/image/pullSecretName even when semantic image validation fails; otherwise two different invalid image values can collapse to the same `invalid` projection and the documented invalid-but-readable correction behavior cannot be implemented consistently. State explicitly that structural readability, not successful canonical/preflight validation, controls retaining these fields. No new architecture choice or implementation is needed.

This disposition reviews contract correctness, not runtime HMAC, Kubernetes allocation, converter or platform evidence. No deliverable edits were made by the reviewer.

## Final author disposition

Final author verification: typed source UID/spec retention on semantic failures is explicit; unavailable or structurally unreadable fields alone are omitted. All reported findings addressed.
