# Adversarial review — controller-namespace topology update

Date: 2026-11-01

Scope: updated architecture spine AD-2/AD-4/AD-7 and technical design. This is a document consistency review, not a runtime or upstream-source validation.

## Verdict

No new blocking contradiction found in the adopted topology or credential-copy lifecycle. The documents consistently place prime and worker beside the controller, keep original requests in user namespaces, mount the configured default directly, and copy explicit user credentials inward. The updated design does not claim that co-location proves authorization or least privilege.

## Checks passed

- The worker, rather than the PVC, mounts credentials; both mounted resources are local to its namespace.
- Requests in the library working namespace are explicitly excluded.
- Explicit-reference errors cannot silently select the default credential.
- Request cleanup excludes original user Secrets and the shared default Secret.
- Temporary copies use original PVC namespace/UID identity; ownership is checked and user ownerReferences are not copied.
- Success, failure, cancellation, deletion and restart converge on copy cleanup. Cleanup retries API failures and does not depend solely on the library normal-success callback.
- Workers do not inherit the controller identity/token or receive Secret API access; tenant workload mutation in the controller namespace is prohibited.

## Remaining gates, not regressions

1. **Authorization must be implemented, not inferred from the namespace change.** AD-4 and the technical design's Security model retain explicit-reference authorization, default credential eligibility and scoped controller reads as open security work. Test a request referring to another tenant's credential and an image outside the default credential's permitted repository scope before security approval.
2. **Attempt fencing must close the stale-cleanup race.** The technical design, Request lifecycle, explicitly defers attempt fencing. Before worker stories, define how a delayed cleanup for attempt A cannot delete attempt B's new credential copy or allow both workers to write the same prime. Test controller restart between worker termination, copy deletion and retry launch. Request UID alone distinguishes requests, not attempts.
3. **Cleanup evidence and output evidence must survive worker removal.** The design requires stopping workers when attempts end while completion evidence remains an open contract. Before worker stories, define durable evidence sufficient for restart-safe handoff after a successful worker is removed, and retain cleanup discovery until the API confirms deletion. Test a restart at each boundary.
4. **Central resource consumption needs operational limits.** Existing Storage and resources deferral should be measured in the controller namespace: concurrent workers/primes must not exhaust resources required by the long-lived controller. Establish concurrency and resource limits during target-cluster testing.

These gates do not require reversing the adopted placement. They prevent treating resolution of the former topology mismatch as implementation or security readiness.
