---
type: epic
title: "Prove the bootc-to-PVC path on the target platform"
parent: initiative-bootc-volume-populator
covers: ["R1", "R2", "R3", "R4", "R5", "R6", "R7", "R8", "R9", "R10", "R11", "R12"]
sources: ["_bmad-output/initiative-bootc-volume-populator/initiative-bootc-volume-populator.md"]
companions: ["_bmad-output/initiative-bootc-volume-populator/architecture-bootc-volume-populator/architecture-bootc-volume-populator.md", "_bmad-output/initiative-bootc-volume-populator/architecture-bootc-volume-populator/technical-design-bootc-volume-populator.md", "_bmad-output/initiative-bootc-volume-populator/architecture-bootc-volume-populator/shared-contracts-v1.md"]
after: []
refined: true
risk: high
---

# Prove the bootc-to-PVC path on the target platform

## Description

Deliver the pinned Go/Kubebuilder, provider-library and Helm baseline with reproducible build, generation, unit, kind and chart checks. Demonstrate the API-to-fixture-worker-to-prime-to-original-PVC tracer in kind, explicitly distinguished from real conversion. Then prove the selected Image Builder raw conversion, durable output, controller-namespace topology, selected-node/WaitForFirstConsumer handoff and representative VM boot on OpenShift Virtualization 4.22 under a reviewed allowed security profile. Own the initial measured image/storage/resource envelope and actual converter integration contract consumed by epic 2. Own the minimum prototype implementations and checks for authorized credential use/copying, credential cleanup on success/failure/deletion/restart, interruption without false readiness, safe retries and absence of secret leakage; these checks cannot depend on epics 2 or 3. Later epics own production generalization and exhaustive regression coverage. Implement the adopted AD-14–AD-16 state/outcome/cleanup contracts; use shared-contracts-v1.md before independent prototype worker/recovery work and preserve the manual-recovery limitation. Reopen the converter decision if the security gate fails; no support claim follows from fixture success. Use the adopted shared API/status/ownership and record/result contracts for story decomposition; apply the adopted R2-3/R2-4 direction in AD-14–AD-16.

## Outcome

Engineering can deploy a reproducible baseline and demonstrate a bootable raw PVC on the target platform, with recorded evidence that the selected converter meets the allowed security profile.

## Requirements

- R1 (parent R1): An authorized user can specify a registry-qualified bootc image by repository and tag or digest; invalid or unsupported references are rejected or reported with an actionable terminal reason.
- R2 (parent R2): An authorized user can provide credentials for a private bootc image through the supported scoped credential reference; missing or invalid credentials produce a safe diagnostic, and credential values never appear in status, events, or logs.
- R3 (parent R3): An authorized user can associate the bootc source with a PVC through the Kubernetes Volume Populators and Data Sources API, including `dataSourceRef`; the PVC is not ready until population succeeds, and storage failures are distinguishable from image or conversion failures.
- R4 (parent R4): A supported bootc image produces a raw disk that boots through the supported OpenShift Virtualization VM workflow, with required architecture and boot information; unsupported configurations report the unsupported condition.
- R5 (parent R5): The complete disk persists in the requested PVC after the population workload exits or is rescheduled; success is reported only when available to the consumer, and undersized or incompatible PVCs fail diagnostically.
- R6 (parent R6): Failed, interrupted, or partial conversion is never reported as ready; reconciliation after restart safely resumes or retries, or reports a recoverable or terminal state without corrupting a completed disk.
- R7 (parent R7): The populator can be installed with a documented least-privilege profile; every permission, capability, mount, and device access is justified, and the conversion approach passes a prototype on the target OpenShift version before support.
- R8 (parent R8): Each population request can access only its authorized image credentials, request-owned scratch PVC and output PVC; unrelated or out-of-scope resources are denied, credentials are not copied to the disk unless explicitly required, and controller permissions are limited to reconciliation and status needs.
- R9 (parent R9): Authorized users can inspect pending, in-progress, succeeded, and failed states with stage-specific reasons and retryability through Kubernetes status and events, without exposure of secret material.
- R10 (parent R10): Transient registry or storage failures are retried or resumed and distinguished from user-action failures; retries do not create conflicting completed artifacts for one request.
- R11 (parent R11): An administrator can install, configure, upgrade, and uninstall the populator using Helm on the supported cluster; installation and upgrade checks are documented, required settings are exposed, and uninstall preserves populated PVCs unless deletion is explicitly requested.
- R12 (parent R12): Before creating a request, an administrator can determine supported image characteristics, architectures, boot modes, output format, platform versions, PVC configuration, credentials, and least-privilege requirements; unsupported combinations produce an actionable diagnostic.


