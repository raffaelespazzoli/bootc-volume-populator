---
title: Bootc Volume Populator
status: final
created: 2026-10-27
updated: 2026-11-01
---

# PRD: Bootc Volume Populator

**V1 target:** OpenShift Virtualization 4.22 on OpenShift Container Platform 4.22, installed through Helm and integrated with the Kubernetes Volume Populators and Data Sources API framework. **Phase gate:** Converter selection remains blocked on a least-privilege prototype that writes to a PVC and boots through the target VM workflow.

## 0. Document Purpose

This PRD defines the v1 behavior and acceptance boundary for the Bootc Volume Populator. It is for the project team and downstream product, UX, architecture, and implementation planning. It builds on the [initiative](../initiative-bootc-volume-populator.md) and [product brief](../brief-bootc-volume-populator/brief-bootc-volume-populator.md); the [addendum](addendum.md) preserves the conversion approach research and technical questions for solution design. The PRD specifies the user-visible capability, Kubernetes resource behavior, security boundary, and measurable outcomes without selecting a conversion engine.

## 1. Vision

OpenShift Virtualization users should be able to turn a bootc container image reference into a persistent, bootable disk through the Kubernetes storage workflow they already use. The populator connects the image reference to a PVC, prepares the disk, and exposes a clear readiness or failure state. Users then attach the populated PVC to a VM through their existing OpenShift Virtualization workflow.

This removes the separate image conversion and artifact-handling step between building a bootc image and running it as a VM. The project aims to increase bootc adoption among OpenShift Virtualization users with a predictable, supportable boot-disk workflow.

The conversion path must meet the project's least-privilege release gate. The conversion engine and exact pod security profile remain open pending a prototype; an implementation that requires an unjustified privileged populator is not acceptable for v1.

## 2. Target User

### Jobs To Be Done

- As an OpenShift platform or virtualization administrator, I want to request a bootable PVC from a bootc image reference so users can run bootc images in VMs without managing a separate conversion pipeline.
- As a developer who builds bootc images, I want conversion and compatibility failures to identify what I need to fix so I can iterate without debugging an opaque storage operation.
- As a cluster administrator, I want the populator's permissions and registry access to be explicit and minimal so I can approve and operate it on a production cluster.

## 3. Glossary

- **bootc image** — A container image that represents a bootable operating system and is used as input to disk population.
- **Image pull spec** — A registry-qualified reference that identifies the bootc image to populate.
- **Populator** — The component that reads the requested bootc image and prepares its bootable disk contents in a PVC.
- **PVC (PersistentVolumeClaim)** — A Kubernetes request for persistent storage. The populator writes the resulting disk contents to the storage associated with the PVC.
- **Data source** — The Kubernetes source resource that carries the bootc image reference and is associated with a PVC through the Kubernetes Volume Populators and Data Sources API framework.
- **OpenShift Virtualization** — The OpenShift capability used by the customer to run virtual machines from persistent storage.
- **Raw disk image** — A bootable virtual disk artifact in raw format. Raw is the required v1 output format.

## 4. Features

### 4.1 Request a bootable disk from a bootc image

**Description:** An administrator provides a bootc image pull spec through a data source that conforms to the Kubernetes Volume Populators and Data Sources API framework, then associates the data source with a PVC to start population. Registry credentials follow adopted architecture AD-7: an explicit namespaced Secret reference, or the configured default when omitted.

**Functional Requirements:**

#### FR-1: Accept a bootc image reference

An authorized user can specify a bootc image pull spec as the source for a disk population request.

**Consequences (testable):**
- The request identifies the image unambiguously, including registry, repository, and tag or digest.
- An invalid or unsupported reference is rejected or reported as a terminal population error with an actionable status reason.

#### FR-2: Use scoped registry credentials

An authorized user can reference credentials required to pull a private bootc image. A name-only namespaced Kubernetes Secret reference is the adopted V1 explicit-credential mechanism; omission selects the configured default.

