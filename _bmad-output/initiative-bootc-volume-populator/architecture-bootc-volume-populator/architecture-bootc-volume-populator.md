---
name: Bootc Volume Populator
type: architecture-spine
purpose: build-substrate
altitude: initiative
paradigm: declarative Kubernetes volume-populator controller with provider callbacks and request-scoped conversion workers
scope: V1 bootc image to bootable raw PVC workflow
status: draft
created: 2026-10-27
updated: 2026-12-03
binds: [R1, R2, R3, R4, R5, R6, R7, R8, R9, R10, R11, R12, C1, C2, C3, C4, C5, C6, C7, C8]
sources:
  - _bmad-output/initiative-bootc-volume-populator/initiative-bootc-volume-populator.md
  - _bmad-output/initiative-bootc-volume-populator/prd-bootc-volume-populator/prd-bootc-volume-populator.md
  - _bmad-output/initiative-bootc-volume-populator/prd-bootc-volume-populator/addendum.md
  - _bmad-output/initiative-bootc-volume-populator/research-bootc-image-builder-conversion/research-bootc-image-builder-conversion.md
---

# Architecture Spine — Bootc Volume Populator

## Design Paradigm

Declarative volume population: a namespaced source resource and PVC express the desired disk; the lib-volume-populator controller reconciles the PVC through provider callbacks; callbacks manage one active conversion worker per request; only a verified raw disk becomes consumable by the existing VM workflow.

## Invariants & Rules

**2026-11-08 adopted revision:** AD-18 selects disposable Fedora bootc-derived worker VMs and a Quay containerDisk delivery pipeline. It supersedes pod-only worker wording and the blanket worker-VM/publication exclusions below. Existing Pod-UID/result transport contracts require explicit migration before production implementation; their isolation, recovery and handoff guarantees remain binding.

**2026-12-03 privilege-placement amendment:** AD-4 now scopes the privileged/hostPath/node-device prohibition to tenant namespaces and the long-lived controller. Operator-owned conversion workers in the protected controller namespace may use a measured elevated profile (including privileged nested builders) when justified and recorded. Story 1.17 spikes a FlightCtl-style nested `bootc-image-builder` → raw-on-PVC path; it does not by itself retire AD-18 or the appliance contracts.


### AD-1 — Use provider-populator orchestration

- **Binds:** R1, R3, R5, R6, R9, R10, C8
- **Prevents:** Independent components implementing incompatible PVC selection, population lifecycle, completion, and cleanup behavior.
- **Rule:** Build the populator with `lib-volume-populator` provider-function integration. Provider callbacks initiate work, report completion, and clean up request resources; the library owns the volume-populator PVC lifecycle and feedback path. Use the source API identity fixed by AD-10.

### AD-2 — Isolate conversion in a request-scoped worker [ADOPTED]

- **Binds:** R4, R5, R6, R7, R8, R10
- **Prevents:** Conversion execution and volume mounts sharing the long-lived controller process or granting workers the controller service identity. Controller credential access is restricted to AD-12 preflight.
- **Rule:** Provider callbacks create, observe, and clean up a separate conversion VM per request under AD-18. Identify a request by the original PVC namespace and immutable UID. Configure the library working Namespace to the controller namespace; place PVC prime and worker there. The datasource and original PVC remain in the user namespace, outside the controller namespace: v3.2.0 ignores original claims in its working namespace. The worker mounts only its scratch PVC, output prime and selected local credential; conversion remains outside the controller process. The library rebinds the populated PV from the prime to the original user PVC; no disk copy is required for that handoff. Reserve the controller namespace for operator-managed resources and deny tenant workload creation or mutation there. Validate provisioning, node placement and PV handoff on the target cluster.

### AD-3 — Gate artifact handoff on verified output

- **Binds:** R4, R5, R6, R9, R10, C2
- **Prevents:** Partial, failed, or interrupted disk output becoming visible as a successful boot disk.
- **Rule:** Produce raw output only. The provider completion callback returns success only after the worker has completed conversion and verified the full artifact on persistent PVC-backed storage. Expose pending, in-progress, succeeded, and failed states. Transition retryable failures from in-progress back to pending while preserving the stage/reason and retryability; transition user-action or unsupported-input failures to terminal failed. Distinguish PVC provisioning/access failures from image-pull and conversion failures. After controller or worker restart/reschedule, reconcile idempotently: resume or retry safely without corrupting a completed disk. Cleanup must not remove a completed output. Invalid references must fail with an actionable terminal reason. AD-9 fixes status ownership and consumer success; exact annotation keys and reason vocabulary are chosen before implementation.

### AD-4 — Scope authorization and secret exposure to one request [ADOPTED]

