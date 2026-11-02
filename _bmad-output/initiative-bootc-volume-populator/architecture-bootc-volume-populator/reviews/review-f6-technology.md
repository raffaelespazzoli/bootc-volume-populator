# F6 technology review — 2026-11-01

Verdict: PASS for AD-10 API identity; no blocking findings.

- `bootc-volume-populator.redhat-cop.com` is syntactically a DNS-style API group; no repository-path slash remains in the adopted group.
- `BootcImage`, `v1alpha1`, and `bootcimages` agree between AD-10 and the technical design.
- `bootcimages.bootc-volume-populator.redhat-cop.com` follows the CRD plural.group naming rule; the resource apiVersion is group/version.
- The PVC example consistently uses apiGroup, kind, and name, with no version field, and preserves the same-namespace rule.
- AD-10 explicitly binds generated API types, CRD, registration, controller selection, chart, and examples. No technology or dependency version was changed.

Reference: [Kubernetes CRD documentation](https://kubernetes.io/docs/tasks/extend-kubernetes/custom-resources/custom-resource-definitions/), checked 2026-11-01. This validates the design contract, not generated manifests or runtime registration, which are not implemented by this change.
