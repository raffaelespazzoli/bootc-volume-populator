# Superseded for new worker admission on 2026-11-26

New releases use `docs/runtime-packaging.md`: one Pod-hosted QEMU image built from
a virt-customize Fedora Cloud disk. This file remains the historical AD-18 record.

# Adopted VM worker and Fedora bootc appliance

Status: adopted direction by explicit user instruction, 2026-11-08. Build pipeline and controller integration remain implementation work. This decision is AD-18 in the architecture spine.

## Worker image delivery

1. Build a Fedora **bootc** image for the conversion worker from a maintained Containerfile. Include cloud-init, Podman and the runtime dependencies needed by the existing conversion scripts. Pin the Fedora base and conversion tooling; record their versions and digests. Provision runtime dependencies at image-build time rather than installing packages during every request.
2. Convert that worker bootc image into a bootable VM disk in a separate build/release step. This is the worker appliance's OS disk, not a user's requested output disk. The bootstrap build must be runnable without a deployed populator; document its build environment and conversion invocation.
3. Package the resulting VM disk in a KubeVirt-compatible **containerDisk OCI image** and publish it to `quay.io/raffaelespazzoli/<image-name>`. All images built for this project go to Quay, never directly to the cluster registry. Record the mapping from worker bootc digest to converted disk checksum and final containerDisk digest. Exact repository names and the containerDisk disk format/layout are implementation choices to validate; none is claimed published by this decision. New repositories must be made public before anonymous-pull validation.
4. Launch each conversion worker VM from the final containerDisk image **pinned by digest**. A bootc OCI filesystem image is not itself the converted containerDisk. Each attempt gets its own disposable OS-disk instance; scratch and output remain separate request-owned storage.
5. Supply the already developed conversion code and per-attempt configuration through cloud-init. Retain the systemd supervisor, bounded execution, serial logging, disk guards, verification and automatic poweroff. Remove the prototype's per-boot DNF bootstrap once equivalent dependencies are baked into the worker OS. Version the cloud-init payload together with its compatible worker OS/tooling; freeze that pairing for an attempt.

```mermaid
flowchart LR
  C[Fedora bootc worker Containerfile] --> B[Worker bootc OCI image]
  B --> D[Build-time conversion to VM disk]
  D --> Q[Quay containerDisk image]
  Q --> V[Disposable worker VM OS disk]
  I[Existing cloud-init conversion code] --> V
  U[Requested source bootc image] --> V
  V --> S[Request scratch PVC]
  V --> O[Output PVC prime]
  V --> L[ttyS0 to guest-console-log]
  V --> P[Result and poweroff]
```

The existing pinned Image Builder container may continue to execute inside the guest, as proven by the prototype. Baking its runtime into the appliance does not authorize an unpinned builder download. Whether to preload that container or package the CLI in the worker OS is a build implementation choice; preserve and test the existing cloud-init invocation when making it.

## Runtime and security boundary

The controller/provider owns disposable **worker** VM lifecycle in the protected controller namespace. OpenShift Virtualization remains a prerequisite; the product does not install it. The consumer's VM remains outside product scope. Publishing the reusable worker appliance is allowed; publishing users' populated disks is not.

Rootful Podman and a privileged Image Builder container are permitted **inside the isolated guest**. AD-4 (amended 2026-12-03) separately allows measured privileged/hostPath/device elevation for **operator-owned conversion workers in the controller namespace**; it still forbids that elevation for tenant namespaces and the long-lived controller. Workers receive no controller identity or Kubernetes API token. Preserve selected-credential authorization and isolation; private credential delivery into the guest still needs implementation and validation and must not be embedded in public OS images or logged cloud-init content. Story 1.17 spikes an alternate nested-builder Pod path; do not read this file as forbidding that spike.

Cloud-init starts the existing bounded systemd service, with serial-getty disabled. Guest stdout/stderr reaches `/dev/ttyS0`; `logSerialConsole: true` exposes it through the virt-launcher Pod's `guest-console-log` container. Keep `runStrategy: Once` and power off on success, failure or deadline. Shutdown and VMI success alone do not prove conversion success. A failed or missing structured result must never authorize handoff.

