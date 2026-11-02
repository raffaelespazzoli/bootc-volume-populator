# Least-Privilege and Security Review — Bootc Volume Populator

## Verdict

The PRD correctly makes least privilege a release gate, excludes secret disclosure, and preserves conversion feasibility as an unresolved prototype decision. It is not yet safe to hand to implementation planning as a closed security contract: the privilege exception language conflicts with the counter-metric, and key acceptance boundaries for the security profile and request-scoped access remain underspecified. This is suitable as a draft for architecture discovery if the conversion feasibility question remains an explicit blocker.

## Findings

- **[high] FR-7 and SM-C1 disagree on whether privileged execution can be approved** (§4.3, §8). FR-7 permits privileged containers, host namespaces, or host paths after an explicitly approved security review; SM-C1 says any requirement to run the populator privileged blocks release. A team cannot tell whether the review may grant an exception or only evaluate the denial. *Fix:* Align the rules. Given the stated least-privilege constraint, make the prohibited profile categorical, or define a narrow exception policy and update the counter-metric to match.

- **[high] “Least privilege” has no measurable acceptance boundary yet** (§4.3 FR-7; §5 Security; §9 question 1). FR-7 asks for a documented justification of each service-account permission, setting, capability, mount, and device access, but does not identify the minimum profile or how it is validated on OpenShift Virtualization 4.22. “Only the permissions ... required” is a goal, not a pass/fail test. The addendum confirms the public docs do not establish a pod profile for any conversion option. *Fix:* Keep the converter choice open, but define the prototype gate artifacts: tested OpenShift/SCC context, rendered security context and RBAC, explicit denied access checks, and a named security approver. State which privilege classes are categorically disallowed.

- **[medium] Request-scoped Secret/PVC isolation is asserted without a verifiable tenancy boundary** (§4.3 FR-8; §4.1 FR-2). “Cannot read unrelated Secrets or write to unrelated PVCs” is not directly testable until namespace scope, supported Secret reference rules, and the identity used by the converter are defined. FR-2 assumes a namespaced Secret, while the OpenShift-specific API contract is still open. *Fix:* Define the supported namespace and reference boundary and add negative acceptance cases for cross-namespace Secret and PVC access. If cross-namespace references are out of scope, state that explicitly.

- **[medium] Credential-leakage coverage is split across requirements** (§4.1 FR-2; §4.4 FR-9; §5 Security). FR-2 excludes credentials from status, events, and logs, while FR-9/NFRs also exclude other secret material from status/events/logs and generated artifacts. It is not clear which other secret-bearing surfaces (for example, pod environment, generated manifests, or image metadata) are in scope. *Fix:* Consolidate one testable no-secret-disclosure requirement covering all product-controlled output and transient artifacts; ensure diagnostics can name the failing registry without exposing credential values.

- **[medium] The volume-populator contract is referenced but its failure/ownership behavior is not closed** (§4.1 FR-3; §4.4 FR-9/FR-10; §9 question 5). The PRD requires conformance to the Kubernetes Volume Populators and Data Sources framework and calls out `dataSourceRef`, but does not yet say which source resource owns status, what identity performs population, or how retryable versus terminal failures map to Kubernetes conditions. These are architecture-level details, but they affect authorization and secret scope. *Fix:* Keep the schema in the open question, then make the architecture handoff resolve status ownership, service-account scope, and retry/error mapping before implementation stories are approved.

## Positive evidence

- Secret values are explicitly excluded from logs, events, status, and output artifacts across FR-2, FR-8, FR-9, and §5.
- The conversion method is not prematurely selected. The addendum distinguishes verified raw/QCOW2 output support from unverified least-privilege feasibility.
- The PRD correctly marks conversion and privilege feasibility as a blocker to architecture and implementation planning, which prevents the current research from being mistaken for a security approval.
