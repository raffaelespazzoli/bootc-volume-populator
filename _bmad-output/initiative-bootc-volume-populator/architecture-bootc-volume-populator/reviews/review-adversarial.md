> **Historical review — disposition updated 2026-11-01:** The user has adopted controller-namespace primes/workers, direct default-Secret mounting, and temporary inward copies of explicit user Secrets with success/failure cleanup. Earlier claims about required user-namespace primes or outward default-Secret copies below describe the superseded design. F1 is resolved at design level; authorization, converter feasibility and other contracts remain gated. See the [updated validation report](validation-2026-11-01/validation-report.md) and current AD-2/AD-4/AD-7.

# Adversarial and request-security review

Date: 2026-11-01

**Verdict: incomplete as an initiative build substrate; retain draft and block downstream decomposition across the affected seams.** The paradigm and request identity are useful invariants, and the converter/topology prototype gates are candid. The remaining holes are not all implementation details: independent API, provider, worker, and packaging units can choose incompatible contracts while complying with the current text. This is document validation, not a finding of an exploitable deployed implementation.

Inputs: initiative ticket (read in full), architecture spine, architecture `.memlog.md`, and targeted companion technical-design sections. References below are line numbers in `architecture-bootc-volume-populator.md`. No spine or memlog changes were made. The memlog confirms that user-selected temporary default-Secret copying is intentional; this review does not silently reverse that decision.

## A1 — High: default credential distribution lacks a tenant authorization boundary

**Evidence:** AD-4 line 49; AD-7 line 67; authorization convention line 94; deferred handoff line 161. R8 requires each request to access only its authorized image credentials and output.

**Incompatible implementations:** The credential/provider unit copies the configured default Docker config whenever `pullSecretRef` is omitted, exactly as AD-7 requires. The Helm/security unit grants ordinary tenant workload creation in that namespace and assumes denying Secret API access to workers enforces request isolation. All stated component-local mechanics can be implemented, yet another tenant-created Pod can mount that temporary Secret, or a tenant can choose a repository accessible to the shared default credential but outside its intended entitlement. A competing security unit could instead treat all tenants as trusted to use the whole default credential, producing a materially different product boundary.

This is an unresolved authorization policy, not just the deferred name of the default Secret or controller create/delete RBAC. The warning not to infer authorization from a PVC reference does not define what evidence is sufficient, who evaluates it, or what repositories/principals it authorizes. Request-specific naming and deletion shorten exposure but do not establish a namespace security boundary.

