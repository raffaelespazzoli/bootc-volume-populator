> **Historical review — disposition updated 2026-11-01:** The user has adopted controller-namespace primes/workers, direct default-Secret mounting, and temporary inward copies of explicit user Secrets with success/failure cleanup. Earlier claims about required user-namespace primes or outward default-Secret copies below describe the superseded design. F1 is resolved at design level; authorization, converter feasibility and other contracts remain gated. See the [updated validation report](validation-2026-11-01/validation-report.md) and current AD-2/AD-4/AD-7.

# Technology Recency and Fit Review

## Verdict

Current technology versions are present and current as of 2026-10-27. The Kubernetes/library version fit is coherent with OpenShift 4.22. Image Builder v87.0.0 supports the documented raw bootc path, but the required in-pod least-privilege profile and direct PVC output remain unproven release gates; keep them explicit before implementation approval.

## Findings

### Medium — Verify library PVC-prime and worker namespace topology before approval

The [`lib-volume-populator` API](https://pkg.go.dev/github.com/kubernetes-csi/lib-volume-populator/v3/populator-machinery) exposes provider callbacks and a `Namespace` field described as the namespace where populator resources run. Its `CrossNamespace` setting is documented for data sources located outside the PVC namespace; it does not establish that a worker can mount the intended PVC-prime or output volume when the controller runs centrally and user claims span namespaces. The spine already defers this exact check and says to revise the library boundary if it fails. Keep this as a blocking prototype gate; no edit to the spine is needed.

### High — Image Builder version is current, but the security and storage fit is not established

The upstream [`osbuild/image-builder` releases](https://github.com/osbuild/image-builder/releases) page marks v87.0.0 latest, and the current [bootc raw image type](https://osbuild.org/docs/user-guide/image-descriptions/bootc/raw/) documents raw output from a bootable container. The [`image-builder` usage guide](https://osbuild.org/docs/developer-guide/projects/image-builder/usage/) says the source must already be in the invoking user's container storage and that builds often require root for loop-device and mount operations. The upstream [CLI container example](https://github.com/osbuild/image-builder) runs privileged. Those facts do not prove that the request worker can stage the image, build a raw disk, and write it through PVC-backed storage under the initiative's least-privilege restrictions. The spine and companion correctly retain a target-cluster gate; keep AD-6 conditional on that gate and pin the tested worker image by digest.

### Medium — Reconcile the Image Builder decision with the ticket's bcvk-first prototype order

AD-6 and the technical design select Image Builder as the V1 engine, while the initiative addendum names bcvk as the first prototype candidate and Image Builder as a comparison if bcvk fails. The technical design flags this difference as needing reconciliation, but it is still open. Resolve that source divergence before implementation planning; if the user has changed the prototype order, update the initiative/addendum or formally record the override so downstream work does not follow two different test sequences.

## Version and platform checks

- **Go 1.27.3:** The official release history identifies 1.27.3 as released 2026-10-19, current as of the review date. [Go release history](https://go.dev/doc/devel/release)
- **Kubebuilder 4.16.0:** The official project releases page marks v4.16.0 latest. The release supports Kubernetes 1.36 and updates the scaffold's controller-runtime/Kubernetes dependencies; its current scaffold therefore covers the target Kubernetes 1.35 baseline. [Kubebuilder releases](https://github.com/kubernetes-sigs/kubebuilder/releases)
- **lib-volume-populator v3.2.0:** The official release page marks v3.2.0 latest and recommends Kubernetes 1.35+. The target OCP 4.22 platform is based on Kubernetes 1.35. [Library releases](https://github.com/kubernetes-csi/lib-volume-populator/releases), [OCP 4.22 release notes](https://docs.openshift.com/it/documentation/openshift_container_platform/4.22/html/release_notes/ocp-4-22-release-notes)
- **osbuild/image-builder v87.0.0:** The official release page marks v87.0.0 latest, released 2026-10-14. Current upstream documentation supports raw bootc output, but the privilege and PVC topology are not proven. [Image Builder releases](https://github.com/osbuild/image-builder/releases), [raw bootc output](https://osbuild.org/docs/user-guide/image-descriptions/bootc/raw/)
- **OpenShift Virtualization 4.22:** Red Hat documentation states that OpenShift Virtualization 4.22 is supported on OpenShift Container Platform 4.22. [Virtualization 4.22 documentation](https://docs.openshift.com/it/documentation/openshift_container_platform/4.22/html/virtualization/about)

## Follow-up

At module bootstrap, confirm the Kubebuilder-generated Go and Kubernetes dependency versions are pinned compatibly with `lib-volume-populator` v3.2.0 and compile against the target API. This is routine scaffold verification, not a known version incompatibility.

## Datasource Contract Review

### Finding — OCI image reference rule is compatible; keep validation precise

The AD-7 form “registry-qualified image by tag or digest” agrees with the OCI Distribution Specification: a manifest reference is a repository name plus one tag or digest, and the spec disallows other reference forms. The registry qualifier is a stricter product validation rule than Kubernetes' general image naming behavior, which is appropriate for an actionable source contract. Enforce the selected grammar in the CRD/controller, and preserve the open question about mutable tag resolution across retries. [OCI Distribution Specification](https://github.com/opencontainers/distribution-spec/blob/main/spec.md)

### Medium — `pullSecretRef` is not automatically validated as a local Secret

Kubernetes Pod `imagePullSecrets` references Secret names in the Pod's own namespace, and Kubernetes documents the supported Docker registry Secret types as `kubernetes.io/dockerconfigjson` and legacy `kubernetes.io/dockercfg`. A custom `BootcSource.spec.pullSecretRef` does not inherit that API validation merely because it uses a Secret name. The source controller/admission path must resolve it in the source namespace and validate the accepted type/key. The current same-namespace assumption is compatible with Kubernetes conventions; choose whether V1 accepts only `kubernetes.io/dockerconfigjson` or also supports legacy dockercfg. [Kubernetes image pull Secrets](https://v1-35.docs.kubernetes.io/docs/concepts/containers/images/), [Kubernetes Secret types](https://kubernetes.io/docs/concepts/configuration/secret/), [Pod API reference](https://kubernetes.io/docs/reference/kubernetes-api/workload-resources/pod-v1/)

### Resolved — Application-level source-image authentication is explicit

Kubernetes applies `imagePullSecrets` to kubelet pulls for the containers in a Pod. The [Image Builder usage guide](https://osbuild.org/docs/developer-guide/projects/image-builder/usage/) says the source must be present in the invoking user's container storage before the build begins. The updated spine and technical design now distinguish that application-level source-image pull from the worker pod's image pull, and require a request-scoped credential file or equivalent mechanism as a prototype gate. This resolves the previous ambiguity; verify in the prototype that only the referenced registry credential reaches the worker and that the credential file is removed during cleanup.

### Compatibility note — `dataSourceRef` local-source contract is consistent

Kubernetes 1.35's API reference documents `dataSourceRef` as supporting namespaced custom resources; cross-namespace references use the namespace field and require the `CrossNamespaceVolumeDataSource` feature gate. The design's same-namespace datasource/Secret assumption is therefore a sound V1 default; the controller and CRD should not imply cross-namespace sources unless the target platform enables and validates that feature. [Kubernetes 1.35 API reference](https://v1-35.docs.kubernetes.io/docs/reference/generated/kubernetes-api/v1.35/), [Kubernetes 1.35 Volume Populators and Data Sources](https://kubernetes.io/docs/concepts/storage/volume-populators-and-data-sources/)

## Latest Target-Topology Review

### High — Per-request PVC-prime placement remains unproven; the updated design correctly keeps it as a gate

The current v3.2.0 package API describes `VolumePopulatorConfig.Namespace` as the namespace where **all populator resources** run. Its `CrossNamespace` flag is about a data source in a namespace different from its PVC, not about moving the PVC prime or worker. The `PvcPrimeMutator` is invoked before prime creation, but its documented parameters expose only the prime and StorageClass; they do not expose the original PVC/request namespace. Provider callbacks do receive the original PVC and prime, but the docs do not show that callbacks run before prime creation or can change the prime's namespace. Thus the API/docs do not establish that one configured library controller can create a prime in each claim namespace. A mutator might still work if the library seeds the prime's namespace from the request PVC before invoking it; that behavior must be verified in the tagged v3.2.0 implementation and an OCP 4.22 prototype. The updated spine and technical design describe this as an explicit approval gate and state a fallback integration-boundary revision, so they do not currently overstate support. Do not remove that gate or claim the topology is library-supported until verified. [v3.2.0 package API](https://pkg.go.dev/github.com/kubernetes-csi/lib-volume-populator/v3/populator-machinery)

### High — Temporary default-Secret copies need a narrow authorization and ownership design

The updated design's credential flow is technically plausible: the controller reads the configured default Secret in its own namespace, creates a request-scoped copy in the user's namespace, mounts that same-namespace copy into the worker, then deletes it. Kubernetes Secret volumes are namespace-scoped, so this avoids assuming a pod can mount a Secret across namespaces. However, describing copies as “request-scoped” does not itself scope Kubernetes RBAC: create/delete rights on Secrets in user namespaces can permit other Secret names unless admission policy or a trusted controller implementation enforces an immutable generated-name/owner scheme. The controller also holds the default credential material and must avoid logging it, status/events, or worker API access. Before approval, require a collision-resistant name derived from namespace plus PVC UID, ownership/labels tied to the request, idempotent create/delete handling, finalizer/restart cleanup, and a tested authorization pattern that prevents overwriting or deleting user Secrets and prevents users from changing the copied credential. The design already leaves the RBAC/admission pattern for security review and enumerates restart/failure cleanup, so this is an unresolved implementation/security gate rather than a contradiction in its current wording. [Kubernetes Secret documentation](https://kubernetes.io/docs/concepts/configuration/secret/)
