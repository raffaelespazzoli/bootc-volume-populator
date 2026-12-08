---
type: initiative
title: Bootc Volume Populator
parent: none
sources:
  - _bmad-output/initiative-bootc-volume-populator/prd-bootc-volume-populator/prd-bootc-volume-populator.md
  - _bmad-output/initiative-bootc-volume-populator/prd-bootc-volume-populator/addendum.md
companions:
  - _bmad-output/initiative-bootc-volume-populator/architecture-bootc-volume-populator/shared-contracts-v1.md
  - _bmad-output/initiative-bootc-volume-populator/architecture-bootc-volume-populator/architecture-bootc-volume-populator.md
  - _bmad-output/initiative-bootc-volume-populator/architecture-bootc-volume-populator/technical-design-bootc-volume-populator.md
  - _bmad-output/initiative-bootc-volume-populator/prd-bootc-volume-populator/addendum.md
after: []
risk: high
---

# Bootc Volume Populator

## Description

Deliver the v1 bootc-to-bootable-PVC workflow defined by the PRD, removing the separate image conversion step for OpenShift Virtualization users while preserving a strict least-privilege release gate. Conversion feasibility remains unproven and must be established on the target platform before the product is supported.

## Outcome

OpenShift platform and virtualization administrators can request a ready PVC from a bootc image reference and attach it through their existing VM workflow, with every supported acceptance case booting successfully and no out-of-band conversion step.

## Requirements

- R1 (prd FR-1): An authorized user can specify a registry-qualified bootc image by repository and tag or digest; invalid or unsupported references are rejected or reported with an actionable terminal reason.
- R2 (prd FR-2): An authorized user can provide credentials for a private bootc image through the supported scoped credential reference; missing or invalid credentials produce a safe diagnostic, and credential values never appear in status, events, or logs.
- R3 (prd FR-3): An authorized user can associate the bootc source with a PVC through the Kubernetes Volume Populators and Data Sources API, including `dataSourceRef`; the PVC is not ready until population succeeds, and storage failures are distinguishable from image or conversion failures.
- R4 (prd FR-4): A supported bootc image produces a raw disk that boots through the supported OpenShift Virtualization VM workflow, with required architecture and boot information; unsupported configurations report the unsupported condition.
- R5 (prd FR-5): The complete disk persists in the requested PVC after the population workload exits or is rescheduled; success is reported only when available to the consumer, and undersized or incompatible PVCs fail diagnostically.
- R6 (prd FR-6): Failed, interrupted, or partial conversion is never reported as ready; reconciliation after restart safely resumes or retries, or reports a recoverable or terminal state without corrupting a completed disk.
- R7 (prd FR-7): The populator can be installed with a documented least-privilege profile; every permission, capability, mount, and device access is justified, and the conversion approach passes a prototype on the target OpenShift version before support.
- R8 (prd FR-8): Each population request can access only its authorized image credentials, request-owned scratch PVC and output PVC; unrelated or out-of-scope resources are denied, credentials are not copied to the disk unless explicitly required, and controller permissions are limited to reconciliation and status needs.
- R9 (prd FR-9): Authorized users can inspect pending, in-progress, succeeded, and failed states with stage-specific reasons and retryability through Kubernetes status and events, without exposure of secret material.
- R10 (prd FR-10): Transient registry or storage failures are retried or resumed and distinguished from user-action failures; retries do not create conflicting completed artifacts for one request.
- R11 (prd FR-11): An administrator can install, configure, upgrade, and uninstall the populator using Helm on the supported cluster; installation and upgrade checks are documented, required settings are exposed, and uninstall preserves populated PVCs unless deletion is explicitly requested.
- R12 (prd FR-12): Before creating a request, an administrator can determine supported image characteristics, architectures, boot modes, output format, platform versions, PVC configuration, credentials, and least-privilege requirements; unsupported combinations produce an actionable diagnostic.

## Constraints