- **Binds:** R2, R8, R9, C3, C4
- **Prevents:** A population request reading another request's credentials or storage, or secret values escaping through diagnostics.
- **Rule:** Grant the controller only the access needed for PVC/source reconciliation, request workers, feedback, authorized reads of explicitly referenced user Secrets and the selected default Secret for registry preflight, and creation/deletion of its temporary copies in the controller namespace. Workers have no Secret API access and no controller service-account identity or token; mount only their request scratch and output volumes plus the selected credential read-only. Keep the default Secret in the controller namespace; never copy it into user namespaces. For an explicit pullSecretRef, authorize the reference before copying its supported credential data into a request-scoped Secret in the controller namespace. Do not copy user ownerReferences or arbitrary metadata. Temporary copy identity and ownership must bind to the original PVC namespace/UID and current attempt under AD-8, avoid collisions with existing Secrets, and allow deletion only of controller-owned copies. Reconcile copy cleanup after success, failure, cancellation, request deletion and controller restart, independently of the library normal-success cleanup callback. Stop the associated worker and delete its copy when the attempt ends; a retry establishes its own authorized copy before starting. Subject to the controller-uninstall exception in AD-11, retain cleanup work until deletion succeeds; do not treat unavailable API access as successful cleanup. Never delete the original user Secret or configured default Secret. Negative tests must deny access to unrelated Secrets/PVCs and tenant access to the controller namespace. Enumerate every permission, capability, mount and device access. Never expose credentials in status, events, logs or disk output unless explicitly approved. **Privilege placement (amended 2026-12-03):** Forbid privileged containers, host namespaces, hostPath mounts and node block-device access in tenant namespaces and on the long-lived controller. Operator-owned conversion workers in the protected controller namespace may use privileged execution, justified hostPath/devices and nested builder containers when the measured profile is recorded and scoped to a dedicated worker service account/SCC (or equivalent); namespace placement is containment, not proof of minimality. Root and privileged builder execution inside an isolated guest remain allowed. Individually justify and approve any elevation outside that scope. Story 1.17 evaluates whether a privileged nested-builder Pod writing raw to the PVC prime should replace guest isolation; adoption requires an explicit follow-up AD, not a green spike alone.

### AD-5 — Keep the product boundary at the populated PVC

- **Binds:** R3, R4, R11, C1, C5, C7
- **Prevents:** Populator components duplicating VM lifecycle or silently expanding the supported platform/storage surface.
- **Rule:** Helm installs the source API, populator registration, controller, and required runtime resources for OpenShift Container Platform and OpenShift Virtualization 4.22. The supported z-stream, storage, volume/access mode, capacity, guest architecture, and boot-mode matrices must be documented from target-cluster evidence. Stop after the PVC is ready; creation and launch of the consumer VM remain the consumer's responsibility. Disposable worker VM lifecycle is internal to the provider under AD-18. Do not install/configure OpenShift Virtualization, convert arbitrary non-bootc images, or publish user output disks to external services. AD-18 permits publishing the reusable worker appliance to Quay. Uninstall preserves populated claims by default and follows AD-11 for active resources and recovery.

### AD-6 — Run unified Image Builder CLI in each conversion worker [ADOPTED]

- **Binds:** R4, R5, R7, R8, R10, C2, C3
- **Prevents:** Independently implemented workers choosing different disk-building engines, image staging behavior, or output contracts.
- **Rule:** Each request-scoped Fedora worker VM runs the unified `osbuild/image-builder` CLI as the V1 conversion engine. The worker first makes the authorized bootc image available in its own container storage, then invokes Image Builder to produce raw output at the request's PVC-backed output path. Provider callbacks remain responsible for creating, observing, completing, and cleaning up the worker; do not launch a nested builder pod. Pin the worker containerDisk image and conversion tooling by digest under AD-18. Supply the conversion code through cloud-init. Treat the CLI version and raw-output path as implementation details behind the worker boundary. This direction remains subject to the least-privilege and end-to-end prototype gate; reopen it if the target OpenShift profile cannot meet that gate.

### AD-7 — Keep the datasource spec to image and pull-secret reference [ADOPTED]

- **Binds:** R1, R2, R3, R8, C3
- **Prevents:** Producers and consumers implementing incompatible source fields or embedding registry credentials in the source object.
- **Rule:** The namespaced datasource has exactly two V1 spec fields: required image, a registry-qualified OCI tag-or-digest reference; and optional pullSecretRef, a name-only Kubernetes Secret reference for application-level source-image authentication. It does not configure the worker pod imagePullSecrets. Resolve an explicit reference in the datasource/user namespace and accept kubernetes.io/dockerconfigjson with .dockerconfigjson or kubernetes.io/dockercfg with .dockercfg. The controller copies that authorized credential into a request-scoped temporary Secret in its own namespace; the worker mounts the copy read-only. Delete the copy after success or failure and on all abandonment/recovery paths under AD-4. If the field is omitted and a default source-pull Secret is configured, use it without any additional per-request eligibility or repository allowlist policy; the worker mounts it directly in the controller namespace; it is shared configuration and is neither copied nor deleted by request cleanup. If neither explicit nor default credentials are configured, attempt an anonymous pull. An invalid explicit reference or invalid configured default is an error, never a reason to fall back to another credential or anonymous access. Existing namespace/RBAC boundaries and registry credential permissions still apply. Credentials are never stored in the datasource. V1 datasource and original PVC are in the same user namespace; cross-namespace datasource references are not enabled by this internal credential-copy mechanism. Use the API identity fixed by AD-10; per-request population state belongs to original-PVC annotations under AD-9.

