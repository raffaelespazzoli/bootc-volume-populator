# Credential and retry update — technology reality check

Date: 2026-11-01
Scope: AD-7, AD-8, AD-13 and matching technical design; existing pinned library baseline only.

## Result

The adopted policies are technically coherent with the inspected `lib-volume-populator` v3.2.0 provider callback flow. The stale sentence identified during review has been aligned by the author; no outstanding finding or additional technology choice is needed for these decisions.

- **Resolved during review:** the paragraph under “Image resolution, retries and completion (AD-8)” no longer calls datasource edits, source replacement and credential rotation between attempts an open decision. It now references the accepted AD-8/AD-13 reread-on-retry policy.
- **Provider retry guards are necessary and correctly specified.** In `/tmp/architecture-lib-controller.go`, lines 809–831 invoke population callbacks and return errors for callback errors or incomplete results. Library reconciliation therefore cannot itself enforce the proposed three-retry application budget. AD-13 correctly distinguishes polling from attempts and requires persisted count, next eligible time and terminal guard. Return values must continue preventing handoff for terminal failures; terminal does not mean completion.
- **Default credential rotation is addressed at consumption.** Direct mounting of the default Secret alone would not freeze the worker's credentials. The explicit attempt-local snapshot/no-reload rule permits the chosen direct mount while maintaining running-attempt isolation. Snapshot creation and controller/worker preflight consistency remain implementation validation obligations, not evidence already supplied by the design.
- **User-deferred work remains deferred.** R2-3 trusted persistence/failure protocol and R2-4 failed-prime cleanup are not treated as resolved by this review. No new finding reopens them. Source deletion can stop library progress before callbacks (local source lines 661–672); the current accepted recovery limitations still apply.

Validation: document/source inspection only. No cluster, worker or integration tests run; pinned baseline feasibility gates remain unchanged.