These parent requirements apply to this epic through the bounded baseline and prototype scope below. Epic 1 establishes evidence and reusable contracts; epics 2–4 retain their approved production generalization, recovery and release responsibilities. Passing this epic does not complete every parent requirement.

## Constraints

- C1 (parent C1): V1 targets OpenShift Virtualization 4.22 on OpenShift Container Platform 4.22; the tested z-stream matrix must be documented.
- C2 (parent C2): The required V1 output artifact format is raw.
- C3 (parent C3): Least privilege is a release gate; privileged mode, host namespaces, host-path mounts, and host block-device access block release. Added capabilities, root execution, or broader permissions require individual justification and approval. Apply the prospective Story 1.13 exception recorded in Notes; earlier acceptance remains unchanged.
- C4 (parent C4): Registry credentials and other secret values must not appear in status, events, logs, or generated artifacts unless explicitly approved.
- C5 (parent C5): Supported PVC capacity, volume mode, access mode, and storage classes must be established and documented through target-cluster testing.
- C6 (parent C6): Conversion time, temporary storage, and CPU and memory needs must be characterized with representative images; no response-time target is set before measurement.
- C7 (parent C7): V1 does not create, configure, start, or manage VMs, install OpenShift Virtualization, convert arbitrary non-bootc images, or publish disks to external services.
- C8 (parent C8): If controller/operator behavior is needed, use Go and Kubebuilder; implementation planning must define how Go and Kubebuilder best practices are enforced.


## Done when

- A pinned Go/Kubebuilder and provider-library baseline deploys through Helm; reproducible formatting, vet/lint, generation, build, unit, kind and chart checks run successfully and are documented from actual commands.
- The kind fixture tracer proves datasource selection, separate worker execution, PVC-prime/PV handoff and expected original-claim binding; evidence labels conversion as simulated.
- The real target-cluster prototype produces persistent raw output and a representative VM boot using the existing external workflow; records supported candidate storage/guest modes, topology, resource measurements and converter invocation.
- Minimum prototype checks prove authorized credentials, cleanup after success/failure/deletion/restart, interrupted conversion without false readiness, safe retry and absence of secret leakage. Dependent work follows AD-14–AD-16, including retained failed storage and manual intervention where library cleanup is unavailable.
- Security profiles follow AD-4 privilege placement (2026-12-03): tenant namespaces and the controller stay non-elevated; operator-owned controller-namespace workers may use a measured elevated profile. Record and justify every permission/capability/mount/device. Failure of an unjustified or out-of-scope elevation reopens AD-6. Story 1.13 appliance workers use the 2026-11-11 minimum-profile Notes; Story 1.17 spikes a privileged nested-builder alternative without silently retiring the appliance path.
- The deployable baseline and measured prototype contracts are integrated into the product release path consumed by epic 2; experimental results alone do not establish production support.

## Acceptance evidence