### AD-8 — Resolve images and track completion per attempt [ADOPTED]

- **Binds:** R1, R4, R5, R6, R9, R10
- **Prevents:** Tag changes during conversion, stale workers reporting success or deleting newer credentials, and mixing partial outputs from different images.
- **Rule:** Freeze the accepted source identity and resolved image digest within each conversion attempt. Pass only a digest-qualified source image to the worker. Resolve tag inputs anew for a new attempt; different attempts may intentionally use different digests. Explicit digest inputs remain fixed. Reconciliation or controller restart of an existing attempt must reuse its accepted digest, not create a new resolution. Each new attempt creates a fresh worker pod; its Kubernetes UID identifies that attempt within the original PVC namespace/UID request. Bind the temporary credential copy and completion result to that attempt; stale workers/results/cleanup cannot affect a newer attempt. Allow only one writer to the prime; stop the previous worker before another writes. The prime may be reused, but a changed-digest retry must start clean rather than resume incompatible partial output; never overwrite completed output. PopulateCompleteFn returns true only for the expected current worker's successful result. The worker exits successfully only after Image Builder succeeds and the required raw output has been written and verified on the prime. Retain the successful pod result until handoff or persist an equivalent attempt-bound result before deleting the pod, so restart cannot lose completion. A separate evidence artifact, checksum service or VM boot per request is not required. Reuse Image Builder's artifact behavior; verify the file/device mapping for each supported PVC mode before implementation. Ignore datasource edits/replacement while a worker is running; retain the accepted source identity and digest. Credential rotation does not itself restart an attempt or reset its budget. After verified conversion, finish handoff of that output rather than rebuild; after successful population ignore subsequent changes. Before a retry after failure, reread the currently referenced datasource (including its current UID) and selected credentials, and resolve its current image again. Missing or invalid current inputs fail preflight; never silently reuse stale inputs. User clarification (2026-11-09): reread selected credentials for every new PVC and new attempt. The directly mounted default Secret remains mutable and may rotate between preflight and startup or during use; no credential snapshot or equality with preflight bytes is required for that default. A worker may consume updated mounted credentials. Actual authentication failures remain safely reported failures with no fallback. Explicit credentials retain AD-7 request-owned copy isolation; this does not require synchronizing later source edits into existing copies. AD-13 governs retry limits and recovery.

### AD-9 — Report request state on the original PVC [ADOPTED]

- **Binds:** R3, R5, R6, R9, R10
- **Prevents:** Concurrent PVCs overwriting shared datasource progress, competing status writers, and conversion completion being reported as consumer readiness before PV handoff.
- **Rule:** Emit population lifecycle, stage-transition and actionable failure events against the original user PVC, correlated by namespace/UID and current attempt. Persist the request phase (pending, in-progress, succeeded, failed), stage, safe reason, retryability and current attempt identity in controller-owned annotations on that same PVC. The populator controller/provider is the sole logical writer of its dedicated annotation keys; workers do not patch PVCs. Preserve unrelated annotations and use conflict-aware updates with original-PVC UID and current-attempt checks. Kubernetes remains the owner of PVC binding status; do not set PVC status.phase or claim custom conditions as the populator's own lifecycle. The library owns PV handoff and may emit its lifecycle events against the original PVC. Provider completion under AD-8 means artifact completion only: persist succeeded only after current-attempt verified conversion and observation that the original PVC is Bound to the expected populated PV, whose claimRef identifies that PVC UID. Controller-side observation of original-PVC/PV changes continues after provider population callbacks stop and reconciles final annotations using the retained current-attempt result; final success must not depend on another PopulateCompleteFn invocation. Retain the result across library cleanup until final state is recorded. While handoff is pending, retain in-progress with a binding stage and report binding errors without claiming readiness. Events explain transitions; annotations retain the latest state after event expiry. A shared datasource has no single per-request population phase. Do not introduce a separate request-status CR or add datasource spec fields. Optional percentage progress is reported only when reliable; 100 percent never establishes readiness. Annotation contents and events must exclude secrets. Treat annotations as observable state, not authorization or sufficient proof of completion: validate against owned worker/result and PV/PVC state after restart, because PVC editors may alter metadata. Define the common annotation prefix/key spellings and bounded reason vocabulary before implementing producers or consumers.

### AD-10 — Use one BootcImage API identity [ADOPTED]

- **Binds:** R1, R2, R3, R11, R12, C8
- **Prevents:** CRD, controller, populator registration, Helm and clients selecting incompatible datasource resource identities.
- **Rule:** The namespaced datasource uses API group `bootc-volume-populator.redhat-cop.com`, kind `BootcImage`, version `v1alpha1`, and plural `bootcimages`. Its apiVersion is `bootc-volume-populator.redhat-cop.com/v1alpha1` and its CRD name is `bootcimages.bootc-volume-populator.redhat-cop.com`. Align generated Go API types, CRD, controller group/kind selection, populator registration, Helm and examples to this identity. The original PVC dataSourceRef supplies apiGroup `bootc-volume-populator.redhat-cop.com`, kind `BootcImage` and the source name; it has no version field. Preserve AD-7's two spec fields and same-user-namespace reference rule, and AD-9's original-PVC population status. API compatibility changes require an explicit architecture decision; the alpha version is not a claim of stable compatibility.