**Consequences (testable):**
- The populator can pull an image when the referenced credentials are valid and authorized for the registry.
- Credentials are not included in resource status, Kubernetes events, or logs.
- A missing or invalid credential produces a diagnostic that does not reveal credential contents.

#### FR-3: Connect a request to a PVC

An authorized user can request that the populator prepare a PVC from the specified image reference using the supported Kubernetes storage API.

**Consequences (testable):**
- The PVC is not marked ready for VM consumption until population succeeds.
- A PVC can reference the bootc data source through the Kubernetes Volume Populators and Data Sources API framework, including the supported `dataSourceRef` mechanism.
- A successful population exposes a stable ready state that downstream OpenShift Virtualization workflows can consume.
- A PVC provisioning or access failure is distinguishable from an image-pull or conversion failure.

### 4.2 Produce a VM-bootable disk

**Description:** The populator converts the requested bootc image into a raw disk that can boot as a VM under OpenShift Virtualization and writes the result to persistent storage. OpenShift Virtualization also supports QCOW2, but v1 requires raw. The conversion engine remains an implementation decision captured in [addendum.md](addendum.md).

**Functional Requirements:**

#### FR-4: Produce a bootable artifact in the supported format

The populator prepares a raw disk from a supported bootc image that can boot as a VM using the supported OpenShift Virtualization workflow.

**Consequences (testable):**
- A supported image produces a disk that reaches the expected boot state in the supported VM workflow.
- The artifact includes the boot and partition information required by its declared architecture and boot mode.
- Unsupported image configurations fail with a reason that identifies the unsupported condition.

#### FR-5: Persist the completed disk in the PVC

The populator writes the complete disk artifact to the PVC associated with the request.

**Consequences (testable):**
- The disk remains available after the population pod exits or is rescheduled.
- The populator does not report success until the completed artifact is available to the consumer.
- An undersized or incompatible PVC fails with a diagnostic and is not reported as ready.

#### FR-6: Prevent incomplete output from appearing ready

The populator reports readiness only after conversion and storage writes complete successfully.

**Consequences (testable):**
- A failed, interrupted, or partial conversion cannot be mistaken for a bootable disk.
- Reconciliation after a pod restart either safely resumes/retries or reports a recoverable/terminal state without corrupting a previously completed disk.

### 4.3 Operate with least privilege

**Description:** The populator can be installed and run with only the cluster permissions and container privileges required to perform its work. Least privilege is a release gate, not an optional deployment profile. The exact allowed capabilities, SCC, mounts, and service-account permissions must be established by a target-cluster prototype and documented before release.

**Functional Requirements:**

#### FR-7: Minimize runtime permissions

The cluster administrator can install the populator with a documented, least-privilege security profile.

**Consequences (testable):**
- The release documentation enumerates each required service-account permission, security context setting, capability, mount, and device access, with a reason for each.
- The conversion pod does not run with `privileged: true`, use host namespaces, mount host paths, or access host block devices.
- The pod uses the default or a reduced Linux capability set. Any added capability, root execution, or additional permission must be individually justified, limited to the conversion workload, and approved in the reviewed security profile.
- The selected conversion approach passes a prototype on the target OpenShift version before it is treated as supported.

#### FR-8: Limit access to image credentials and output storage

The populator can access only the credentials, request-owned scratch PVC and output PVC needed for the population request.

**Consequences (testable):**
- A population request cannot read unrelated Secrets or write to unrelated PVCs.
- A request cannot use a Secret or PVC outside its authorized namespace and resource scope.
- Negative authorization checks confirm access to unrelated Secrets and PVCs is denied.
- Registry credentials are not persisted into the output disk unless explicitly required by a confirmed product requirement.
- The populator's Kubernetes permissions are scoped to the resources needed for reconciliation and status reporting.

### 4.4 Report progress and failures

**Description:** Users can determine whether a request is waiting for storage, pulling an image, converting, ready, or failed. Failures identify the stage and a useful next action while protecting secret values.

**Functional Requirements:**

#### FR-9: Expose population status

An authorized user can inspect the population state through Kubernetes status and events.

