---
title: Bootc Volume Populator — Technical Design
status: draft
created: 2026-10-27
updated: 2026-11-02
audience: implementation team; platform and security reviewers
purpose: define the V1 component boundary and prototype gates before implementation is decomposed
---

# Bootc Volume Populator — Technical Design

## Adopted VM-worker revision — 2026-11-08

AD-18 and [vm-worker-architecture.md](vm-worker-architecture.md) select a Fedora bootc worker image converted at build time to a bootable disk and distributed as a pinned Quay containerDisk. Disposable worker VMs boot that OS disk and receive the existing conversion code through cloud-init. This supersedes pod-only worker deployment and blanket VM-lifecycle exclusion in the earlier design below. Consumer VM lifecycle remains excluded. Runtime dependencies belong in the worker appliance; per-request cloud-init retains conversion, serial logging and bounded shutdown. Pod-UID/termination-message transport, RBAC, credentials, cleanup/adoption and output-mode contracts require explicit migration before production integration. Do not interpret the successful VM prototype as implementation of those contracts or validation of the not-yet-built bootc worker appliance.

## Purpose

This design gives implementers a shared component and request-flow model and identifies the evidence required by platform/security reviewers. It records provider-populator integration, request-scoped Image Builder workers, the BootcImage v1alpha1 API identity and controller-namespace placement. Schema validation, runtime security and target-cluster feasibility remain gated.

## System boundary

The product accepts a bootc image source and a PVC request, populates persistent storage with a verified raw disk, and reports whether the PVC is ready. The user then consumes that PVC through the existing OpenShift Virtualization VM workflow. The product does not create or manage consumer VMs; it manages disposable conversion worker VMs under AD-18.

## Datasource API identity (AD-10)

- API group: `bootc-volume-populator.redhat-cop.com`
- Kind: `BootcImage`
- Version: `v1alpha1`
- Plural: `bootcimages`
- Scope: namespaced
- CRD name: `bootcimages.bootc-volume-populator.redhat-cop.com`

The CRD, generated Go API, controller selector, populator registration and Helm manifests must use this identity. The group is a Kubernetes API identifier, not a repository URL. Future API compatibility changes require an explicit decision.

An original PVC references a BootcImage in its own namespace using this fragment (dataSourceRef has no version field):

```yaml
spec:
  dataSourceRef:
    apiGroup: bootc-volume-populator.redhat-cop.com
    kind: BootcImage
    name: rhel-bootc
```

## Datasource spec contract

The V1 datasource spec contains exactly two fields:

| Field | Requirement | Contract |
| --- | --- | --- |
| `image` | Required | Registry-qualified OCI image reference using a tag or digest. Resolve a tag once per attempt and pass only the resolved digest to that worker. New attempts may resolve a newer digest; explicit digest inputs stay fixed (AD-8). |
| `pullSecretRef` | Optional | Kubernetes local Secret reference (`name` only) used to authenticate pulling the `image` value, not pulling the worker pod's own image. When present, resolve it in the datasource's namespace. Accept `kubernetes.io/dockerconfigjson` with `.dockerconfigjson`, or `kubernetes.io/dockercfg` with `.dockercfg`; validate enforcement during API/security review. When present, copy the authorized user Secret into the controller namespace for the worker and delete the copy after success or failure. When omitted, mount the configured default Secret directly in the controller namespace; never copy or delete it during request cleanup. |

Example with private registry credentials:

```yaml
apiVersion: bootc-volume-populator.redhat-cop.com/v1alpha1
kind: BootcImage
metadata:
  name: rhel-bootc
  namespace: team-a
spec:
  image: registry.example.com/team/rhel-bootc:10.1
  pullSecretRef:
    name: registry-auth
```

When `pullSecretRef` is present, resolve and authorize only that Secret in the datasource/user namespace. Copy its supported credential data into a request-scoped Secret in the controller namespace and mount the copy read-only into the conversion worker. A missing, inaccessible, malformed or unauthorized explicit reference is an error; never silently fall back. Do not copy user ownerReferences or arbitrary metadata. The original user Secret remains unchanged.

When the field is omitted and a default is configured, mount that Secret directly into the worker in the controller namespace, including for public images. If neither credential source exists, use anonymous access. Invalid configured credentials fail without fallback. The default Secret is shared configuration: never copy it to user namespaces or delete it during request cleanup. Its configuration name remains an implementation detail; no additional default-credential eligibility policy is required.

The controller stops the associated worker and deletes only its owned temporary copy after every completed attempt, successful or failed, and on cancellation or request deletion. Cleanup is idempotent, retried on API errors and recovered after controller restart. AD-11 explicitly suspends automatic cleanup while the controller is uninstalled; runtime copies are retained until recovery or manual cleanup. A retry establishes an authorized copy before launching its next worker. Completion/failure handling must initiate this cleanup independently of `PopulateCleanupFn`: the library returns on population errors or incomplete results before reaching normal cleanup. Bind copy identity to the original PVC namespace/UID and worker attempt UID, and verify both before deletion; never overwrite unrelated Secrets. Do not use a cross-namespace ownerReference to the user PVC as a garbage-collection mechanism.