### AD-11 — Preserve attempts across controller lifecycle changes [ADOPTED]

- **Binds:** R5, R6, R7, R8, R9, R10, R11
- **Prevents:** Upgrades restarting valid conversion work, uninstall silently deleting active output, and reinstallation confusing old resources with unrelated workloads.
- **Rule:** A replacement controller, whether the same or a newer version, discovers and adopts existing workers and observes their Kubernetes termination status under AD-8; supported upgrades preserve this contract and its resource metadata. Do not restart an attempt solely because the controller changed. Successful worker termination still requires the AD-9 expected-PV binding check before consumer-visible success. On worker failure, emit an event against the original PVC with worker reference and a bounded sanitized log excerpt when available; do not require semantic log interpretation or log availability to report failure. Suppress excerpts that cannot be safely sanitized; retain a safe reason. Grant only justified log-read access for owned workers. Uninstall does not drain, cancel or clean up existing dynamically created workers, scratch PVCs, PVC primes or temporary user-Secret copies. Preserve populated user PVCs. Accept interrupted PV handoff and retained temporary credentials while no controller is present; automatic cleanup resumes when an authorized controller is reinstalled and API operations succeed. Use labels/annotations identifying stable installation identity, original PVC namespace/UID and attempt identity (where applicable) on runtime resources; do not use Deployment ownerReferences or another ownership chain that garbage-collects them when the controller is removed. Deployment UID alone is not a stable installation identity. Reinstallation must reuse the installation identity and validate resource relationships before adoption or deletion; markers alone are not authorization. Preserve unrelated resources and successfully populated output. If original inputs are missing, report recoverable/manual intervention needs rather than inventing a new request. Use the selected Helm packaging's default CRD lifecycle without custom preservation/deletion hooks; document and test the concrete default during chart implementation. These retention guarantees concern normal controller/Helm removal, not explicit namespace or resource deletion. AD-4 cleanup is conditional on controller availability; removal of the controller is an explicit exception to immediate cleanup.

### AD-12 — Controller validates access and sizes two worker volumes [ADOPTED]

- **Binds:** R1, R2, R4, R5, R7, R8, R9, R10, R12, C5, C6
- **Prevents:** Components disagreeing on credential/capacity validation ownership, downloading into the output volume unintentionally, or leaving scratch resources outside request lifecycle control.
- **Rule:** The controller checks selected credential availability, reference authorization and supported format, authenticates to the requested registry/repository, and resolves the per-attempt digest before worker launch under AD-8. Controller registry network access and handling of selected/default credentials are explicit security-profile responsibilities; keep credentials out of diagnostics and restrict their use to the authorized registry. The controller validates requested storage modes and scratch/output capacity against a supported, evidence-backed sizing policy before conversion. OCI compressed download size alone is not sufficient for unpacked image, build workspace or final disk requirements. Do not silently claim capacity validation when required sizing information/policy is unavailable; report an actionable unsupported/preflight failure. Each worker uses two PVCs in the controller namespace: a scratch PVC for downloaded image/container storage and build workspace, and the library-managed output PVC prime for the raw disk. The provider creates/manages scratch; the library creates/manages the prime. The original user PVC remains the final claim, not a third worker-mounted volume. Validate compatible storage topology/node placement for both volumes; do not require scratch binding before worker scheduling when its StorageClass uses WaitForFirstConsumer. Worker startup verifies both mounts/devices before conversion. Configure Image Builder and image storage to use scratch and the intended output path; verify exact mapping in the prototype. The worker validates image/build compatibility, performs pull/conversion/output checks and reports runtime failures, including authentication expiry and out-of-space despite preflight. The controller observes provisioning/scheduling/mount/binding failures and maps preflight and worker outcomes to AD-9 state/events with stage, safe reason, retryability and next action. Use a small structured worker failure result for stable categories rather than parsing logs; exact encoding/codes are implementation details. Scratch is request-owned with AD-11 soft markers and attempt association; stop its writer before cleanup/reset and never delete completed output. Clean scratch after successful handoff or abandonment and safely reset/reuse or replace it for retries without mixing incompatible images. Uninstall leaves scratch alongside the other runtime resources under AD-11. Exact scratch sizing, storage defaults, reset policy and file/block integration must be validated before supporting the configuration.

Dependency direction:

