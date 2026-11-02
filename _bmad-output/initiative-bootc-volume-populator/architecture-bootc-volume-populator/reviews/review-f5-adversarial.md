# F5 adversarial review

Date: 2026-11-01
Scope: AD-9 and the technical design's events and persistent request-state contract.
Verdict: PASS for the adopted design decision; no new blocking findings.

- Status ownership is explicit: controller/provider owns dedicated original-PVC annotation keys; workers do not patch PVCs; Kubernetes owns binding status; library lifecycle events remain library-managed.
- Request identity uses immutable original-PVC UID and namespace. Current-attempt checks and conflict-aware metadata updates prevent stale results and preserve unrelated annotations.
- Editable annotations are explicitly observational, not authorization or sufficient completion evidence. Restart recovery verifies owned results and actual storage state, avoiding a forged succeeded annotation authorizing handoff.
- Successful conversion permits handoff but does not establish user readiness. Succeeded requires verified current-attempt output plus the expected PV bound to the original PVC and matching claimRef UID.
- Shared datasource reuse no longer conflates independent PVC outcomes. Events supplement rather than replace persistent latest-state annotations.

Implementation follow-through remains necessary: exercise observation after library handoff/cleanup; test a stale reconciler, forged annotation, conflicting metadata patch and delayed binding; enforce dedicated-key ownership in controller code (ordinary Kubernetes RBAC does not restrict patch permission to individual annotation keys). These are implementation verification concerns, not additional architecture decisions.

Existing F4 gates remain open: durable attempt/result storage, datasource mutation/credential rotation behavior, and concrete filesystem/block output verification. AD-9 does not resolve them. No runtime implementation or behavior was tested in this document review.