**Consequences (testable):**
- Status distinguishes at least pending, in progress, succeeded, and failed states, with a reason for terminal failure.
- Events and status identify image-pull, conversion, PVC provisioning/access, and unsupported-image failures.
- Status ownership, condition transitions, and retryable versus terminal error reasons follow the selected Kubernetes volume populator/data source API contract.
- Status and events do not expose registry credentials or other secret material.

#### FR-10: Recover from retryable failures

The populator retries or resumes failures that are classified as transient, and reports when user action is required.

**Consequences (testable):**
- A temporary registry or storage interruption does not silently strand the request in an ambiguous state.
- A user can distinguish retryable failures from invalid input or unsupported images.
- Retries do not produce multiple conflicting completed artifacts for one request.

### 4.5 Install and support on the target platform

**Description:** Cluster administrators install the populator with Helm on a supported OpenShift cluster where OpenShift Virtualization is already installed.

**Functional Requirements:**

#### FR-11: Install through Helm

An administrator can install, configure, upgrade, and uninstall the populator using the supported Helm distribution.

**Consequences (testable):**
- Installation prerequisites and supported OpenShift and OpenShift Virtualization versions are documented.
- The v1 Helm installation supports OpenShift Virtualization 4.22 on OpenShift Container Platform 4.22.
- The Helm chart can be installed and upgraded on a clean supported cluster with OpenShift Virtualization already installed; required chart validation and release checks are documented.
- Helm configuration exposes the settings required for supported registry, storage, resource, and security behavior without requiring undocumented manual edits.
- Uninstalling the populator does not delete populated PVCs unless the administrator explicitly requests their deletion.

#### FR-12: Document supported inputs and operational boundaries

An administrator can determine which bootc images, architectures, storage configurations, and VM workflows are supported before creating a request.

**Consequences (testable):**
- Documentation lists supported image characteristics, output format, target platform versions, required PVC configuration, registry credential handling, and least-privilege requirements.
- Unsupported combinations are identified before or during population with an actionable diagnostic.

## 5. Cross-Cutting NFRs and Constraints

- **Security:** Least privilege is a release gate. Registry credentials and other secret values must not appear in status, events, logs, or generated artifacts unless the project explicitly approves their inclusion.
- **Reliability:** Population state must remain accurate across pod restarts and transient storage or registry failures. Partial output must not be marked ready.
- **Compatibility:** The v1 target is OpenShift Virtualization 4.22 on OpenShift Container Platform 4.22. The tested z-stream integration matrix must be documented.
- **Storage:** The populator must document required PVC capacity, volume mode, and access mode. Supported storage classes and modes remain to be established through target-cluster testing.
- **Performance and resource use:** Conversion time, temporary storage requirements, and CPU/memory limits must be characterized during the prototype. No response-time target is set until representative image and storage measurements exist.
- **Observability:** Status and events must provide enough stage and failure detail for an administrator to diagnose image-pull, conversion, and storage errors without access to secret values.

## 6. Non-Goals (Explicit)

- Creating, configuring, starting, or managing a VM.
- Installing or configuring OpenShift Virtualization.
- Converting arbitrary non-bootc container images or general-purpose VM image formats.
- Publishing converted disks to an external image registry or cloud service.
- Selecting or embedding a conversion engine as part of the PRD. The approach is an open solution-design decision documented in the addendum.

## 7. MVP Scope

### 7.1 In Scope

- Accepting a bootc image pull spec through a Kubernetes-native data source/populator workflow.
- Creating a persistent, bootable disk in a PVC that can be consumed through the existing OpenShift Virtualization workflow.
- Pulling private images through the adopted scoped credential reference or configured default under AD-7.
- Exposing readiness, progress, and actionable failure reasons through Kubernetes status and events.
- Helm installation on supported OpenShift clusters with OpenShift Virtualization already installed.
- A conversion approach that passes the least-privilege release gate and is validated on the supported target environment.

### 7.2 Out of Scope for MVP