```mermaid
flowchart LR
  User[Authorized user] -->|creates| Source[Bootc source resource]
  User -->|creates with dataSourceRef| Claim[Requested PVC]
  Source -->|referenced by| Claim
  Claim -->|observed by| Controller[lib-volume-populator controller]
  Source -->|read through provider callbacks| Controller
  Controller -->|invokes| Callbacks[Provider callbacks]
  Callbacks -->|create observe clean up| Worker[Per-request conversion pod with Image Builder CLI]
  Worker -->|pulls with scoped credentials| Registry[OCI registry]
  Callbacks -->|authenticate and resolve digest| Registry
  Worker -->|builds raw disk and writes output| Prime[PVC prime in controller namespace]
  Callbacks -->|create and manage| Scratch[Scratch PVC in controller namespace]
  Worker -->|image storage and workspace| Scratch
  Storage[CSI storage] --> Scratch
  Storage --> Prime
  Controller -->|binds and reports completion| Claim
  VM[Existing OpenShift Virtualization workflow] -->|consumes ready claim| Claim
```

### AD-13 — Bound retries and reopen on corrected inputs [ADOPTED]

- **Binds:** R9, R10
- **Prevents:** Unbounded costly conversions, restart-reset retry loops and permanently stranded requests after corrected input.
- **Rule:** Default to three automatic retries after the initial attempt (four attempts total), delayed 30 seconds, 2 minutes and 5 minutes after successive retryable failures. Retry transient registry/network/storage failures; invalid input, rejected credentials, unsupported configurations and insufficient capacity require user action and fail immediately. Count failed preflight cycles as well as launched conversion attempts against this budget; normal polling, scheduling waits and controller reconciliation are not new attempts. Persist the retry count, next eligible retry time and terminal guard across controller restarts; repeated library callbacks must not launch work after terminal failure or exhaustion. A relevant datasource or selected-credential configuration change after terminal failure/exhaustion reopens the request with a fresh budget and fresh preflight. Changes consumed during the existing retry sequence do not reset that budget. Remote tag movement alone is not a reopening trigger. Successful requests never reopen. Expose exhaustion and required corrective action through original-PVC events/annotations. The retry limit may be an administrator configuration with default three; add no datasource spec field. Trusted persistence follows AD-14; worker outcomes follow AD-15.

### AD-14 — Keep trusted request state in the controller namespace [ADOPTED]

- **Binds:** R5, R6, R8, R9, R10, R11
- **Prevents:** Retry budgets resetting before a worker exists, cleanup losing completion evidence, and user-edited annotations authorizing population.
- **Rule:** The controller is the sole writer of one versioned ConfigMap per original PVC in the protected controller namespace. It is needed to persist preflight failures and retry timing before worker creation and results after worker deletion. Bind it to stable installation identity and original namespace/name/UID; store accepted source identity/digest, selected credential identity/change indicators without credential values, attempt identity, worker/prime/expected-PV identities, retry count/next eligibility/terminal guard, verified result and cleanup obligations. User-facing PVC annotations are a projection. Reserve attempts and charge eligible attempts durably before launching work; repeated callbacks/restarts reuse the reservation rather than increment again. Record the reservation before provider-owned worker/credential/scratch creation (the library may already have provisioned the prime) and bind the fresh worker UID before accepting its result; discover resources after ambiguous create responses instead of launching a second writer. Use resource-version conflicts and identity checks to serialize transitions. Before returning true from PopulateCompleteFn or deleting a successful worker, persist its verified current-attempt result and expected PV; an API-write failure blocks completion and handoff; retain this through library cleanup until final binding and reporting. Workers never write the ConfigMap or receive an API token. For initial admission, create the record and bind its UID in a controller-owned admission marker on the owned prime before any preflight budget is consumed or provider work begins. Validate the prime identity and protect this marker in the controller namespace; absent record alone is never evidence of an unused budget. A marker referencing a missing/different record enters recovery, not fresh admission. Crash recovery may finish an uncharged admission only from matching record/prime evidence; if evidence is ambiguous, require operator intervention. Never remove the marker to reset a live request. After successful handoff the populated bound PVC is not eligible for fresh admission even when the prime is gone. Reconstruct missing/inconsistent state only from sufficient validated owned-resource evidence; otherwise stop new writes and report operator intervention, never assume a fresh budget or success. Retain the record while the original PVC exists, including terminal failure and success, and across uninstall/reinstall without Deployment ownership; delete only after original-PVC deletion and confirmed owned-resource cleanup. Unresolved prime/finalizer obligations keep the record. Markers alone are not ownership proof. ConfigMap access is limited to the controller and authorized administrators; it contains no credential material.

### AD-15 — Use a bounded versioned worker outcome [ADOPTED]

- **Binds:** R4, R5, R6, R8, R9, R10, R11
- **Prevents:** Log parsing or incompatible worker results changing retry and success decisions after upgrades.
- **Rule:** Use a small versioned structured termination-message result with outcome, stage and a bounded safe category; use terminationMessagePolicy File, never fallback-to-logs, and enforce a size bound below the Kubernetes termination-message limit; sanitize and bound optional diagnostic text. The controller associates the result with the owned worker Pod UID and the AD-14 current attempt; workers do not choose retry budgets. Successful termination is accepted only with a supported result and successful worker exit after builder completion and required persistent-output verification under AD-8. A message alone is not sufficient success evidence. Missing, malformed or unsupported results never establish success. Classify recognizable Kubernetes infrastructure failures using stable pod/container state; where a transient cause is positively established, apply the existing AD-13 budget. Otherwise report an unclassified failure requiring intervention rather than guess a retry class or parse logs. Supported controller upgrades must decode results from workers they adopt; unknown versions follow the same conservative fallback. Persist the accepted outcome before removing its worker. Logs remain optional bounded sanitized diagnostics and never the outcome protocol. AD-17/shared-contracts-v1.md fixes encoding and stage/category vocabulary; implement shared compatibility tests before independently changing producers/consumers; no arbitrary worker-provided retry flag is authoritative.