| Check | Requirement coverage | Evidence required for acceptance |
| --- | --- | --- |
| Reproducible baseline | R3, R11; C8 | Record pinned toolchain/dependency compatibility and actual passing formatting, vet/lint, generated-artifact consistency, build, unit and chart checks. Establish kind integration and Helm lifecycle targets as real runnable commands; do not document planned commands as passing. No version baseline is presumed compatible. |
| Kind fixture tracer | R1, R3, R5, R9, R11 | Deploy the actual provider controller and chart, create a BootcImage and original PVC in a user namespace, run a separate fixture worker against scratch and prime in the controller namespace, and verify the populated PV binds to the original claim UID. Report success only with trusted current-attempt evidence and binding. Demonstrate persistence after worker exit. Label all conversion here as simulated. |
| Real conversion and boot | R4, R5, R7 | On the recorded OpenShift/Virtualization 4.22 z-stream, use the digest-pinned worker with unified Image Builder, verify raw output on PVC-backed storage, complete library handoff, and boot a representative guest through the external VM workflow. Record the exact CLI, image digest, guest architecture, boot mode and output mapping. Kind or local conversion is not equivalent evidence. |
| Storage and sizing | R3, R5, R12; C5, C6 | Exercise candidate volume/access modes and storage classes, selected-node propagation and two-volume topology including WaitForFirstConsumer. Record scratch/output sizing basis, durability after workload exit/rescheduling, representative duration/CPU/memory/storage measurements, and safe diagnostics for undersized or incompatible claims. Compressed image size alone is not a sizing policy; untested combinations remain unsupported. |
| Credentials and isolation | R2, R7, R8 | Demonstrate explicit/default/anonymous selection, both supported Secret formats, no fallback from invalid selected credentials, authorization before inward copying, read-only mounts and frozen credential consumption. Deny unrelated Secret/PVC access and tenant mutation of controller-namespace workloads. Workers have no controller token. Check diagnostics and output for leakage, and preserve original/default Secrets. |
| Interrupted attempts and cleanup | R5, R6, R8, R10 | Using AD-14–AD-16, inject conversion and preflight failures, controller restart and request deletion. Prove no partial readiness or conflicting writers, retained verified results through handoff, stale-result rejection, cleanup on success/failure/deletion/restart with API-error retries, and completed-output preservation. Demonstrate AD-13 budget/timing across restart and corrected-input reopening; wider production regression remains epic 3. |
| Safe observable outcomes | R1, R2, R3, R6, R9, R10, R12 | Observe pending/in-progress/succeeded/failed with stage, bounded safe reason, retryability and attempt on original-PVC annotations/events. Distinguish image, conversion, storage and unsupported-input failures. Preserve unrelated metadata; never treat user-editable annotations as authorization or sufficient success proof. |
| Security and handoff | R7, R8, R11, R12 | Record the allowed runtime profile and justification for each permission, capability, mount and device under AD-4 privilege placement (2026-12-03). Tenant namespaces and the controller stay non-elevated; controller-ns workers may use a measured elevated profile. Story 1.13 appliance workers use the 2026-11-11 Notes; Story 1.17 spikes nested-builder elevation without claiming product adoption. Unrelated host/resource access remains outside scope. Deliver the chart baseline and measured contracts to epic 2; record tested candidates and limitations without claiming epic 4 release support. |

Each check must retain reproducible steps, expected and actual results, tested versions/identities and relevant sanitized diagnostics. Use isolated resources and bounded waits, collecting diagnostics before cleanup. Unit tests cover changed decisions; envtest supplements them where API-server behavior matters. Real controller/fixture/storage kind checks prove scheduling and handoff, and target-cluster checks separately prove conversion, boot and security. A blocked or skipped check remains explicitly unpassed.

## Planning readiness and execution gates

Requirements, boundaries, shared protocols and acceptance evidence are specified for story decomposition. `shared-contracts-v1.md` supplies API validation, annotation/reason names, stable installation/request/attempt metadata, the trusted request record and the worker result protocol. R2-3/R2-4 are adopted decisions, including the accepted manual-recovery limit. Prototype success is an execution/acceptance gate, not a prerequisite for planning the experiments.