- Automatic VM creation or launch; the existing OpenShift Virtualization workflow remains responsible for this.
- Broad multi-platform support before the initial architecture and compatibility matrix are validated.
- A finalized throughput or conversion-time SLO before representative prototype measurements are available.

## 8. Success Metrics

There is no current baseline for adoption or a way to measure it. The v1 outcome should be measured by whether the populator removes the out-of-band conversion step for the supported workflow; pilot owners can establish adoption instrumentation later.

**Primary**

- **SM-1: Out-of-band conversion removed** — A supported request can go from a bootc image reference to a ready PVC entirely through the Kubernetes workflow, without a separate conversion action outside the cluster. Target: every supported v1 acceptance case. Validates FR-1, FR-3, FR-5, and FR-11.
- **SM-2: VM boot from populated PVC** — A VM boots successfully from a populator-produced PVC through the existing OpenShift Virtualization workflow for every supported v1 acceptance case. Validates FR-4 through FR-6.

**Secondary**

- **SM-3: Failure diagnosis** — Share of failed pilot requests for which an administrator can identify the failing stage and next action from status/events without inspecting secrets. Validates FR-9 and FR-10.
- **SM-4: Installation success** — Share of supported pilot clusters on which Helm installation completes and the least-privilege profile passes validation. Validates FR-7 and FR-11.

**Counter-metrics**

- **SM-C1: Privilege expansion** — Any requirement to run the converter with `privileged: true`, host namespace access, host path mounts, or host block-device access blocks release. Added capabilities, root execution, or broader API permissions must be justified and approved as part of the least-privilege profile. Counterbalances SM-1 and SM-2.
- **SM-C2: Failure concealment** — A lower visible failure rate does not count as improvement if requests remain pending or partial output is marked ready. Counterbalances SM-2.

## 9. Open Questions

These items remain open with proposed role owners and revisit conditions. Confirm named owners in the project plan.

1. **Conversion approach and least-privilege feasibility — Owner: architecture/engineering lead.** Which approach can produce a raw disk in the requested PVC and boot through OpenShift Virtualization 4.22 while meeting the security gate? Prototype the adopted Image Builder worker direction (AD-6); reopen converter selection if it fails the gate. See the addendum for runtime dependencies and test details. **Blocks architecture and implementation planning until a path passes the gate.**
2. **Platform versions — Owner: platform maintainer.** Which OpenShift Container Platform 4.22 z-streams will be in the tested v1 matrix? Revisit before the supported-version matrix and Helm release criteria are approved.
3. **Architecture and boot modes — Owner: engineering lead.** Which guest architectures and boot modes are in the initial supported image matrix? Revisit after a representative image has booted through the target VM workflow.
4. **Kubernetes API contract — Owner: architecture lead.** AD-10 fixes namespaced BootcImage, group bootc-volume-populator.redhat-cop.com, version v1alpha1 and plural bootcimages. Which detailed schema validations implement the AD-7 fields? Revisit before downstream epics are decomposed.
5. **Registry credentials — Owner: security/platform owner.** The reference mechanism, controller-namespace placement and inward copy direction are adopted in AD-2/AD-4/AD-7. Which RBAC/admission controls and recovery checks enforce the adopted selection policy and namespace boundaries? No additional default repository eligibility policy is required. Resolve before implementation security approval.
6. **PVC compatibility — Owner: storage/virtualization SME.** Which volume modes, access modes, storage classes, and capacity rules must v1 support? Revisit after testing the selected API on target storage classes.
7. **Resource and performance envelope — Owner: engineering lead.** Which representative image sizes and target conversion times should be supported? Revisit after prototype measurements on representative storage.
8. **Internal evaluation horizon and pilot ownership — Owner: project sponsor.** What is the evaluation timeline and which team owns the pilot? Revisit when the pilot is scheduled.

## 10. Assumptions Index

- The former §4.1/FR-2 Secret-reference assumption is resolved by adopted AD-7. Security enforcement remains an open gate in §9.5.

## Architecture linkage (2026-11-01)

