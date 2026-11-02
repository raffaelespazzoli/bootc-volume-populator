# F7 technology review — 2026-11-01

Verdict: PASS for the AD-11 design change. No blocking technology findings. This is a document review, not runtime validation.

Reviewed AD-11, its AD-4/AD-8/AD-9 interactions, and the technical design lifecycle section.

- Soft ownership is correctly expressed as labels/annotations rather than Deployment owner references. Kubernetes distinguishes selectors/labels from garbage-collection ownership. Stable installation identity survives Deployment recreation, while relationship checks prevent treating labels as authorization. Explicit namespace deletion is correctly excluded from retention guarantees. [Kubernetes owners and dependents](https://kubernetes.io/docs/concepts/overview/working-with-objects/owners-dependents/)
- Observing an existing pod's termination status after controller replacement is a sound contract. AD-8 retains the current attempt's successful result, and AD-9 separately checks the expected PV binding; AD-11 does not mistake process success for consumer readiness. Missing logs do not change the success/failure protocol. Pod retention is not an indefinite storage guarantee, so the retained-result/recovery checks still require implementation tests. [Kubernetes Pod lifecycle](https://kubernetes.io/docs/concepts/workloads/pods/pod-lifecycle/)
- CRD behavior is deliberately conditional on chart packaging, with documentation and tests deferred. It makes no unconditional deletion/preservation assertion. Helm documents special lifecycle treatment for CRDs in the `crds/` directory; that behavior must not be generalized to all chart arrangements. No version changes are proposed. [Helm CRD guidance](https://helm.sh/docs/chart_best_practices/custom_resource_definitions/)

Remaining acceptance work: exercise same-version and upgraded controller replacement, reinstall with stable identity, interrupted handoff, resource retention, unavailable logs, and the selected chart's concrete CRD behavior. These are implementation verification gates, not unresolved F7 policy choices.