| Work | Gate and owner |
| --- | --- |
| Scaffold and test harness | Engineering pins and verifies actual tools/dependencies and establishes executable checks; researched versions are not assumed compatible. |
| Fixture tracer | Implement shared contracts consistently across chart, API, controller, fixture worker, storage handoff and observations; prove behavior on kind while identifying simulated conversion. |
| Real converter/output adapter | Engineering/security prove the allowed worker profile, raw output mapping, output verification, durability and reset behavior on the target cluster. Unsupported paths remain unsupported; failure reopens AD-6. |
| Credential authorization | Security/platform implement and review enforceable user-Secret authorization and protected namespaces before real private-image use; negative checks are required. Reference syntax alone is never authorization. |
| Guest/storage/capacity/resource envelope | Engineering/storage/virtualization select representative candidates and measure them in explicit prototype work; report limitations rather than invent support guarantees. |
| Target environment and exception approval | Platform owner supplies target access, images and storage for experiment execution. Earlier workers retain their individual root/capability approval gate; Story 1.13 and downstream appliance workers use the 2026-11-11 authorization and minimum-profile validation in Notes without repeating permission requests. |

Plan prerequisite stories so baseline/contracts and the fixture tracer precede dependent experiments; the least-certain converter feasibility work follows as early as its prerequisites allow. Include cleanup/refactor and closing integration verification under the slicing workflow. This refinement does not start implementation or claim Epic 1 done. The epic cannot close while any required acceptance check is blocked or failed.

## Boundaries

Own the platform baseline and the minimum complete prototype proof, including exploratory credential, interruption and cleanup checks. Epics 2 and 3 generalize the production request and recovery paths; epic 4 owns the supported release matrix and operations. Consume Image Builder, registry, CSI and library handoff behavior; do not replace them.

- Must not change: AD-1 through AD-17 and initiative C1–C8 remain binding; other deferred decisions remain unresolved.
- Out of scope: VM lifecycle, installation of virtualization, arbitrary non-bootc conversion and external disk publication.

## References

- shared-contract — _bmad-output/initiative-bootc-volume-populator/architecture-bootc-volume-populator/shared-contracts-v1.md, all sections; executable schema/fixture checks belong to the stories.

- parent — _bmad-output/initiative-bootc-volume-populator/initiative-bootc-volume-populator.md, Requirements R1, R2, R3, R4, R5, R6, R7, R8, R9, R10, R11, R12; Constraints C1–C8; approved Boundaries.
- architecture — _bmad-output/initiative-bootc-volume-populator/architecture-bootc-volume-populator/architecture-bootc-volume-populator.md, AD-1–AD-17 and Deferred.
- design — _bmad-output/initiative-bootc-volume-populator/architecture-bootc-volume-populator/technical-design-bootc-volume-populator.md, request lifecycle, conversion prototype and open design questions.

## Notes

- Decision: 2026-12-08 — User ordered **full adopt** of the operator-namespace privileged nested `bootc-image-builder` → raw PVC worker (Story 1.17 evidence). Privileged workers run only in the operator/controller namespace; pre-existing cluster SCC sprawl (e.g. linux-bridge) is out of product scope. AD-18 / Quay appliance / disposable conversion VMs are retired as the product path. Board: 1.13/1.14-appliance/1.16 historical-for-product; 1.17 foundation; 1.9–1.12 rewritten; **1.18** adopt AD, **1.19** bib integration, **1.20** chart SA/SCC before 1.9. Inventory buckets approved; proceed with fixture-only interim while removing appliance surface; evidence docs archive-keep; `hack/prototype/converter-*` retained for now.

- Decision: 2026-12-03 — Cut Story 1.17 (spike) after 1.16 and before 1.9: evaluate privileged controller-ns nested bootc-image-builder writing raw to a mounted PVC prime. Privilege rule amended in AD-4 to tenant+controller prohibition with measured controller-ns worker elevation allowed. Spike is exploration only; adopt/keep/hybrid needs a follow-up AD after evidence. Preserve existing IDs; TOML table order is build order. **Superseded for product direction by 2026-12-08 full adopt** (spike evidence retained).

- Decision: 2026-12-01 — User approved Stories 1.15 and 1.16 immediately after 1.14 and before 1.9. Story 1.15 admits Block ReadWriteMany (claim/prime match), removes product Trident/ontap hardcodes in favor of Helm-configured classes (tests may keep Trident values), and does not require a multi-class support matrix—one configured RWX proof on target is enough. Story 1.16 adds installation-scoped logLevel with debug unfiltered guest→pod serial logs (credential leak accepted only in debug) and fixes missing builder-load on the safe allowlist. Preserve existing IDs; TOML table order is build order. Supersedes the deferred RWX-only backlog note.