- C1 (prd §1, §4.2, §4.3, §5, §7): V1 targets OpenShift Virtualization 4.22 on OpenShift Container Platform 4.22; the tested z-stream matrix must be documented.
- C2 (prd §4.2, FR-4): The required V1 output artifact format is raw.
- C3 (prd §1, FR-7, §5, SM-C1): Least privilege is a release gate; privileged mode, host namespaces, host-path mounts, and host block-device access block release. Added capabilities, root execution, or broader permissions require individual justification and approval. The prospective appliance-worker exception authorized on 2026-11-11 is recorded in Notes; earlier Story 1.5 acceptance remains unchanged.
- C4 (prd FR-2, FR-8, FR-9, §5): Registry credentials and other secret values must not appear in status, events, logs, or generated artifacts unless explicitly approved.
- C5 (prd §5, FR-12): Supported PVC capacity, volume mode, access mode, and storage classes must be established and documented through target-cluster testing.
- C6 (prd §5): Conversion time, temporary storage, and CPU and memory needs must be characterized with representative images; no response-time target is set before measurement.
- C7 (prd §6, §7): V1 does not create, configure, start, or manage VMs, install OpenShift Virtualization, convert arbitrary non-bootc images, or publish disks to external services.
- C8 (addendum §Product and implementation constraints): If controller/operator behavior is needed, use Go and Kubebuilder; implementation planning must define how Go and Kubebuilder best practices are enforced.

## Done when

- A supported bootc image reference can produce a ready PVC through the Kubernetes data source/populator workflow without an out-of-band conversion step.
- A VM boots successfully from the resulting raw PVC using the supported OpenShift Virtualization workflow for every supported acceptance case.
- The least-privilege prototype and reviewed security profile pass on the target OpenShift version; any blocked privilege requirement is treated as a release blocker.
- Helm installation and upgrade succeed on supported OpenShift 4.22 clusters with OpenShift Virtualization installed, and uninstall preserves populated PVCs by default.
- Administrators can diagnose image-pull, conversion, PVC, unsupported-input, and retryable failures from status and events without secret exposure.

## Boundaries

- In scope: source and PVC request flow, conversion to a raw boot disk, PVC persistence, readiness and failure reporting, least-privilege validation, and Helm packaging for the target platform.
- Must not change: the existing OpenShift Virtualization workflow remains responsible for creating and starting VMs; this product ends at a populated PVC.
- Touch-point ownership (approved 2026-11-02): Kubernetes data source and PVC contract — epic 1 proves library integration; epic 2 owns supported request/preflight/completion behavior. The library retains prime provisioning and PV handoff ownership.
- Touch-point ownership: unified Image Builder, registry, CSI storage and raw output — epic 1 owns target-platform feasibility and measured contracts; epic 2 owns supported runtime integration. These upstream components are consumed, not reimplemented.
- Touch-point ownership: request-scoped authorization and least-privilege runtime profile — epic 1 owns prototype proof; epic 2 owns enforcement and normal-success cleanup; epic 3 owns failure/restart/abandonment cleanup; epic 4 owns release security acceptance.
- Touch-point ownership: original-PVC status and events — epic 2 owns normal request diagnostics; epic 3 owns retry/recovery diagnostics. Kubernetes retains PVC binding-status ownership.
- Touch-point ownership: Helm — epic 1 owns the initial deployable chart; epic 4 owns supported upgrade/uninstall/reinstall behavior, compatibility and operational documentation, consuming epic 3's runtime adoption/cleanup contracts.
- Touch-point ownership: existing OpenShift Virtualization VM workflow — epic 1 uses it for representative boot proof; epic 4 uses it for the supported acceptance matrix. VM lifecycle and virtualization installation remain outside the product.
- Tracer path: Helm installs the data source and populator; a user references a bootc image and PVC; the workload writes and verifies a raw disk; status marks it ready; the administrator consumes the PVC through the existing VM workflow.

## References

- prd — `_bmad-output/initiative-bootc-volume-populator/prd-bootc-volume-populator/prd-bootc-volume-populator.md`, FR-1–FR-12, §5–§10.
- architecture — adopted companion `_bmad-output/initiative-bootc-volume-populator/architecture-bootc-volume-populator/architecture-bootc-volume-populator.md`, stable decisions AD-1–AD-17; draft with remaining gates.
- research — `_bmad-output/initiative-bootc-volume-populator/prd-bootc-volume-populator/addendum.md`, conversion options and prototype gate.

## Notes

- Decision: 2026-12-08 — User ordered **full adopt** of the operator-namespace privileged nested `bootc-image-builder` → raw PVC worker (Story 1.17 evidence). Privileged workers run only in the operator/controller namespace. AD-18 / Quay appliance / disposable conversion VMs are retired as the product path. Epic 1: Stories 1.9–1.12 rewritten; 1.13/1.14-appliance/1.16 historical for product; **1.18** adopt AD, **1.19** bib integration, **1.20** chart SA/SCC. Inventory delete/archive/rewrite buckets approved; fixture-only interim while removing appliance surface.

