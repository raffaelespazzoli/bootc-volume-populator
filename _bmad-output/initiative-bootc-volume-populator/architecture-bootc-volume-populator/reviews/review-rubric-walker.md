> **Historical review — disposition updated 2026-11-01:** The user has adopted controller-namespace primes/workers, direct default-Secret mounting, and temporary inward copies of explicit user Secrets with success/failure cleanup. Earlier claims about required user-namespace primes or outward default-Secret copies below describe the superseded design. F1 is resolved at design level; authorization, converter feasibility and other contracts remain gated. See the [updated validation report](validation-2026-11-01/validation-report.md) and current AD-2/AD-4/AD-7.

# Rubric Walker Re-review — AD-6 and Technical Design

**Verdict:** AD-6 is consistently carried into the technical design and adds a convergent converter choice. The spine remains appropriately `draft`: namespace/PVC-prime integration and Image Builder's worker-local input/output and least-privilege path are still blocking prototype questions.

## Findings

### High — Provider worker/PVC-prime namespace topology remains unproven

AD-2 says the centralized controller and request PVC can be in different namespaces, but the library's fixed generated-resource namespace and PVC-prime placement remain open. The technical design correctly calls for testing how the worker mounts the intended output. This remains a blocker before finalizing or approving implementation.

### High — AD-6's image-staging and output path must be proven in the selected worker

The design requires each worker to pull the authorized bootc source into its own container storage and pass it to Image Builder, then write raw output to PVC-backed storage. Current upstream usage documentation says the bootc source must be present in the invoking user's container storage, while examples use Podman and a privileged container; the research also says root, loop-device/mount access, and PVC output fit are unproven. The technical design correctly keeps these as prototype gates, but a passing source-staging mechanism, builder dependency image, and raw output path are prerequisites before this decision can become an implementation contract. Do not interpret the CLI pin alone as proving a runnable worker.

### Medium — The spine's dependency diagram omits the selected builder

AD-6 and the technical-design component diagram put `osbuild/image-builder` inside each worker, but the spine dependency diagram shows the worker pulling from the registry and writing output directly. Add the builder as a worker-internal node or relabel those edges as worker-managed stages so the architecture shape matches AD-6.

### Medium — Same-namespace Secret remains an assumption pending contract confirmation

AD-4 now gives the worker a concrete same-namespace Secret default and requires grants and negative authorization checks for cross-namespace access. This resolves the prior ambiguity at draft altitude. The assumption remains open and must be settled before security approval.

## Checklist notes

- AD-6's `Binds`, `Prevents`, and `Rule` select one engine per worker and require digest-pinned worker images and a least-privilege prototype. The unified CLI version v87.0.0 is current in the upstream release listing as of 2026-10-27.
- The technical design is aligned on provider callbacks, request-scoped worker, Image Builder invocation, raw output, and the same prototype gates. It explicitly notes the earlier bcvk priority must be reconciled before implementation planning.
- Requirement and constraint coverage remains broad: status transitions, idempotent restart behavior, secret isolation, explicit non-goals, Helm lifecycle, platform/storage compatibility, and operations are represented.
- Deferred sections cover converter/security feasibility, namespace topology, source/credential contracts, guest/storage/resource matrix, compatibility, and release operations.
- No parent spine or product code exists to inherit or ratify.

## Sources checked

- [Image Builder releases](https://github.com/osbuild/image-builder/releases)
- [Image Builder usage](https://osbuild.org/docs/developer-guide/projects/image-builder/usage/)
- [Image Builder repository usage](https://github.com/osbuild/image-builder)

## Follow-up Recheck (2026-10-27)

The spine dependency diagram now names Image Builder inside the worker, consistent with AD-6 and the technical-design diagram. The Deferred section and design questions now explicitly gate the cross-namespace PVC-prime/worker placement, Image Builder's allowed security profile and raw output path, tag pinning, per-PVC-mode output contract, and completion evidence. These risks remain prototype blockers, but they are represented at the correct draft altitude and do not leave an unrecorded architecture divergence. No new high/critical finding remains. The same-namespace Secret assumption remains a medium item to confirm before security approval.

## Datasource Contract Recheck (2026-10-27)

**Verdict:** The two top-level V1 `spec` fields are clear and align with ticket R1/R2/R3/R8: required `image`, optional name-only `pullSecretRef`; the PVC references the source through `dataSourceRef`. The namespace-local Secret behavior is explicitly tagged `[ASSUMPTION]` in both the spine and technical design, and its Secret type remains an open API/security confirmation. No critical/high issue found.

**Polish:** Tag AD-7 `[ADOPTED]` because the memlog records the two-field spec shape as the user's proposal. Clarify that `pullSecretRef` authenticates the bootc source image pull, not the worker pod's own image pull, to make its scope unmistakable. Neither issue blocks the draft.

## Default Credential and Namespace Topology Recheck (2026-10-27)

**Verdict:** The user-PVC/PVC-prime/worker co-location and library-placement limitation are explicitly gated before implementation approval. However, the default-credential handoff introduces a high security gap that the current gate does not resolve.

### High — Temporary copy of the controller default Secret may expose it to namespace users

AD-4/AD-7 and the technical design copy the controller-namespace default registry Secret into the user namespace for the worker. The docs say the worker has no Secret API access and the controller's create/delete RBAC is still to be security-reviewed, but that does not prevent a namespace user who can create Pods (directly or through a workload controller) from mounting and reading a Secret in that same namespace. Kubernetes documents this explicitly in [Secret security guidance](https://kubernetes.io/docs/concepts/configuration/secret/).

This can expose an admin-configured default credential beyond the request and conflicts with R8 unless the default credential is intentionally authorized for every principal able to create workloads in every eligible request namespace. The architecture should make that trust assumption explicit and require a security-approved namespace/registry scope before enabling fallback, or choose a handoff that does not materialize a broadly mountable Secret in a tenant namespace. A narrowly scoped controller RBAC policy alone does not close the workload-mount path.

The broader topology question is otherwise honestly gated: the design explicitly requires proving lib-volume-populator can create a per-request PVC prime in the user namespace, placing the worker there, and scoping/cleaning up the default-secret handoff before implementation approval.