### AD-16 — Keep library ownership and report retained failed storage [ADOPTED]

- **Binds:** R3, R5, R6, R8, R9, R10, R11
- **Prevents:** Provider cleanup competing with PV handoff or force-removing library/storage finalizers, and retained failed resources being reported as cleaned.
- **Rule:** Keep lib-volume-populator unchanged. The provider stops and confirms termination of owned writers, then deletes its temporary credential copies and scratch with identity checks and API-error retries; preserve original/default Secrets, unrelated resources and completed output. The library owns prime provisioning, PV handoff, prime deletion and its original-PVC finalizer. Do not return successful population to trigger failure cleanup, delete the user's original PVC automatically, or directly remove library/storage finalizers or delete their PVs. Terminal failure alone does not reach normal cleanup in v3.2.0; retain the failed prime and finalizer as applicable, persist the obligation in AD-14 and report actionable operator intervention. Original-PVC deletion may reach library cleanup only if its earlier datasource/storage preconditions permit it; missing inputs can leave resources retained. PopulateCleanupFn must return an error while provider-owned writers, temporary credential copies or scratch cleanup remain outstanding, so the library does not proceed on a false cleanup success. It must not wait for library-owned prime deletion/finalizer removal or final annotation reporting, which follow callback completion; an independent observer tracks these remaining obligations in AD-14. Provider cleanup also reconciles independently when the library cannot invoke it. Retryable attempts may retain prime/output for the next authorized attempt under AD-8, but never permit stale writers or overwrite verified output. A verified result awaiting handoff is preserved, not treated as abandoned partial output. Never reclaim ambiguously owned storage: report resource identities, reason and required administrator action without secrets, and retry safe observations/owned cleanup when possible. Reinstallation resumes these rules under AD-11; it does not promise automatic reclamation of a retained prime. Backend disposal follows the applicable storage reclaim policy, not an assumed delete guarantee. The accepted trade-off is limited automatic failed-output reclamation, with manual recovery for the unmodified library's gaps. Test normal success, terminal failure, original/source deletion, missing storage inputs, interrupted handoff, API-error cleanup and uninstall/reinstall separately.

### AD-17 — Share one versioned implementation contract [ADOPTED]

- **Binds:** R1, R2, R3, R5, R6, R8, R9, R10, R11, R12
- **Prevents:** Independently implemented API, controller, worker, chart and recovery code choosing incompatible metadata or serialized state.
- **Rule:** Use [V1 shared contracts](shared-contracts-v1.md) for validation semantics, annotation/reason vocabulary, stable ownership and installation identity, trusted ConfigMap JSON and termination-result JSON. Use the administrator-provided controller-only fingerprint key to compare credential content, excluding metadata-only edits from AD-13 reopening; key loss/replacement requires recovery without resetting budgets. Producers and consumers change together with shared fixtures and compatibility checks. These are the initial implementation contracts behind AD-1–AD-16, not additional datasource fields or proof of platform support. Prototype-derived output/security/storage decisions are explicit experimental work and acceptance gates; they do not prevent planning those experiments. Preserve the requirement to resolve shared contracts before implementing their consumers independently.

### AD-18 — Use a Fedora bootc-derived VM worker appliance [ADOPTED 2026-11-08]

- **Binds:** R4, R5, R6, R7, R8, R10, R11, R12
- **Prevents:** Reintroducing the pod SELinux dead end, conflating bootc OCI images with VM disks, or building a worker OS on every population request.
- **Rule:** Build a Fedora bootc worker OS image, convert it to a bootable VM disk, package that disk as a containerDisk image, and publish built images to `quay.io/raffaelespazzoli/<image-name>`. Launch disposable worker VMs from the pinned containerDisk digest and supply the existing conversion code through cloud-init. Follow [the adopted VM worker design](vm-worker-architecture.md) for build provenance, guest isolation, serial logs, bounded shutdown and implementation gates. Root/privileged builder execution remains allowed inside the guest; AD-4's 2026-12-03 amendment separately permits measured elevation for operator-owned controller-namespace workers. Node-level access must still be justified and recorded; tenant namespaces and the controller stay non-elevated. Worker lifecycle and worker-appliance publication are in scope; consumer VM lifecycle and user-output publication remain out of scope. AD-8/AD-15/AD-17's Pod-specific identity/result transport requires a versioned follow-up contract before controller integration. Preserve all existing request, one-writer, credential, durable-state and handoff guarantees. Story 1.17 may propose superseding this VM/appliance delivery with a privileged nested-builder Pod; until that follow-up AD lands, treat this rule as the current product path.

