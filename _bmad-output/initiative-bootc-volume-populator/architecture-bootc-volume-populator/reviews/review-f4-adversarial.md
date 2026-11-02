# AD-8 adversarial review

Reviewed the current architecture spine and technical design on 2026-11-01 against the accepted F4 discussion.

## Verdict

No actionable regression found in this update. This is a scoped consistency review, not implementation or prototype approval.

- Per-attempt resolution preserves the user choice: tags may resolve differently on a new attempt, while an existing attempt retains its digest through reconciliation/restart. Workers receive digest-qualified references.
- Request PVC UID and fresh worker Pod UID distinguish requests and attempts. The single-writer rule and stale-result/cleanup restrictions prevent an earlier attempt from authorizing a newer handoff or deleting newer credentials.
- Changed-digest retries must discard incompatible partial output; completed output remains protected.
- Completion uses the current worker's successful result after verified persistent output. The result is retained until handoff or persisted before worker deletion, independently of temporary credential cleanup.
- Secret copies are cleaned up on success, failure and abandonment/recovery paths; cleanup failure remains retryable. Default and original Secrets are preserved.
- Datasource mutation/replacement, credential rotation, durable result storage and concrete output mapping/checks remain explicit open decisions. The documents do not claim these are settled or claim that a raw-output flag proves block-PVC support.

## Implementation sequencing note

The lifecycle creates a credential copy before the worker Pod UID exists. Implementation must attach/record that UID once the Pod is created, with recoverable ownership before that point. This is compatible with the existing restart-safe cleanup and attempt-binding invariants; it does not require a new architecture decision or an alternative attempt identifier now.