The V1 datasource and original PVC share a user namespace outside the controller namespace. This internal Secret-copy mechanism does not enable cross-namespace datasource references. AD-10 fixes the API group, kind, version and plural; schema validation messages remain open; per-request state is recorded on the original PVC under AD-9. Credentials never enter the datasource, status, events, logs or generated disk.
Missing or inaccessible pull-secret references, unsupported Secret types, missing expected keys, or invalid credential data are terminal user-action errors. Transient registry failures remain retryable. Exact annotation key spellings and bounded reason vocabulary remain API-planning details under AD-9.

The selected Secret supplies application-level credentials for the worker's source-image pull. It is separate from Kubernetes `imagePullSecrets`, which authenticate pulling the worker pod's own container image. The worker must expose the resolved explicit or default Docker config to its source-image pull client through a request-scoped credential file or equivalent supported mechanism; the credential-file mechanism and proof of cleanup are prototype gates. Do not grant the worker general Secret API access.

### Credential selection, input changes and bounded retries (2026-11-01)

AD-7 selects an explicit `pullSecretRef` first; an invalid explicit reference fails without fallback. If omitted, use the configured default Secret without additional default-credential eligibility policy. If neither is configured, pull anonymously. An invalid configured default fails rather than falling back to anonymous. Existing namespace/RBAC boundaries and registry permissions still apply.

AD-8 ignores datasource changes during a running attempt and never reopens successful population. Credential rotation alone does not restart work or reset a budget. Finish handoff of already verified output without rebuilding it. A retry after failure rereads the current datasource identity/spec and selected credentials and resolves the image again; a replacement source UID is recorded as the new attempt input. Missing/invalid current input fails preflight. User clarification (2026-11-09): read the selected Secret afresh for every new PVC and new attempt. Keep the default directly mounted, mutable and read-only to the worker; rotation before startup or during use is allowed, without requiring a snapshot or a preflight-content match. Report actual authentication errors safely without fallback. Explicit credentials retain request-owned copies; do not add source-to-copy rotation synchronization.

AD-13 defaults to **three automatic retries after the initial attempt (four total)**, with delays **30 seconds, 2 minutes, 5 minutes**. Retry transient registry/network/storage failures. Invalid input, rejected credentials, unsupported configuration and insufficient capacity fail immediately with user-action guidance. Failed preflight cycles consume the same budget; polling and scheduling waits do not. Persist count, next retry time and terminal guard across reconciliation/restarts. Relevant datasource or selected-credential configuration changes reopen terminal/exhausted requests with a fresh budget; changes within an active retry sequence do not reset it. Remote tag changes alone do not reopen a stopped request. Never reopen a successfully populated PVC. The limit may be administrator-configurable (default three), without a new datasource field.

R2-3 and R2-4 were reopened and their design directions adopted on 2026-11-02: AD-14 defines controller-owned durable request state; AD-15 defines structured worker outcomes and conservative fallback; AD-16 retains the unmodified library and accepts retained failed primes/finalizers with operator intervention where its cleanup path is unavailable. Detailed shared schemas and runtime validation remain prerequisites; these approvals do not establish prototype success.

## Component model

```mermaid
flowchart LR
  Admin[Administrator / user] -->|creates| Source[Bootc source CR]
  Admin -->|creates via dataSourceRef| PVC[Requested PVC]
  Source -->|referenced by| PVC
  PVC -->|watched and reconciled| Library[lib-volume-populator controller]
  Source -->|provider data| Callbacks[Provider callbacks]
  Library --> Callbacks
  Callbacks -->|create / observe / clean up| Worker[Per-request conversion pod]
  Worker -->|pull with scoped credential into local container storage| Registry[OCI registry]
  Worker -->|run osbuild/image-builder CLI| Builder[Raw disk build]
  Builder -->|write and verify raw disk| Prime[PVC prime in controller namespace]
  Callbacks -->|authenticate and resolve digest| Registry
  Callbacks -->|create and manage| Scratch[Scratch PVC in controller namespace]
  Worker -->|image storage and workspace| Scratch
  Storage[CSI provisioner and storage] --> Scratch
  Storage --> Prime
  Library -->|bind, events, completion| PVC
  VM[OpenShift Virtualization VM workflow] -->|uses ready PVC| PVC
```