Implementation placement and credential handoff are governed by the [architecture spine](../architecture-bootc-volume-populator/architecture-bootc-volume-populator.md), AD-2/AD-4/AD-7. PVC primes and workers reside in the controller namespace; original claims and datasources stay in the user namespace. Workers mount the local default credential or a temporary inward copy of an authorized user Secret. Copies must be deleted after success or failure, including cancellation/deletion/restart recovery; originals and the default remain intact. FR-7/FR-8 authorization and least-privilege gates still apply.

FR-9 implementation decision (AD-9): expose per-request phase, stage, safe reason, retryability and attempt identity through controller-owned annotations and events on the original PVC. Keep Kubernetes binding status authoritative; success also requires verified conversion and binding of the expected populated PV. Reusing a datasource does not merge request status.

FR-6/FR-9/FR-11 lifecycle decision (AD-11): controller restart/upgrade adopts existing workers using termination status. Failure events may include bounded sanitized log excerpts. Normal uninstall deliberately leaves runtime resources, including temporary credentials, and accepts interrupted PV handoff; cleanup resumes with an available reinstalled controller. Stable soft ownership markers support recovery without Deployment-triggered garbage collection. Selected Helm packaging defaults govern CRD removal and must be documented; explicit namespace/resource deletion is outside runtime retention.

FR-2/FR-5/FR-9/FR-12 implementation decision (AD-12): controller performs credential/registry authentication, digest resolution and scratch/output capacity preflight; worker owns image/build validation and runtime error detection. Separate scratch and output-prime PVCs support conversion, with request-owned lifecycle and AD-11 uninstall retention. Capacity policy and supported output mapping require prototype evidence; preflight does not eliminate runtime failures.

### Credential selection, input changes and bounded retries (2026-11-01)

AD-7 selects an explicit `pullSecretRef` first; an invalid explicit reference fails without fallback. If omitted, use the configured default Secret without additional default-credential eligibility policy. If neither is configured, pull anonymously. An invalid configured default fails rather than falling back to anonymous. Existing namespace/RBAC boundaries and registry permissions still apply.

AD-8 ignores datasource/credential changes during a running attempt and after successful population. Finish handoff of already verified output without rebuilding it. A retry after failure rereads the current datasource identity/spec and selected credentials and resolves the image again; a replacement source UID is recorded as the new attempt input. Missing/invalid current input fails preflight. Freeze credential consumption for the running attempt: the directly mounted default Secret may update, so the worker must use an attempt-local credential snapshot without reloading it. Exact credential-file mechanism remains an implementation/prototype detail.

AD-13 defaults to **three automatic retries after the initial attempt (four total)**, with delays **30 seconds, 2 minutes, 5 minutes**. Retry transient registry/network/storage failures. Invalid input, rejected credentials, unsupported configuration and insufficient capacity fail immediately with user-action guidance. Failed preflight cycles consume the same budget; polling and scheduling waits do not. Persist count, next retry time and terminal guard across reconciliation/restarts. Relevant datasource or selected-credential configuration changes reopen terminal/exhausted requests with a fresh budget; changes within an active retry sequence do not reset it. Remote tag changes alone do not reopen a stopped request. Never reopen a successfully populated PVC. The limit may be administrator-configurable (default three), without a new datasource field.

R2-3 and R2-4 were reopened and their design directions adopted on 2026-11-02: AD-14 uses a protected controller-owned ConfigMap for trusted request state, conservative reconstruction and request-lifetime retention through uninstall/reinstall; AD-15 uses versioned structured worker outcomes with controller-owned retry policy, never treating missing results as success or parsing logs as the protocol. AD-16 keeps lib-volume-populator unchanged: the provider cleans its owned workers, temporary credential copies and scratch, while failed primes/finalizers remain retained with actionable operator intervention where safe library cleanup is unavailable. Preserve verified/completed output and retain unresolved cleanup obligations; ambiguous ownership requires intervention. Detailed shared schemas and runtime validation remain prerequisites, and the prototype and least-privilege gates remain open.