- Decision: 2026-11-15 — User approved Story 1.14, consolidate runtime packaging and configure external registry trust, between 1.8 and 1.9. It owns the shared controller/reset/verifier image, test-fixture relocation, complete external CA delivery to controller and guest/converter, a consolidated pinned Fedora guest OS, and the sole local/CI appliance publication workflow. Story 1.9 consumes these chart/image/trust contracts; the refactor sweep and closing suite include them. Preserve existing IDs and KubeVirt compatibility. Per-source API trust selection and embedding the builder dependency remain explicit pre-implementation design gates in 1.14; this backlog decision does not silently revise the two-field API or existing runtime contracts.

- Decision: 2026-11-11 — User directed completion of Story 1.5 under its current VM/VMI design and creation of a separate integrated refactoring story. Story 1.13 is placed immediately after 1.5 and before 1.6: settle and implement the Pod-hosted appliance/Go worker identity, termination and result contract before retries and cleanup depend on it. Preserve existing IDs; TOML table order is build order. Feasibility, minimal security profile discovery and target validation belong to 1.13, not to 1.5 or a prerequisite spike. This functional replacement is not deferred to the cleanup-only sweep.
- Decision: 2026-11-11 — Apply the initiative Notes' 2026-11-11 prospective security exception and Go-runtime scope. Story 1.13 owns the corresponding architecture/contract update before new-runtime integration; current and historical runtime contracts are not rewritten by this backlog change.



- Decision: 2026-11-08 — Apply adopted AD-18 to this epic: conversion workers may be VMs booted from a published worker appliance. This supersedes older blanket exclusions of worker VM lifecycle and worker-appliance publication; consumer VM lifecycle remains external. Story 1.12 owns consolidation of the closing integration suite on minikube KVM2/CRI-O with KubeVirt and Rook-Ceph RBD. The harness installs test infrastructure; the product chart does not. Earlier kind references remain valid for simulated checks, while real VM-worker lifecycle acceptance uses the VM lane. Keep separate etl7/ontap-san target evidence and preserve all failed gates until equivalent checks actually pass. Story order and product implementation ownership are unchanged.

- Decision: 2026-11-02 — At user request, split Epic 1 into 12 planned stories. Story 1 is the anonymous kind fixture tracer through API, real provider controller, separate worker, trusted state, Helm and prime/PV handoff; setup and retained installation-key provisioning are human steps. Story 2 tackles the least-certain converter/security feasibility immediately afterward. Stories share implementation and configuration, so one ordered lane prevents concurrent edits; no parallel implementation lane is claimed.
- Decision: 2026-11-02 — Include a cleanup-only Refactor sweep after stories 1–10 and a closing integrated acceptance suite after the sweep, as required by the epic acceptance plan. Epics 2–4 retain production generalization and release-support scope. Target access, representative candidates and permission review are execution prerequisites owned by the relevant human-assisted stories; failed gates block downstream execution, not ticket creation.

- Decision: 2026-11-02 — Epic 1 refinement completed at user request. Requirements, acceptance evidence and adopted shared contracts are ready for story decomposition; `refined: true` means planning readiness, not prototype success, implementation approval or epic completion.

- Decision: 2026-11-02 — User selected a stable controller-only key and credential-content fingerprint. Metadata-only Secret edits do not reopen requests; key loss/replacement requires recovery rather than budget reset. Provisioning the retained key is an explicit deployment prerequisite.

- Decision: 2026-11-02 — Supersedes the R2-3/R2-4 deferral notes below: apply adopted AD-14–AD-16. Keep the library unchanged; accept retained failed primes/finalizers with operator intervention where its cleanup cannot run. Those policy choices no longer block refinement; shared record/result/API conventions and prototype evidence remain gates. No stories are created by this update.