The selected integration is the provider-function mode of [`lib-volume-populator`](https://pkg.go.dev/github.com/kubernetes-csi/lib-volume-populator/v3/populator-machinery). The provider supplies callbacks for population, completion checking, and cleanup; the library supplies the common PVC population machinery and feedback path. The callback starts and observes a distinct conversion pod, as requested, rather than doing the conversion in the long-lived controller. The example implementation is in the [upstream provider-populator example](https://github.com/kubernetes-csi/lib-volume-populator/tree/master/example/provider-populator).

## Request lifecycle

1. User creates the datasource and original PVC in a user namespace, with the PVC selecting the datasource through `dataSourceRef`.
2. The library resolves the source and storage class. For WaitForFirstConsumer storage, it waits for node selection.
3. The library creates the PVC prime in its configured working namespace, which is the controller namespace, and waits for a backing PV before calling the provider population function.
4. The provider/controller performs AD-12 credential/registry preflight, digest resolution and capacity checks, and ensures the scratch claim exists. It configures the worker to mount the local default Secret when no explicit reference is supplied, or creates a request-scoped copy of the explicit user Secret in the controller namespace.
5. The provider creates a separate worker pod in the controller namespace. The worker mounts scratch, the prime and selected local credential, stages the image in local container storage, invokes Image Builder and verifies raw output. Provider callbacks must tolerate repeated reconciliation.
6. The completion callback permits handoff only after verified durable output. The library patches the populated PV claimRef to the original user PVC. The same PV is reassigned; disk contents are not copied between volumes. Consumer-visible success requires the original PVC to be Bound to the expected populated PV with matching claimRef UID, as specified in AD-9.
7. The bind controller processes the handoff; the library waits for the prime to lose the claim before normal cleanup. Provider cleanup removes its worker resources; library cleanup removes the prime and original-claim finalizer.
8. Temporary user-Secret copies are removed when the associated operation/attempt ends, whether successful or failed, independently of the normal-success library cleanup path. Cancellation, deletion, retries, API failures and controller restarts must converge on cleanup. Preserve the original user Secret, configured default Secret and successfully populated output.

Request identity is original PVC namespace plus immutable PVC UID. Each new conversion attempt creates a fresh worker pod whose Kubernetes UID distinguishes it from earlier attempts; the PVC prime may remain the same. Bind credential-copy ownership and completion results to that attempt as well as the request. A delayed old cleanup must never delete a newer attempt's copy.

### Image resolution, retries and completion (AD-8)

Resolve the supplied tag once before launching each attempt and pass only a digest-qualified image to its worker. Capture the accepted datasource identity and resolved digest for that attempt. Reconciliation or controller restart continues that same attempt with the same digest. A new attempt can resolve the tag again and intentionally build a newer image; an explicit digest always selects the same image. AD-8 requires fresh source identity/spec and credential selection for each retry after failure; AD-13 bounds retries and reopening. Running attempts and successfully populated requests ignore changes.

Stop the previous writer before starting the next. When the resolved digest changes, discard incompatible partial output and start clean; never combine images or overwrite a completed disk. Exact reset behavior for supported file/device paths belongs to the verified output implementation.

PopulateCompleteFn checks the expected current worker's successful result. The worker exits successfully only after Image Builder succeeds and required raw output is written and verified on the prime. Retain that successful pod result until handoff or durably record an equivalent result bound to request, attempt and digest before deleting the pod. Cleanup of temporary credentials proceeds independently; preserving a completion result does not require retaining credential copies. Old attempt results cannot authorize handoff for a new attempt. No separate evidence file, checksum service or per-request VM boot is mandated.

Use Image Builder's artifact behavior. A Filesystem PVC exposes a directory for the raw disk file; a Block PVC exposes a device needing the disk bytes. Verify pinned CLI support and the required destination/write mapping before supporting either path; do not assume an image-format or filesystem-selection flag implements Kubernetes volumeMode. Exact file naming, block-device integration and output checks remain prototype/worker-planning items.

Expose pending, in-progress, succeeded and failed states. Retryable errors return to pending with stage/reason preserved; terminal input errors become failed. Distinguish storage, image-pull, conversion and unsupported-input errors. AD-9 assigns annotation ownership to the populator controller/provider; agree exact keys and reason vocabulary before implementation.

### Events and persistent request state (AD-9)

The original user PVC is the user-facing status anchor. Emit events there for lifecycle transitions, conversion stages, retries and actionable failures, identified by its namespace/UID and current worker attempt. Normal library handoff events remain library-managed. Emit transition-oriented events rather than a new event for every metrics sample; neither an event nor a percentage is a readiness signal.

The controller/provider writes only its dedicated PVC annotation keys. Persist phase, stage, safe reason, retryability and current attempt identity; omit attempt identity until a worker has been created. Use pending/in-progress/succeeded/failed phases, preserving the failed stage/reason when returning to pending for retry. Workers never write annotations directly. Apply conflict-aware patches preserving unrelated metadata and check the original PVC UID/current attempt so stale reconcilers cannot report an old result on a new request. Agree one annotation prefix, key spelling and bounded reason vocabulary before implementation. This does not add datasource spec fields or a request-status CR.

After the current worker succeeds and its output is verified, report in-progress with a binding stage until Kubernetes shows the original PVC Bound to the expected populated PV and that PV claimRef matches the original PVC UID. Only then persist succeeded. Controller-side watches/reconciliation of the original PVC and expected PV continue after population callbacks stop. This observer owns the final annotation update, using the retained current-attempt completion result; it must not wait for another PopulateCompleteFn call. Preserve that result across library cleanup until final state is recorded. Kubernetes owns PVC status.phase; do not write our population phases into it. Binding errors remain diagnosable independently of conversion. Exact recovery/retry classification for binding errors belongs to the reason contract.

Annotations retain the latest observable state after events expire. They are not a trust boundary or standalone completion evidence: users with PVC update access may change metadata, so authorization and restart recovery verify owned worker/result records and actual PV/PVC state rather than trusting annotations alone. Existing AD-8 rules govern retained/durable completion evidence. Do not store credentials or raw sensitive errors in annotations or events. A reused datasource can serve concurrent PVCs without their progress overwriting each other. Percentages are optional when reliably measurable and never substitute for the binding check.

## Process and namespace boundary

The controller namespace is also the configured `lib-volume-populator` working namespace. It contains the controller, scratch PVCs, PVC primes, separate conversion workers, default source-pull Secret and temporary explicit-user-Secret copies. User datasources, original PVCs and original explicit Secrets remain in user namespaces. PVCs do not mount Secrets; worker pods mount their local Secret, scratch and output prime.

Pinned v3.2.0 source uses the configured working namespace for prime lookup, creation and deletion, and ignores original PVCs there. User requests must therefore originate outside the controller namespace. Tenant users must not create or mutate workloads or Secrets in the controller namespace. A worker must not inherit the controller service account/token or gain Secret API access; it mounts only its assigned resources. Shared namespace placement requires negative isolation checks, not an assumption of safety.

The target-cluster prototype must verify prime provisioning and selected-node behavior, worker mounts, raw durability and PV rebinding to the user claim. It must prove authorized inward Secret copying, direct default mounting, no credential leakage, and cleanup after success/failure/deletion/restart. Scope controller reads of user Secrets and protect the destination namespace. The library CrossNamespace datasource option is separate from this internal resource topology and is not enabled for V1 by this decision.

## Security model

| Identity | Required access | Explicitly excluded |
| --- | --- | --- |
| Controller service account | Read the supported source and claim references; perform library reconciliation; create/observe/clean up request workers and temporary resources; patch only owned request-status annotations on original PVCs and emit events; authorize/read explicitly referenced user Secrets and selected default credentials for registry authentication/digest resolution; create/manage scratch PVCs; create/delete owned request-scoped copies in the controller namespace; manage default Secret selection there | Read unrelated Secret contents; write arbitrary PVCs; host access |
| Conversion worker | Read only the authorized image credential and image; write only the request's scratch and output storage; report its completion to the provider callback | Other Secrets or PVCs; consumer VM lifecycle; host namespaces, host paths, or host block devices |
| User | Create authorized source and PVC resources; inspect permitted status/events | Any implicit cross-namespace privilege |

AD-7 selects namespaced user Secret references and accepted Docker config types. The authorized controller copies explicit credentials inward to its namespace; workers never mount across namespaces. This approved handoff requires narrow source-read authorization, protected destination workloads and tested cleanup; it does not permit arbitrary cross-namespace references. The actual RBAC, SCC/security context, capabilities, mounts, and enforcement of the worker no-controller-identity/no-token rule are prototype outputs. Enumerate every permission and access with its reason. Include negative checks proving a worker cannot read unrelated Secrets or write unrelated PVCs. No secret value may be included in status, events, logs, or disk output. Any added capability, root execution, or broader permission requires individual justification and approval under the initiative's release gate.

## Conversion prototype

The V1 implementation direction is the unified **`osbuild/image-builder` CLI inside each request-scoped worker** (architecture decision AD-6). The initiative addendum records that this selected direction supersedes the earlier bcvk-first prototype priority. The same pass criteria govern this selected direction; the decision does not waive the release gate:

1. Pull the requested image using only the request's authorized credential.
2. Produce the required raw disk format.
3. Write the artifact through the selected PVC-prime/output path and prove it persists after worker exit and rescheduling.
4. Boot a representative guest through the existing OpenShift Virtualization 4.22 workflow.
5. Interrupt conversion at multiple stages; prove no partial artifact is reported ready and retry does not corrupt or duplicate a completed result.
6. Record all runtime dependencies, resource use, storage modes, capabilities, mounts, namespace placement, and RBAC.
7. Reject the approach if privilege escapes the AD-4 placement rules (tenant namespaces or the long-lived controller elevated; unjustified host/node access; worker granted a controller API token), or if any other privilege cannot be individually justified, recorded and approved. Controller-namespace operator workers may use privileged/nested-builder profiles under that amendment; record the measured surface.

The provider resolves and records the per-attempt digest before worker launch. The worker's conversion sequence is: pull that authorized digest-qualified bootc image into worker-local container storage; invoke Image Builder to build a raw bootc artifact; write the resulting artifact to the request's PVC-backed output path; verify expected output and successful completion before the provider callback reports success. Image Builder consumes the image's build configuration, including its disk layout where provided; the controller does not define or rewrite that configuration. The concrete CLI invocation, supported image configuration, and output path must be verified against the pinned worker image during the prototype.

Current Image Builder documentation requires the source image to be present in the invoking user's container storage, notes that root is needed for many builds (including loop-device and mount operations), and documents container examples using privileged execution. It confirms raw bootc output but does not establish least-privilege operation or direct PVC output. Prove the required root/capability/device/mount profile, SELinux behavior, registry credential scope, PVC volume mode and write path, and worker/PVC-prime namespace topology on OpenShift 4.22. If this path fails the release gate, reopen the converter decision and evaluate alternatives. Conversion time and resource limits remain measurement outcomes, not preselected SLOs.

## Deployment and operations

Helm installs the source CRD, volume-populator registration, controller, service accounts/RBAC, and settings for the supported worker. OpenShift Virtualization is a prerequisite installed and operated separately. V1 targets OpenShift Container Platform 4.22 with OpenShift Virtualization 4.22; the supported z-streams and storage matrix require target-cluster evidence. Upgrades preserve populated PVCs and adopt existing workers. Uninstall preserves populated PVCs and leaves dynamically created runtime resources under AD-11.

Expose stage and retryability through controller-owned original-PVC annotations and events without secret values. Logs and metrics should correlate on a stable request identifier and use bounded error classes; do not include raw image-auth data. Final metric names and alert thresholds are deferred until the prototype establishes duration and failure stages.

### Restart, upgrade, uninstall and recovery (AD-11)

A same-version or upgraded controller adopts existing attempts instead of restarting work merely because its Deployment changed. It observes the expected worker pod termination status and preserves the AD-8 success contract. AD-9 still requires the expected populated PV to be bound to the original PVC before reporting succeeded. Supported controller upgrades must remain compatible with existing workers and their metadata; no version-specific parsing of worker logs is needed to determine success.

For failures, emit an event on the original PVC with the worker reference and a bounded sanitized log excerpt, where safely available. Use pod termination state and safe reason categories for failure detection; logs are diagnostics, not a protocol to interpret. Missing logs must not prevent failure reporting. Never expose credentials: omit any excerpt that cannot be safely sanitized. Enumerate justified pod-log read permission for owned workers in the controller security profile.

Normal uninstall removes the controller without draining/cancelling work or cleaning dynamically created workers, scratch PVCs, PVC primes or temporary explicit-credential copies. Workers may continue running. Populated user PVCs remain intact. Interruption during PV handoff is an accepted risk, and temporary credentials may remain while no controller is running. Automatic cleanup requires an available authorized controller and successful API operations; reinstallation resumes reconciliation and cleanup. No custom pre-uninstall cleanup hook is required.

Mark runtime resources with soft labels/annotations carrying a stable installation identity, the original PVC namespace/UID, and the attempt identity where applicable. Bind attempt identity recoverably when the worker UID becomes available. Do not set Deployment ownerReferences or another GC ownership chain that removes these resources with the controller. Reuse the stable installation identity on reinstall; a new Deployment UID must not orphan recognition. Check resource relationships and identities before adopting workers or deleting temporary resources; a label alone does not authorize access or deletion. Preserve unrelated resources and completed output. Missing original PVC/source objects may require manual intervention rather than automatic resumption; do not adopt them into a different request.

Use default CRD lifecycle behavior for the Helm packaging chosen during chart implementation, without custom deletion/preservation hooks. Record the actual behavior in installation documentation and test it; do not promise that all Helm packaging approaches have identical defaults. Runtime-resource retention does not override explicit deletion of the namespace, CRD or individual objects. Exact marker keys, installation identity configuration and recovery commands are implementation details to define before chart/recovery work.

### Controller preflight and two-volume worker storage (AD-12)

The controller owns credential and capacity checks. It validates the explicit/default credential selection and authorization, reads the supported credential data, authenticates to the target registry/repository and resolves the digest for this attempt before worker launch. Registry egress and default/user credential reads are explicit additions to the controller security profile; credentials must only be used for the authorized registry and never appear in events, annotations or logs. Failed authentication is reported safely; transient registry failures retain retryability.

The worker mounts two PVCs in the controller namespace:

- Scratch PVC: downloaded image/container storage and temporary build workspace; created and managed by provider code.
- Output PVC prime: the raw disk artifact; created and managed by lib-volume-populator. Its PV is later rebound to the original user PVC.

For new storage-v2 attempts, controller admission checks supported storage and valid
requested capacities. Authoritative output sizing runs inside the isolated guest
before conversion, after source/builder pulls: the pinned generated manifest
supplies logical raw bytes for the identical build configuration. It must fit
requested bytes and discovered usable output bytes. No registry-only raw-size
field or compressed-layer estimate is used. Unknown/invalid manifest sizing
fails closed. Scratch defaults are experiment settings, not proven minima;
layout constraints and actual runtime exhaustion remain enforced.

Both volumes must support compatible scheduling/topology. Account for selected-node handling and WaitForFirstConsumer: do not deadlock by waiting for a scratch claim to bind before creating the pod that triggers binding. The worker must see both required mounts/devices before conversion. Configure the pull client's container storage and Image Builder workspace/output paths explicitly; verify that the pinned builder uses the scratch/output separation as intended. File and direct-block output support remain unproven until tested.

The worker still detects image/build incompatibility and runtime authentication, storage or out-of-space failures after preflight. It returns a small structured failure result containing a stable category/stage and safe diagnostic; controller policy maps this to reason, retryability and next action on the original PVC under AD-9. The controller also observes PVC provisioning, scheduling, mount and binding errors. Log excerpts under AD-11 are supplementary; do not parse logs as the error-classification protocol. Exact termination-message/exit-code encoding and category names remain implementation details.

Scratch carries stable installation/request markers and an attempt association. Stop its writer before reset/deletion; retries must not mix partial output or workspace from incompatible images. Clean scratch on successful handoff or abandonment; select safe reset/reuse versus replacement during worker planning. Never delete the populated output as scratch cleanup. Scratch is retained during uninstall under AD-11, with recovery on reinstallation. This internal two-volume design adds no datasource spec fields.

## Current technology baseline

| Technology | Baseline for the initial scaffold |
| --- | --- |
| Go | 1.27.3 |
| Kubebuilder | 4.16.0 |
| lib-volume-populator | v3.2.0 |
| osbuild/image-builder | v87.0.0 prototype baseline; worker image pinned by digest |
| OpenShift Container Platform / Kubernetes | 4.22 / 1.35 |
| OpenShift Virtualization | 4.22 |

The listed versions are initial baselines from earlier research, not a tested compatibility matrix or a current latest-release claim. Pin dependencies and deployed images. Verify Go/Kubebuilder/library dependency compatibility when scaffolding; verify worker dependencies, target-cluster population and Helm installation/upgrade during prototype and release tests. Record tested combinations before claiming support. This work is intentionally deferred to implementation under the accepted F9 policy.

## Open design questions

| Question | Owner | Resolve when |
| --- | --- | --- |
| Does the adopted controller-namespace prime/worker topology pass provisioning, selected-node and PV-handoff checks? | Architecture/engineering | First target-cluster prototype |
| What schema validation messages, annotation prefix/key spellings, bounded reason vocabulary and AD-11 ownership-marker/recovery configuration will V1 support? AD-10 fixes API identity; AD-9 fixes status ownership and readiness. | Architecture lead | Before downstream epics are decomposed |
| What authorization/RBAC and namespace protection enforce explicit user-Secret reads, request-owned copies, credential selection and cleanup on every failure/restart path? | Security/platform | Before security approval |
| Can Image Builder v87.0.0 run under the allowed worker security profile and reliably write raw output through the supported PVC-prime topology? | Engineering/security/platform | First target-cluster prototype, before implementation approval |
| What exact versioned record/result schema implements AD-14/AD-15, and what file/device mapping and output checks does the pinned CLI support? AD-8 already fixes digest resolution per attempt and successful-exit semantics. | Architecture/engineering | Before conversion-worker stories are split |
| Which guest architecture/boot mode, storage classes/modes/capacities, and image/resource envelope are in V1? | Engineering/storage/virtualization | After representative target-cluster testing |
| Which OpenShift 4.22 z-streams and Helm chart compatibility are supported? | Platform maintainer | Before release criteria are approved |

## Source references

- [Initiative ticket](../initiative-bootc-volume-populator.md)
- [Product requirements](../prd-bootc-volume-populator/prd-bootc-volume-populator.md)
- [Conversion research and prototype gate](../prd-bootc-volume-populator/addendum.md)
- [Image Builder conversion research](../research-bootc-image-builder-conversion/research-bootc-image-builder-conversion.md)
- [lib-volume-populator provider API](https://pkg.go.dev/github.com/kubernetes-csi/lib-volume-populator/v3/populator-machinery)
- [provider-populator example](https://github.com/kubernetes-csi/lib-volume-populator/tree/master/example/provider-populator)
- [lib-volume-populator releases](https://github.com/kubernetes-csi/lib-volume-populator/releases)
- [OpenShift 4.22 release notes](https://docs.openshift.com/it/documentation/openshift_container_platform/4.22/html/release_notes/ocp-4-22-release-notes)
- [Unified Image Builder usage](https://osbuild.org/docs/developer-guide/projects/image-builder/usage/)
- [Image Builder raw bootc output](https://osbuild.org/docs/user-guide/image-descriptions/bootc/raw/)
- [Image Builder releases](https://github.com/osbuild/image-builder/releases)
- [Kubernetes image pull Secrets](https://kubernetes.io/docs/concepts/containers/images/#specifying-imagepullsecrets-on-a-pod)

## Adopted recovery and cleanup contracts (2026-11-02)

The architecture spine AD-14–AD-16 governs trusted persistence, worker results and failure cleanup. It supersedes the earlier R2-3/R2-4 deferrals; the other architecture and prototype gates remain open.

### Trusted request state

- **Binds:** R5, R6, R8, R9, R10, R11
- **Prevents:** Retry budgets resetting before a worker exists, cleanup losing completion evidence, and user-edited annotations authorizing population.
- **Rule:** The controller is the sole writer of one versioned ConfigMap per original PVC in the protected controller namespace. It is needed to persist preflight failures and retry timing before worker creation and results after worker deletion. Bind it to stable installation identity and original namespace/name/UID; store accepted source identity/digest, selected credential identity/change indicators without credential values, attempt identity, worker/prime/expected-PV identities, retry count/next eligibility/terminal guard, verified result and cleanup obligations. User-facing PVC annotations are a projection. Reserve attempts and charge eligible attempts durably before launching work; repeated callbacks/restarts reuse the reservation rather than increment again. Record the reservation before provider-owned worker/credential/scratch creation (the library may already have provisioned the prime) and bind the fresh worker UID before accepting its result; discover resources after ambiguous create responses instead of launching a second writer. Use resource-version conflicts and identity checks to serialize transitions. Before returning true from PopulateCompleteFn or deleting a successful worker, persist its verified current-attempt result and expected PV; an API-write failure blocks completion and handoff; retain this through library cleanup until final binding and reporting. Workers never write the ConfigMap or receive an API token. For initial admission, create the record and bind its UID in a controller-owned admission marker on the owned prime before any preflight budget is consumed or provider work begins. Validate the prime identity and protect this marker in the controller namespace; absent record alone is never evidence of an unused budget. A marker referencing a missing/different record enters recovery, not fresh admission. Crash recovery may finish an uncharged admission only from matching record/prime evidence; if evidence is ambiguous, require operator intervention. Never remove the marker to reset a live request. After successful handoff the populated bound PVC is not eligible for fresh admission even when the prime is gone. Reconstruct missing/inconsistent state only from sufficient validated owned-resource evidence; otherwise stop new writes and report operator intervention, never assume a fresh budget or success. Retain the record while the original PVC exists, including terminal failure and success, and across uninstall/reinstall without Deployment ownership; delete only after original-PVC deletion and confirmed owned-resource cleanup. Unresolved prime/finalizer obligations keep the record. Markers alone are not ownership proof. ConfigMap access is limited to the controller and authorized administrators; it contains no credential material.

### Worker outcome contract

- **Binds:** R4, R5, R6, R8, R9, R10, R11
- **Prevents:** Log parsing or incompatible worker results changing retry and success decisions after upgrades.
- **Rule:** Use a small versioned structured termination-message result with outcome, stage and a bounded safe category; use terminationMessagePolicy File, never fallback-to-logs, and enforce a size bound below the Kubernetes termination-message limit; sanitize and bound optional diagnostic text. The controller associates the result with the owned worker Pod UID and the AD-14 current attempt; workers do not choose retry budgets. Successful termination is accepted only with a supported result and successful worker exit after builder completion and required persistent-output verification under AD-8. A message alone is not sufficient success evidence. Missing, malformed or unsupported results never establish success. Classify recognizable Kubernetes infrastructure failures using stable pod/container state; where a transient cause is positively established, apply the existing AD-13 budget. Otherwise report an unclassified failure requiring intervention rather than guess a retry class or parse logs. Supported controller upgrades must decode results from workers they adopt; unknown versions follow the same conservative fallback. Persist the accepted outcome before removing its worker. Logs remain optional bounded sanitized diagnostics and never the outcome protocol. The exact encoding, stage/category vocabulary and compatibility tests are a shared implementation contract to settle before independent producers/consumers; no arbitrary worker-provided retry flag is authoritative.

### Cleanup ownership and accepted limitation

- **Binds:** R3, R5, R6, R8, R9, R10, R11
- **Prevents:** Provider cleanup competing with PV handoff or force-removing library/storage finalizers, and retained failed resources being reported as cleaned.
- **Rule:** Keep lib-volume-populator unchanged. The provider stops and confirms termination of owned writers, then deletes its temporary credential copies and scratch with identity checks and API-error retries; preserve original/default Secrets, unrelated resources and completed output. The library owns prime provisioning, PV handoff, prime deletion and its original-PVC finalizer. Do not return successful population to trigger failure cleanup, delete the user's original PVC automatically, or directly remove library/storage finalizers or delete their PVs. Terminal failure alone does not reach normal cleanup in v3.2.0; retain the failed prime and finalizer as applicable, persist the obligation in AD-14 and report actionable operator intervention. Original-PVC deletion may reach library cleanup only if its earlier datasource/storage preconditions permit it; missing inputs can leave resources retained. PopulateCleanupFn must return an error while provider-owned writers, temporary credential copies or scratch cleanup remain outstanding, so the library does not proceed on a false cleanup success. It must not wait for library-owned prime deletion/finalizer removal or final annotation reporting, which follow callback completion; an independent observer tracks these remaining obligations in AD-14. Provider cleanup also reconciles independently when the library cannot invoke it. Retryable attempts may retain prime/output for the next authorized attempt under AD-8, but never permit stale writers or overwrite verified output. A verified result awaiting handoff is preserved, not treated as abandoned partial output. Never reclaim ambiguously owned storage: report resource identities, reason and required administrator action without secrets, and retry safe observations/owned cleanup when possible. Reinstallation resumes these rules under AD-11; it does not promise automatic reclamation of a retained prime. Backend disposal follows the applicable storage reclaim policy, not an assumed delete guarantee. The accepted trade-off is limited automatic failed-output reclamation, with manual recovery for the unmodified library's gaps. Test normal success, terminal failure, original/source deletion, missing storage inputs, interrupted handoff, API-error cleanup and uninstall/reinstall separately.

## Shared-contract refinement (2026-11-02)

[shared-contracts-v1.md](shared-contracts-v1.md), bound by AD-17, now supplies the shared API validation, annotations/reasons, ownership markers, installation/default-Secret configuration, request record and worker outcome schemas. Earlier statements leaving their spellings/encoding open are superseded. These conventions are ready for story decomposition; their implementation and conformance tests remain work to perform. Target-cluster conversion, output mapping, security, boot and storage measurements are execution/acceptance gates rather than prerequisites for planning experiments.

## Story 1.4 implementation contract — 2026-11-09

The approved [VM contracts v2](vm-contracts-v2.md) define configuration-driven output admission (matching claim/prime RWO or RWX; scratch remains Block/RWO), separate bounded scratch result slot, selected Secret virtiofs transport, VM/VMI/launcher/verifier identities, independent restricted read-only verification and retained PV-binding evidence. They supersede Pod-only transport for new v2 requests while preserving v1 fixture records and completed output. Defaults remain directly mounted and may rotate; explicit credentials use authorized filtered copies. Real Filesystem support remains Story 1.5 work. Contract publication and the Block-read probe do not establish appliance, private conversion, handoff or consumer-boot acceptance.

## Story 1.5 dynamic storage sizing correction — 2026-11-10

The [versioned sizing contract](vm-contracts-v2.md#dynamic-sizing-correction--2026-11-10)
supersedes the fixed-source/exact-size admission interpretation. New attempts
accept authenticated bootc sources without a measured-source allowlist. The
controller validates mode/class, positive requested capacity, placement and
credentials/digest; it does not execute source images or claim registry-only
raw sizing. The pinned guest planner generates the manifest for that resolved
source and identical build configuration before conversion. Raw bytes must fit
both the requested PVC and discovered usable destination. Larger PVCs/backing
PVs are valid. No universal filesystem overhead or inferred scratch minimum
comes from the historical 20Gi/40Gi experiment.

Storage admission version 2 and closed outcome schema 3 carry dynamic planning
and verified capacity evidence; retained storage version 1 and legacy v2
payloads/results retain their original semantics. One-writer cessation,
independent GPT/hash verification, retained trusted state, library handoff and
final expected-PV/claim-UID checks remain mandatory. Unknown planning size never
authorizes completion. Source bootability and storage/runtime compatibility
remain target evidence gates; arbitrary non-bootc sources/storage are not promised.

Previous target results are historical fixed-profile evidence. Full correction
regression, real varied-size/non-10Gi target acceptance, independent review and
walkthrough remain pending the parent verification run. See
`docs/story-1.5-sizing-correction-evidence.json`; no prior final ledger proves
this correction.

## Story 1.13 runtime coexistence refinement — 2026-11-11

New opt-in appliance reservations use durable record v3 and
[appliance contracts v3](appliance-contracts-v3.md), with closed schema-4 result
slots. The provider dispatches by the persisted record, retains legacy VM APIs
and RBAC during coexistence, and uses one immutable data ConfigMap and one
restricted nonroot writer Pod. The Go launcher supplies the observed Pod UID,
starts bounded QEMU/readonly credential helper groups, and reaps them before
exit. The packaged Go guest plans/builds/verifies using the frozen Image Builder.
Terminal Pod identity and full container termination must be persisted before
read-only independent verification and trusted handoff. The writer's own
finalizer retains this evidence through stop; no library finalizer changes.
Filesystem output uses exclusive measured-capacity disk.img with 0666 mode for
the measured UID-107 consumer, relying on PVC authorization/namespace isolation.
Legacy fixture/VM records, result decoders and cleanup remain distinct. The
transport prototype alone is not proof of full Go/provider acceptance. Final-3
subsequently passed the measured etl7 packaged-Go matrix and mixed-runtime
lifecycle through verified handoff and external boot; see
`docs/story-1.13-acceptance-index.json`. Untested platform profiles remain gated.