- Decision: 2026-12-03 — User clarified that the privileged-container prohibition targets tenant namespaces (and the long-lived controller), not operator-owned conversion workers in the controller namespace. Amended AD-4 / AGENTS.md / technical-design gate 7 accordingly: controller-ns workers may use measured privileged/hostPath/nested-builder elevation on a dedicated worker SA/SCC; tenants and the controller stay non-elevated. Cut Story 1.17 as a bounded spike for FlightCtl-style nested `bootc-image-builder` writing **raw** to a mounted PVC prime (not ORAS/qcow2 product behavior). Spike does not adopt the path; keep/adopt/hybrid requires a follow-up AD after evidence. Story sits after 1.16 and before 1.9 on the board; may be planned/executed immediately as exploration. **Product direction superseded by 2026-12-08 full adopt.**

- Decision: 2026-11-11 — User directed completion of Story 1.5 under its current VM/VMI design and creation of a separate integrated refactoring story. Story 1.13 is placed immediately after 1.5 and before 1.6: settle and implement the Pod-hosted appliance/Go worker identity, termination and result contract before retries and cleanup depend on it. Preserve existing IDs; TOML table order is build order. Feasibility, minimal security profile discovery and target validation belong to 1.13, not to 1.5 or a prerequisite spike. This functional replacement is not deferred to the cleanup-only sweep.
- Decision: 2026-11-11 — The user authorizes the minimum elevated security profile demonstrated necessary for the appliance Pod in the protected controller namespace. Scope elevation to a dedicated worker service account/SCC or equivalent; do not elevate the controller or tenant workloads. Root, added capabilities, adjusted SELinux/seccomp or privileged execution are not automatically disqualifying for this future worker if actually required and justified by tests. This is a prospective exception to C3/AD-4/AD-18's blanket prohibition for that worker, not a change to Story 1.5 acceptance or permission for unrelated node disks, arbitrary host mounts, secret disclosure or a worker API token. Namespace placement is containment, not evidence that permissions are minimal. Record actual permissions, rejected narrower profiles and residual risks; this user authorization must not be replaced by an invented repeat-approval gate.
- Decision: 2026-11-11 — Story 1.13 owns the architecture/contract update before new-runtime integration, including AD-18 and its security and VM-specific companions. Until implemented, the current runtime contracts and historical evidence remain truthful. New-attempt launcher and guest application logic will be Go and shipped in the appliance image; upstream Image Builder/osbuild/bootc keep their own languages. Controller-side sizing extraction and wholesale development-tool rewrites are separate scope.


- Decision: 2026-11-02 — User requested completion of Epic 1 refinement. AD-17/shared-contracts-v1.md supplies its shared implementation conventions. Prototype outcomes remain execution/acceptance gates, not prerequisites for planning their experiments. This supersedes earlier language blocking all story decomposition on prototype evidence.

- Decision: 2026-11-02 — Supersedes earlier R2-3/R2-4 deferral decisions below: user reopened both and adopted the six recovery policies, then selected unmodified-library cleanup option 2. Apply companion AD-14–AD-16; accept manual intervention and retained failed primes/finalizers when library cleanup is unavailable, without claiming cleanup complete. Detailed shared contracts and prototype evidence remain open.

- Decision: 2026-11-02 — User explicitly kept R2-3 and R2-4 deferred and requested dependent story decomposition remain blocked. Do not invoke architecture to resolve them or split dependent worker/recovery/cleanup stories until the user revisits this decision. Epic scope approval does not make those stories build-ready.

- Decision: 2026-11-02 — User approved four outcome-based epics in order: prove the population path, authorized population, recovery, and supported operations. Platform baseline and minimum complete prototype checks belong to epic 1; later epics extend the same deployable product. Shared code is sequenced through explicit dependencies.
- Decision: 2026-11-02 — First demo is the kind fixture population/handoff tracer, followed by real OpenShift conversion and VM boot. Fixture success does not satisfy the converter or least-privilege gate. R2-3/R2-4 remain deferred pending explicit revisit; approval covers planning commits and story refinement, not implementation.

