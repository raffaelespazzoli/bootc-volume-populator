# Retry-policy adversarial review

Reviewed AD-7, AD-8, AD-13 and their technical-design counterparts on 2026-11-01. Scope: contradictions introduced by the accepted credential selection, input-change and bounded-retry decisions. R2-3 and R2-4 remain explicitly deferred and were not reopened.

## Finding

- **Medium — stale open-decision statement.** `technical-design-bootc-volume-populator.md`, “Image resolution, retries and completion (AD-8)”, still says datasource edits, deletion/recreation and credential rotation on new attempts remain open. AD-8 and the new “Credential selection, input changes and bounded retries” section settle these behaviors. Replace the stale sentence with the adopted reread-on-retry rule so implementers do not treat a decided policy as discretionary.

## Assessment

Otherwise the changed policy is internally consistent: explicit/default/anonymous credential precedence does not silently fall back after invalid configured credentials; running attempts consume a credential snapshot; verified output proceeds to handoff; retries read current inputs; the bounded budget persists across restart; input changes within a retry sequence do not reset it; successful requests never reopen. Persistence representation and failed-prime cleanup remain acknowledged deferred implementation contracts.

## Resolution

Rechecked the changed paragraph after parent revision: it now explicitly requires fresh source identity/spec and credential selection under AD-8, bounded by AD-13, and ignores changes for running/successful requests. The finding is resolved. No remaining blocking contradiction identified within this review scope.