## Consistency Conventions

| Concern | Convention |
| --- | --- |
| Naming | The claim namespace and immutable PVC UID are the request identity across source, worker, events, retries, and cleanup; derive worker resources from that request identity and distinguish attempts by fresh worker Pod UID (AD-8). Datasource API names are fixed by AD-10. |
| Data and formats | V1 output is raw. Do not include registry credentials in any persisted artifact or diagnostic. Image references identify registry, repository, and tag or digest. |
| State and errors | Provider completion gates artifact handoff; AD-9 gates user-visible success on the expected PV binding. Report pending, in-progress, succeeded, and failed; retryable errors return to pending with stage/reason preserved, while terminal user-action errors move to failed. Distinguish storage, image-pull, conversion, and unsupported-input failures. Reconciliation is restart-safe and idempotent. Keep secret values out of messages. |
| Authorization | Datasource, original PVC and explicit Secret reference share the user namespace. The controller authorizes and copies the explicit credential inward; the worker mounts that local copy or the local default. Tenant users cannot create or mutate workloads in the controller namespace. Never infer authorization from a PVC reference alone. |
| Operations | Use Helm for install, upgrade, and uninstall. Keep populated PVCs and dynamically created attempt resources on uninstall under AD-11; resume cleanup after reinstallation. Test the converter and PVC-prime topology on the supported OpenShift 4.22 z-stream matrix before release. |

## Stack

These versions are initial baselines, not a tested compatibility matrix or a permanent latest-release claim. Pin dependencies and deployed artifacts. Verify build compatibility during scaffolding and platform, worker and Helm compatibility during prototype/release testing; record the tested combination before claiming support. Compatibility verification is implementation work, as adopted for F9.

| Name | Version |
| --- | --- |
| Go | 1.27.3 |
| Kubebuilder | 4.16.0 |
| lib-volume-populator | v3.2.0 |
| osbuild/image-builder | v87.0.0 prototype baseline; worker image pinned by digest |
| OpenShift Container Platform / Kubernetes | 4.22 / 1.35 |
| OpenShift Virtualization | 4.22 |

## Structural Seed

```text
bootc-volume-populator/
  api/                  # BootcImage v1alpha1 API and generated CRD
  internal/provider/    # lib-volume-populator callback wiring and request lifecycle
  internal/worker/      # conversion pod spec, progress and completion checks
  internal/conversion/  # worker invocation and output verification for Image Builder CLI
  config/               # RBAC, populator registration, controller deployment
  charts/                # Helm packaging and install/upgrade defaults
```

```mermaid
flowchart TB
  subgraph Cluster[OpenShift 4.22 cluster]
    subgraph Control[Controller and library working namespace]
      Controller[Go controller using lib-volume-populator]
      CRD[Source CRD and populator registration]
      Prime[Output PVC prime]
      Scratch[Scratch PVC: image storage and workspace]
      Worker[Isolated conversion pod with Image Builder CLI]
      LocalSecret[Default Secret or temporary user Secret copy]
    end
    subgraph Request[User namespace]
      Source[Bootc source resource]
      Claim[User PVC]
      Secret[Original user registry Secret]
    end
    CSI[CSI storage]
    VM[OpenShift Virtualization]
    Controller --> Source
    Controller --> Claim
    Controller --> Worker
    Secret -->|authorized controller copy| LocalSecret
    Worker --> LocalSecret
    Worker --> Scratch
    Scratch --> CSI
    Worker --> Prime
    Prime --> CSI
    Claim --> CSI
    VM --> Claim
  end
```

## Capability → Architecture Map

| Capability / Area | Lives in | Governed by |
| --- | --- | --- |
| R1, R2: image and credential reference | Source API and provider callbacks | AD-1, AD-4, AD-7, AD-10 |
| R3: source-to-PVC workflow | lib-volume-populator controller and source API | AD-1, AD-5, AD-9, AD-10 |
| R4, R5, R6: raw disk, persistence, safe completion | Conversion worker and provider completion callback | AD-2, AD-3, AD-6, AD-8, AD-9 |
| R7, R8: least privilege and request isolation | Controller RBAC, worker pod profile, source/secret scope | AD-2, AD-4, AD-12 |
| R9, R10: progress, diagnostics, retry | Provider callbacks and Kubernetes events/status | AD-1, AD-3, AD-4, AD-8, AD-9, AD-13 |
| R11: installation and lifecycle | Helm chart and cluster resources | AD-5, AD-11 |
| R12: supported configuration documentation | Release documentation and tested compatibility matrix | AD-5, AD-12 |

## Deferred

- **R2-3/R2-4 design decisions adopted 2026-11-02:** AD-14–AD-16 replace the prior user deferral. Verify their implementation and the accepted manual-recovery boundary; no library patch is authorized. Other prototype and shared-contract gates remain open.