The worker OS disk, scratch PVC and output PVC are distinct. Scratch holds container storage, cache and intermediate artifacts. Only verified output reaches the prime. Product admission uses configured class names (historical prototypes pointed those at measured Trident classes) and admits matching RWO or RWX output; scratch remains Block/RWO. This decision does not silently establish support for every storage backend or mode.

## Evidence and implementation gates

The [VM feasibility report](../../../docs/vm-worker-feasibility.md) and [recorded evidence](../../../docs/vm-worker-evidence.json) establish conversion, serial logging, poweroff and independent read-only verification on etl7. That successful run used an upstream Fedora Cloud containerDisk, not the new Fedora bootc-derived worker appliance. Re-run these checks with the newly built appliance before treating the new image supply chain as validated.

Before production integration:

- Build/publish the worker bootc and containerDisk artifacts, verify anonymous digest pulls, and test cloud-init compatibility, boot and conversion using the published containerDisk.
- Version the worker identity/result contract for VM, VMI and launcher relationships. Existing Pod-UID/termination-message rules in AD-8/AD-15/AD-17 are the old transport and need explicit migration. Preserve attempt isolation, trusted controller-owned state and upgrade compatibility; do not promote diagnostic serial-log parsing to the production completion protocol without a reviewed contract.
- Implement scoped VM/VMI observation and lifecycle RBAC, credential delivery, owned-resource cleanup and adoption, and controller/Helm integration.
- Resolve Block versus Filesystem prime mapping and prove lib-volume-populator handoff, interruption/retry safety, consumer boot, and remaining release gates. Keep the prior unrelated Helm lifecycle failure recorded until resolved.

This record changes the selected architecture. It does not claim the worker appliance has already been built or the production controller refactored.

## Story 1.4 implementation contract — 2026-11-09

The approved [VM contracts v2](vm-contracts-v2.md) define configuration-driven output admission (matching claim/prime RWO or RWX; scratch remains Block/RWO), separate bounded scratch result slot, selected Secret virtiofs transport, VM/VMI/launcher/verifier identities, independent restricted read-only verification and retained PV-binding evidence. They supersede Pod-only transport for new v2 requests while preserving v1 fixture records and completed output. Defaults remain directly mounted and may rotate; explicit credentials use authorized filtered copies. Real Filesystem support remains Story 1.5 work. Contract publication and the Block-read probe do not establish appliance, private conversion, handoff or consumer-boot acceptance.

## Story 1.13 measured Pod appliance direction — 2026-11-11

For new opt-in `appliance` attempts, replace the KubeVirt worker VM API transport
with the packaged Go launcher and direct QEMU in one restricted-v2 nonroot Pod.
The isolated guest still owns rootful Image Builder execution. KVM device-plugin
availability remains an external prerequisite; this does not authorize host
mounts, host namespaces, added capabilities or privileged Pods. The versioned
[appliance contracts v3](appliance-contracts-v3.md) define fw_cfg data-only input,
record-v3/result-v4 identities, live read-only credential virtiofs, precise
Pod-terminal cessation, retained-writer finalizer, independent verification and
FS disk.img 0666 compatibility rationale. Retained VM attempts keep this file's
original VM lifecycle and their exact v2 contracts; configuration changes never
reinterpret active work.

Transport feasibility passed on etl7 for Block and Filesystem, including private
source auth, independent full-disk readback and external boot/shutdown. Evidence
and limitations are in [Story 1.13 evidence](../../../docs/story-1.13-evidence.md).
Those early experiments used the legacy Python payload to isolate outer transport.
Final-3 subsequently passed packaged-Go conversion, full provider handoff and
external boot across the measured immediate/WFFC storage matrix, plus mixed-runtime
adoption and completion. The sanitized final-3 index is
[Story 1.13 acceptance](../../../docs/story-1.13-acceptance-index.json); historical
transport-only observations do not replace that evidence.