- Adopted architecture update (2026-11-01): configure the library working namespace to the controller namespace; place primes and conversion workers there. Datasource and original PVC stay together in the user namespace. Workers mount the local default Secret or a request-scoped inward copy of the explicit user Secret. Delete copies after success/failure and on cancellation/deletion/restart recovery; preserve originals and the default. See companion AD-2, AD-4 and AD-7. The spine remains draft pending other gates.
- Open question: Which conversion approach can produce the required raw disk in the requested PVC and boot on the target platform while passing least-privilege validation? Owner: architecture/engineering lead; this blocks architecture and implementation planning.
- Open question: Which OpenShift Container Platform 4.22 z-streams are in the tested V1 matrix? Owner: platform maintainer; settle before approving compatibility and Helm release criteria.
- Open question: Which guest architectures and boot modes are supported initially? Owner: engineering lead; settle after representative target-workflow boot.
- Adopted API identity (AD-10): namespaced BootcImage, group bootc-volume-populator.redhat-cop.com, version v1alpha1, plural bootcimages. Detailed schema validation remains for API planning before downstream epic decomposition.
- Open question: Which RBAC and namespace protections enforce the adopted Secret selection and prove copy cleanup? Placement and copy direction are adopted; enforcement remains for security/platform before implementation security approval.
- Open question: Which volume modes, access modes, storage classes, and capacity rules are supported? Owner: storage/virtualization SME; settle after target storage testing.
- Open question: Which representative image sizes and conversion-time/resource envelope must V1 support? Owner: engineering lead; settle after prototype measurements.
- Open question: What is the internal evaluation horizon and which team owns the pilot? Owner: project sponsor; settle when the pilot is scheduled.
- Adopted retry contract (2026-11-01, AD-8): tags resolve per attempt; workers receive only digests. New attempts may use newer tagged images, have fresh pod identities, isolate credentials/results and start clean when the digest changes. Completion is the current worker successful result after verified PVC output. AD-8/AD-13 now settle mutation and retry policy; exact output-mode integration remains open.

- Adopted status contract (2026-11-01, AD-9): events and controller-owned annotations on each original PVC carry request progress/errors; Kubernetes owns binding status. Report succeeded only after verified current-attempt output and expected PV binding to that PVC UID. Shared datasources carry no single per-request phase; exact annotation keys/reasons remain implementation details.

- Adopted lifecycle policy (AD-11): controller replacement adopts existing workers. Uninstall leaves runtime workers/primes/temporary credentials and accepts interrupted PV handoff; recovery uses stable soft ownership markers, with cleanup after reinstallation. Follow and document the selected Helm packaging CRD defaults. Populated PVCs remain preserved; explicit namespace/resource deletion is outside this retention guarantee. Failure events include only bounded sanitized logs when available.

- Adopted validation/storage responsibilities (AD-12): controller authenticates selected credentials to the registry, resolves per-attempt digests and checks scratch/output sizing. Each worker mounts provider-managed scratch and library-managed output prime in the controller namespace. Worker reports image/build/runtime failures; controller reports per-request diagnostics. Scratch follows AD-11 ownership/retention. Sizing and builder path mapping remain prototype gates.

### Credential selection, input changes and bounded retries (2026-11-01)

AD-7 selects an explicit `pullSecretRef` first; an invalid explicit reference fails without fallback. If omitted, use the configured default Secret without additional default-credential eligibility policy. If neither is configured, pull anonymously. An invalid configured default fails rather than falling back to anonymous. Existing namespace/RBAC boundaries and registry permissions still apply.

AD-8 ignores datasource/credential changes during a running attempt and after successful population. Finish handoff of already verified output without rebuilding it. A retry after failure rereads the current datasource identity/spec and selected credentials and resolves the image again; a replacement source UID is recorded as the new attempt input. Missing/invalid current input fails preflight. Freeze credential consumption for the running attempt: the directly mounted default Secret may update, so the worker must use an attempt-local credential snapshot without reloading it. Exact credential-file mechanism remains an implementation/prototype detail.

AD-13 defaults to **three automatic retries after the initial attempt (four total)**, with delays **30 seconds, 2 minutes, 5 minutes**. Retry transient registry/network/storage failures. Invalid input, rejected credentials, unsupported configuration and insufficient capacity fail immediately with user-action guidance. Failed preflight cycles consume the same budget; polling and scheduling waits do not. Persist count, next retry time and terminal guard across reconciliation/restarts. Relevant datasource or selected-credential configuration changes reopen terminal/exhausted requests with a fresh budget; changes within an active retry sequence do not reset it. Remote tag changes alone do not reopen a stopped request. Never reopen a successfully populated PVC. The limit may be administrator-configurable (default three), without a new datasource field.

R2-3 and R2-4 were reopened and their design directions adopted on 2026-11-02: AD-14 defines controller-owned durable request state; AD-15 defines structured worker outcomes and conservative fallback; AD-16 retains the unmodified library and accepts retained failed primes/finalizers with operator intervention where its cleanup path is unavailable. Detailed shared schemas and runtime validation remain prerequisites; these approvals do not establish prototype success.