- **Converter feasibility and runtime profile:** Prototype AD-6 on OpenShift 4.22. Verify the required root, loop/device, mount, and SELinux behavior under the allowed worker security profile; local image storage and scoped registry credentials; raw output durability; and boot through the target VM workflow. The unified CLI's documented container examples use privileged execution and its documentation notes root is needed for many builds, so the least-privilege gate is not yet passed. Verify the filesystem-versus-block PVC output path and controller-namespace prime provisioning and PV handoff. If any release-gate criterion fails, reopen the converter decision before implementation approval.
- **Remaining worker contract:** AD-8 settles per-attempt digest resolution, fresh worker identity, stale-attempt isolation and successful-exit semantics. AD-8/AD-13 settle input changes and retries. AD-14/AD-15 select trusted state, retention ordering and outcome fallback. AD-17/shared-contracts-v1.md defines record/result schemas and category vocabulary. Implement compatibility checks before independently changing consumers; select exact raw-output checks through the prototype. Verify the filesystem file path and block-device writing interface against the pinned Image Builder CLI. Raw artifact format alone does not establish direct block-PVC support.
- **Controller-namespace integration and credential enforcement:** Placement is adopted in AD-2 and matches the pinned library working-namespace model. Test prime provisioning, selected-node propagation, PV rebinding and cleanup on OpenShift 4.22. Use the sourcePullSecretName configuration from AD-17 and enforce existing namespace/RBAC boundaries, narrow user-Secret read permissions, protected worker identity, temporary-copy ownership and restart-safe cleanup. Verify failed attempts clean up without waiting for PopulateCleanupFn. Namespace co-location is not proof of authorization or least privilege.
- **Source API and status details:** AD-7 fixes the V1 spec fields and their basic semantics. Use the AD-17 shared API validation and metadata vocabulary when decomposing downstream epics; generate and test the API artifacts during implementation. Invalid image references and missing, inaccessible, malformed, or unauthorized pull Secrets are terminal user-action errors; transient registry errors remain retryable.
- **Credential enforcement:** AD-7 fixes accepted Secret types, explicit-reference resolution and inward copying. Before security approval, prove existing namespace/RBAC authorization, controller namespace protection, negative access checks and deletion recovery; no cross-namespace datasource feature is implied.
- **Guest support:** Choose initial architectures and boot modes after representative target VM boots.
- **Storage and resources:** Establish volume mode, access mode, storage classes, AD-12 scratch/output sizing policy, storage topology compatibility, image-size limits, conversion duration, CPU/memory, and temporary storage by target-cluster measurements.
- **Compatibility and operations:** Confirm tested OpenShift 4.22 z-streams, Helm/chart compatibility, metrics/alerts, AD-11 upgrade/adoption and uninstall/reinstall checks, concrete Helm CRD defaults, AD-17 ownership-marker implementation, and pilot ownership before publishing a supported release.
- **Implementation gates:** Set Go/Kubebuilder generation, lint, dependency, and review enforcement during implementation planning; pin Helm tooling when the chart is bootstrapped.

## Recovery decision evidence

- R2-3/R2-4 user approvals, 2026-11-02: conditional internal ConfigMap, conservative reconstruction, structured outcome, request-lifetime record retention, safe provider cleanup and operator intervention; subsequently selected unmodified-library option 2.
- Static source verification: [lib-volume-populator v3.2.0 controller](https://github.com/kubernetes-csi/lib-volume-populator/blob/v3.2.0/populator-machinery/controller.go), datasource/storage preconditions at 615–710, population early returns at 809–830, and library cleanup ordering at 979–1008. This is design evidence, not a runtime test result.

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

### Story 1.13 measured refinement of AD-18 — 2026-11-11

The opt-in new runtime is one Pod-hosted disposable QEMU appliance with packaged
Go host/guest orchestration. Image Builder remains inside the isolated rootful
guest. This preserves AD-18's isolation/public reusable appliance boundary while
removing KubeVirt worker VM creation for new appliance records. See
[appliance contracts v3](appliance-contracts-v3.md) and the updated
[worker companion](vm-worker-architecture.md) for restricted-v2 admission,
credential transport, FS file-mode rationale, record/result version separation,
positive writer cessation and coexistence. Block and private Filesystem transport
prototypes passed conversion/readback/consumer boot. Subsequently, final-3
packaged-Go/provider acceptance passed the etl7 Block/Filesystem immediate/WFFC
matrix, failure/rotation/security checks and mixed-runtime lifecycle through
handoff and external boot. See `docs/story-1.13-acceptance-index.json`. This
measured opt-in profile does not establish support for untested platforms.

## Verification lanes decision — 2026-12-10

Owner decision. Automated verification is Go only: unit tests (`make test`),
a Go kind integration suite using the simulated fixture worker, and Helm
render/lifecycle checks. Real conversion, storage compatibility and least
privilege on the target cluster (etl7) are validated manually by the project
owner, who accepts the risk that no automated gate exercises a real
image-builder conversion. The repository keeps no target-cluster test code;
the owner's manual install values and sample manifest live in `hack/manual/`.
This supersedes the requirement for recorded target-cluster prototype evidence
as an automated or repository acceptance gate; it does not claim support for
untested platforms.