- Decision: 2026-11-02 — User requested refinement of this epic. Requirements R1–R12 and Constraints C1–C8 are derived directly from the existing parent, with acceptance evidence limited to this epic’s approved baseline/prototype ownership. No new source or architecture decision is adopted.
- Refinement state: Shared-contract refinement is complete. Requirement/contract review and structural validation passed after the documented fixes. Prototype/security/storage evidence remains execution and acceptance work; no implementation has started.

- Decision (superseded by later adoption above): 2026-11-02 — Keep R2-3 and R2-4 deferred; dependent story decomposition is blocked by explicit user instruction. This epic remains unrefined. Prerequisite-gated scope is preserved rather than reduced or treated as resolved.

- Decision: 2026-11-02 — User approved the four-epic outcome split and build order; implementation has not been started.
- Implementation gate: Verify AD-14–AD-16 and shared-contracts-v1.md together, preserving the accepted manual-recovery limitation.
- Decision: 2026-11-02 — Complete refinement using shared-contracts-v1.md; it fixes common schema/validation, status, ownership, record and outcome conventions. Build/prototype gates remain acceptance work and do not block story decomposition.


### Story risks and focused checks

These are planning risk assessments, not claims of passing tests. Carry the focused check into each story's criteria when refined; all changed behavior still receives the standard checks.

| Story | Risk and business impact | Focused check |
| --- | --- | --- |
| 1.1 | High: an incorrect trust boundary or handoff could expose or misidentify a user's disk. | Deny tenant mutation of protected resources; reject forged/stale completion and verify original claim UID. |
| 1.2 | High: converter privilege requirements could invalidate the product direction. | Inspect the actual target runtime permissions; fail elevations that escape AD-4 placement (tenant/controller) or lack recorded justification. |
| 1.3 | High: wrong credential authorization could expose private registry access. | Deny unrelated credentials and invalid-selection fallback; scan for secret leakage and key misuse. |
| 1.4 | High: false raw-output success could deliver an unusable disk. | Reject partial/corrupted output and prove external guest boot from the bound original PVC. |
| 1.5 | High: incorrect capacity or topology policy could strand workloads or lose output. | Exercise undersized/incompatible claims and two-volume WaitForFirstConsumer placement on target storage. |
| 1.6 | High: retry/recovery mistakes could reset budgets or create concurrent writers. | Inject restart at durable transitions and duplicate corrections; prove one writer and persistent budgets. |
| 1.7 | High: incorrect cleanup could delete another request's or a completed disk's resources. | Inject stale ownership and deletion errors; preserve completed output and demonstrate retained-storage recovery. |
| 1.8 | Medium: misleading or leaking diagnostics could prevent safe remediation. | Run stage/reason mapping and canary-secret checks while preserving unrelated metadata. |
| 1.9 | High: lifecycle changes could orphan state or restart completed conversions. | Uninstall/reinstall with active, failed and succeeded requests and a retained installation/key identity. |
| 1.10 | Medium: incomplete evidence could lead downstream engineers to claim unsupported behavior. | Reproduce the measured case from the handoff and trace every limitation to recorded evidence. |
| 1.11 | Medium: cleanup refactoring could regress proven behavior. | Run established applicable checks and compare public contracts after the sweep. |
| 1.12 | High: accepting simulated or skipped evidence could falsely approve feasibility. | Independently distinguish kind simulation from real target conversion/boot and leave every failed/skipped gate unpassed. |

- Decision: 2026-11-02 — Story-split review moved the minimum protected-namespace trust boundary into story 1, before any trusted completion claim. Its demo is bounded to one fixed anonymous fixture/storage case with explicit retryLimit=0, while the adopted default remains three retries and story 6 implements/tests that policy. Subsequent entries own the named broader matrices; no requirement is discarded.

- Story 1.13 risk: High — loss of disk/attempt isolation or excessive worker permissions could expose credentials or corrupt PVCs. Additional check: interrupt QEMU between output flush and result publication; independently verify no handoff or second writer can occur.
- Story 1.17 risk: High — a green privileged nested-builder spike could be mistaken for product adoption or leak privilege into tenant/controller surfaces. Additional check: raw-on-PVC only; record privilege surface; kind ≠ OpenShift; decision memo required before any AD-18 retirement.
