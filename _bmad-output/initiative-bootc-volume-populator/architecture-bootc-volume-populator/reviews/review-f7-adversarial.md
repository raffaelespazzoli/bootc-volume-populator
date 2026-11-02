# F7 lifecycle update — adversarial review

Reviewed AD-11 and related AD-4, AD-8, AD-9 rules against the technical design on 2026-11-01.

No new actionable contradictions found. The update explicitly preserves the existing success and PV-binding contracts across upgrades, qualifies cleanup with the uninstall exception, retains dynamically created resources without garbage-collecting Deployment ownership, and requires relationship checks beyond soft markers during recovery. Failure log excerpts are bounded, sanitized, optional, and not a success protocol.

The accepted uninstall/handoff and retained-credential risks were not reopened. Concrete Helm CRD behavior, stable installation identity configuration, and recovery mechanics remain explicitly deferred implementation checks; this review does not validate their implementation.