**External verification:** Kubernetes documents that permission to create Pods allows use/read of Secrets in that namespace, including indirect workload creation. See [Secrets](https://kubernetes.io/docs/concepts/configuration/secret/) and [Kubernetes 1.35 RBAC good practices](https://v1-35.docs.kubernetes.io/docs/concepts/security/rbac-good-practices/). Inference for this design: copying the default into a tenant namespace needs an explicit accepted trust model or an enforcement mechanism covering other workloads and users, not only the conversion worker's Secret API permissions.

**Disposition: discuss; blocker before security approval and credential implementation.** Keep the adopted handoff direction visible, but decide who may invoke the fallback, image/repository scope, and whether eligible namespace principals are trusted with the complete credential. If that trust is unacceptable, revise the handoff decision or specify enforceable admission/credential-isolation controls and adversarial tests. Validate explicit same-namespace Secret-use authorization too; source-object creation alone is not a specified credential-use grant.

## A2 — High: callback completion and consumer-visible success are conflated

**Evidence:** AD-3 line 43; convention line 93; diagram line 83. Initiative R5 says success only when available to the consumer; R3 ties readiness to population.

**Incompatible implementations:** Worker/provider marks the request `succeeded` as soon as conversion verification on the prime passes, following the single provider-success boundary. Library/lifecycle code then completes the PV handoff and binding to the requested PVC asynchronously. If handoff is delayed or fails, the API unit has already emitted success while the consumer cannot access the target claim. Another API unit waits for target binding, which no longer interprets provider completion as the sole public success transition.

**Disposition: discuss; blocker before completion/status work.** Specify that worker verification is necessary evidence for provider completion, and separately define the persisted/observable condition establishing consumer availability and the component authorized to publish public success. Define failure/restart behavior between these points. This need not add another public state; it must prevent an early succeeded transition.

## A3 — High: request-scoped state has no owner or cardinality contract

**Evidence:** request identity line 37; statuses line 43 and line 93; source/status deferred line 162. AD-7 does not restrict one source to one PVC.

**Incompatible implementations:** Source API unit adds one `status.phase` to the reusable datasource; provider unit keys lifecycle by PVC UID and updates it for each request. Two PVCs referencing the same source can legitimately be simultaneously succeeded and failed. Another provider stores status on PVC annotations/events while clients watch the source, producing different user contracts. The text explicitly leaves ownership open, so both teams can follow it.

**Disposition: discuss; blocker before epic decomposition (already the stated deadline at line 162).** Decide whether sources are reusable, identify the authoritative per-request state carrier and single writer, and specify how clients correlate state/events to PVC UID. The exact condition names and schema serialization can remain subordinate detail after ownership and cardinality are fixed.

## A4 — High: source changes and retries can alter an existing request's meaning

**Evidence:** request identity line 37; restart/idempotency line 43; mutable-tag question line 160; API deferral line 162.

**Incompatible implementations:** Provider rereads the source's current `image` and `pullSecretRef` on every reconcile; worker snapshots their initial values and reuses completed evidence for the same PVC UID. Updating the source or deleting/recreating it under the same name during a failed attempt causes one implementation to convert a new image or credential selection and another to resume the old one. Mutable-tag resolution is acknowledged, but source UID/generation, spec changes, and credential-selection changes are not bound. Deterministic worker names alone cannot determine whether an earlier artifact belongs to the current intent.

**Disposition: discuss; blocker before splitting provider/API/worker work.** Define the accepted immutable request input snapshot (or rejection/restart semantics for mutation), identity of the source object, image identity across retries, and credential refresh policy. Bind completion evidence and retries to that accepted input and attempt so stale work cannot satisfy a changed request. Do not prescribe freezing secret values; rotation semantics need an explicit decision.

## A5 — Medium: cross-namespace source support is neither forbidden nor implementable as written

**Evidence:** worker lives with the claim at line 37; explicit Secret resolves in datasource namespace at lines 49 and 67; namespace scope is a default rather than a prohibition at line 94; line 161 forbids assumptions about cross-namespace mounts.

**Incompatible implementations:** API unit permits a granted cross-namespace datasource reference, consistent with line 94. Provider follows AD-2 and puts worker in the claim namespace, while credential unit follows AD-7 and mounts the Secret from the datasource namespace. These cannot be composed when source and claim namespaces differ. Another API unit rejects all such sources and builds a smaller V1 surface.

**Disposition: discuss before API contract approval.** Explicitly restrict datasource and PVC to the same namespace for V1, or bind a supported separate handoff and authorization contract. Explicit cross-namespace grants solve permission, not storage/Secret mounting topology.

## A6 — Medium: cancellation, cleanup, and active-request upgrade ownership remain underdefined

**Evidence:** cleanup callbacks line 31; completed output preservation line 43; uninstall preservation line 55; cleanup/credential lifecycle deferral line 161; operations line 166.

**Incompatible implementations:** Helm unit uninstalls the controller/RBAC while active workers and copies remain; lifecycle unit relies on controller callbacks to delete those copies. Another lifecycle unit uses owner-based garbage collection, but ownership of a completed prime or handoff-in-progress volume is not bound. Both preserve already populated user PVCs but disagree about active requests, credentials, and safe resumption after upgrades. “Cleanup when worker ends” does not specify what happens if cleanup authority disappears first.

**Disposition: discuss before lifecycle stories.** Assign cleanup ownership and durable request/attempt association; define deletion/cancellation ordering, drain-or-cancel semantics for uninstall, and whether upgrades must resume old worker/result contracts. Detailed resource names and retry timers can remain implementation choices.

## Existing gates that are correctly visible

Converter least-privilege feasibility and library prime/worker placement are already explicitly blocking at lines 159–161. This review does not relabel them as newly discovered defects or pretend prose can replace prototype evidence. Raw output interface and concrete durable-completion evidence are also explicitly open at line 160; they must be closed before worker decomposition. The remaining status/API deadline is already earlier, before downstream epic decomposition, so the architecture cannot yet be called complete even if lint passes.

## Suggested closure evidence

- Security decision and negative tests for default-copy access by a second tenant workload, unauthorized repository selection, and explicit Secret-use authorization.
- Contract test plan for verified prime followed by delayed/failed target binding; no consumer-visible success before the chosen availability condition.
- Two simultaneous PVCs referencing one source, with independent outcomes and one unambiguous status owner per request.
- Source mutation/recreation, tag movement, credential rotation, controller restart, and stale worker completion against one request identity.
- Namespace-scope contract and lifecycle behavior during request deletion, handoff, upgrades, and uninstall with active conversion.
