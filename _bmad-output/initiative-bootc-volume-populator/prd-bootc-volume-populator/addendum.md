# Addendum: Bootc Volume Populator

## Conversion approach options raised by the user

The PRD's main narrative should state the conversion capability and privilege requirements without prematurely choosing an implementation. Preserve these options for downstream solution design and record a decision only after feasibility research:

1. Use the `bootc install` flow to turn a bootc container image into a disk image. The user supplied the [bootc install manual](https://bootc.dev/bootc/man/bootc-install.8.html).
2. Use `bcvk to-disk`, described by the user as a wrapper around the install flow that requires Podman. The user suspects Podman cannot run inside the populator pod, so this may not fit the deployment model. Source: [bcvk persistent bootable disk image guide](https://github.com/bootc-dev/bcvk#creating-a-persistent-bootable-disk-image-from-a-container-image).
3. Use `bootc-image-builder` (BIB), possibly running as the populator itself. The supplied example invokes BIB through a privileged Podman container, with an unconfined SELinux label and host container-storage mount. The user wants to investigate whether BIB can run within the populator without that Podman setup.

**Decision question:** Which approach can produce the required raw disk for OpenShift Virtualization while meeting the populator's least-privilege constraint and writing to PVC-backed storage?

**User goal and constraint:** Increase adoption of bootc technology among OpenShift Virtualization users; keep the populator container at least privilege.

## Product and implementation constraints supplied by the user

- The populator must conform to the Kubernetes [Volume Populators and Data Sources framework](https://kubernetes.io/docs/concepts/storage/volume-populators-and-data-sources/).
- The v1 target is OpenShift Virtualization 4.22 on OpenShift Container Platform 4.22, deployed using Helm. The 4.22 target is specific to v1; future versions require explicit compatibility validation.
- If controller/operator behavior is needed, implement it in Go on the Kubebuilder framework. Apply Go and Kubebuilder best practices.
- Define how Go and Kubebuilder best practices are enforced during implementation planning. These language and framework choices guide solution design and do not change the PRD's capability-level requirements.

## Research findings and prototype gate (2026-10-27)

- **bootc install:** The [install manual](https://bootc.dev/bootc/man/bootc-install.8.html) describes making a container image bootable on a block device or prepared filesystem. The [`to-disk` manual](https://bootc.dev/bootc/man/bootc-install-to-disk.8.html) requires the bootc image to run in a privileged container that can access host block devices; it also documents writing a raw file via loopback. The `to-filesystem` path uses a filesystem structure prepared by the caller, but its fit with PVC output and the security gate needs a prototype.
- **bcvk:** [bcvk](https://github.com/bootc-dev/bcvk) creates persistent disk images and supports QCOW2. Its README says `bcvk to-disk` wraps `bootc install to-disk` in an ephemeral VM. The runtime dependencies, PVC integration, and OpenShift pod privilege profile remain unverified.
- **Image Builder:** The legacy [bootc-image-builder repository](https://github.com/osbuild/bootc-image-builder) points to the newer `osbuild/image-builder` project. Its [raw bootc artifact documentation](https://osbuild.org/docs/user-guide/image-descriptions/bootc/raw/) confirms raw output. The [usage guide](https://osbuild.org/docs/developer-guide/projects/image-builder/usage/) says builds often need root access for loopback devices and mounts, and bootc source images must already be in the invoking user's container storage. The docs do not establish least-privilege operation or direct PVC output.
- **OpenShift Virtualization format:** The [4.22 documentation](https://docs.openshift.com/it/documentation/openshift_container_platform/4.22/html/virtualization/creating-virtual-machines) lists both raw and QCOW2. The user confirmed raw as the required v1 output format.

**Research implication (not an implementation decision):** Image Builder currently has the clearest documented raw artifact output, while the available docs do not prove any option meets the least-privilege in-pod requirement. Treat conversion engine, runtime dependencies, privilege profile, and PVC writing path as prototype questions for downstream architecture. The PRD should require the product outcome and least-privilege release gate without selecting a tool.

**Brief's prototype priority:** The brief recommends prototyping bcvk first because its persistent `to-disk` flow appears closer to the requested container-to-disk workflow. This is a prototype priority only, not a product decision: bcvk's documented unprivileged example covers ephemeral VMs, and its persistent-disk flow has not been shown to work inside a minimally privileged OpenShift pod or write to a PVC.

**Suggested next step:** Run the bcvk-first proof of concept against the target OpenShift Virtualization 4.22 workflow. Pass only if the converter can read the authorized image, write a raw disk to the requested PVC, boot through the existing VM workflow, and meet the PRD's least-privilege profile. Record whether Podman, QEMU, virtiofsd, or other host virtualization components are required, and whether each runs inside or outside the populator pod. If bcvk fails, compare Image Builder as an installed CLI and the bootc `to-filesystem` path against the same criteria. This is a test order, not a final engine selection.

**Original platform assumption in the brief:** OpenShift 4.20+ was proposed because the brief's storage documentation identifies `dataSourceRef` support for custom resource sources, volume population enabled by default, and a data source validator. Earlier OpenShift versions use older `dataSource` behavior with narrower source support. The user has since set OpenShift Virtualization 4.22 as the v1 target. Red Hat documents OpenShift Virtualization 4.22 as supported on OpenShift Container Platform 4.22 clusters ([platform support](https://docs.redhat.com/de/documentation/openshift_container_platform/4.22/pdf/virtualization/index)).


## Adopted architecture direction (2026-11-01)

The [architecture spine](../architecture-bootc-volume-populator/architecture-bootc-volume-populator.md) adopts Image Builder inside each conversion worker (AD-6), superseding the historical bcvk-first prototype order above without waiving the feasibility/security gate. AD-2 now places the PVC prime and worker in the controller namespace, configured as the library working namespace. The datasource and original PVC remain together in a user namespace outside it. The worker mounts the local default Secret directly when no explicit reference is supplied. Otherwise, the controller authorizes and copies the referenced user Secret inward, the worker mounts that local copy, and the controller deletes the temporary copy after success or failure and during cancellation/deletion/restart recovery. Preserve the original and default Secrets. Normal library cleanup alone is insufficient for failure cleanup; provider reconciliation must enforce it. Product capability requirements remain unchanged; authorization enforcement and converter feasibility remain gates.

### Credential selection, input changes and bounded retries (2026-11-01)

AD-7 selects an explicit `pullSecretRef` first; an invalid explicit reference fails without fallback. If omitted, use the configured default Secret without additional default-credential eligibility policy. If neither is configured, pull anonymously. An invalid configured default fails rather than falling back to anonymous. Existing namespace/RBAC boundaries and registry permissions still apply.

AD-8 ignores datasource/credential changes during a running attempt and after successful population. Finish handoff of already verified output without rebuilding it. A retry after failure rereads the current datasource identity/spec and selected credentials and resolves the image again; a replacement source UID is recorded as the new attempt input. Missing/invalid current input fails preflight. Freeze credential consumption for the running attempt: the directly mounted default Secret may update, so the worker must use an attempt-local credential snapshot without reloading it. Exact credential-file mechanism remains an implementation/prototype detail.

AD-13 defaults to **three automatic retries after the initial attempt (four total)**, with delays **30 seconds, 2 minutes, 5 minutes**. Retry transient registry/network/storage failures. Invalid input, rejected credentials, unsupported configuration and insufficient capacity fail immediately with user-action guidance. Failed preflight cycles consume the same budget; polling and scheduling waits do not. Persist count, next retry time and terminal guard across reconciliation/restarts. Relevant datasource or selected-credential configuration changes reopen terminal/exhausted requests with a fresh budget; changes within an active retry sequence do not reset it. Remote tag changes alone do not reopen a stopped request. Never reopen a successfully populated PVC. The limit may be administrator-configurable (default three), without a new datasource field.

R2-3 and R2-4 were reopened and their design directions adopted on 2026-11-02: AD-14 uses a protected controller-owned ConfigMap for trusted request state, conservative reconstruction and request-lifetime retention through uninstall/reinstall; AD-15 uses versioned structured worker outcomes with controller-owned retry policy, never treating missing results as success or parsing logs as the protocol. AD-16 keeps lib-volume-populator unchanged: the provider cleans its owned workers, temporary credential copies and scratch, while failed primes/finalizers remain retained with actionable operator intervention where safe library cleanup is unavailable. Preserve verified/completed output and retain unresolved cleanup obligations; ambiguous ownership requires intervention. Detailed shared schemas and runtime validation remain prerequisites, and the prototype and least-privilege gates remain open.

## Adopted VM worker appliance — 2026-11-08

The user selected the successful VM-worker strategy as the direction going forward: build a Fedora bootc worker image, convert it into a bootable VM disk, package/publish that disk as a Quay container image, and start worker VMs from that containerDisk with the existing conversion code supplied through cloud-init. See architecture AD-18 and [the adopted design](../architecture-bootc-volume-populator/vm-worker-architecture.md).

This revises earlier exclusions only for disposable internal worker VMs and publishing their reusable OS artifacts. Consumer VM lifecycle and publishing users' populated disks remain excluded. The live Fedora Cloud VM experiment proves the runtime approach; the Fedora bootc-derived appliance build/publish/boot path and production integration remain unimplemented and require validation.
