# Reconciliation: Conversion Research

Compared the user's supplied bootc install, bcvk, and bootc-image-builder inputs and the primary-source follow-up in `addendum.md` against the PRD draft.

## Gaps and retained uncertainty

1. **No approach can yet be called least-privilege compatible.** The PRD correctly makes least privilege a release gate and keeps the converter open. The source docs indicate `bootc install to-disk` runs privileged and can access host block devices; Image Builder often needs root for mounts and loopback devices. These are direct concerns under the user's constraint. A target OpenShift prototype remains necessary before any option can be supported.

2. **bcvk's Podman concern needs a more precise boundary.** The user suspects Podman cannot run in the populator pod. The cited bcvk README says `to-disk` wraps `bootc install to-disk` in an ephemeral VM; its broader ephemeral workflow uses Podman and requires the host virtualization stack (including QEMU and virtiofsd). The PRD/addendum correctly leave PVC integration and pod privileges unresolved, but should make the runtime location and dependency question explicit if this work moves into architecture.

3. **Image Builder has a source-image staging dependency as well as a privilege question.** The current Image Builder usage guide says bootc source references must already be in the invoking user's container storage, and build operations need root privileges in many cases for mounts and loopback devices. The PRD captures the privilege risk but its requirements do not yet say how image pull, local image storage, conversion, and PVC output fit together. This belongs in the prototype/architecture decision, not as a chosen PRD implementation.

4. **Raw versus QCOW2 is still an explicit product decision.** The user's stated target is raw, while the brief previously assumed QCOW2. OpenShift Virtualization documentation lists both formats. The PRD preserves raw as an assumption and asks whether QCOW2 is also acceptable, which accurately reflects the evidence. Do not convert the raw preference into a settled requirement until the target workflow and OpenShift release are confirmed.

5. **Artifact format and PVC volume mode are different questions.** A raw disk image artifact can be stored as a file on a Filesystem-mode PVC or be written as a raw Block-mode volume, depending on the workflow. The draft appropriately leaves volume mode and storage compatibility open, but architecture validation should explicitly test which representation the populator and OpenShift Virtualization consumer require.

## Coverage confirmed

- The PRD includes the user's least-privilege constraint, PVC-backed bootable output, Kubernetes status/events, Helm installation, and the boundary that VM creation remains in the existing workflow.
- The PRD and addendum keep all three conversion options visible, record the documented limitations, and avoid selecting an engine without feasibility evidence.
- No research claim establishes that Image Builder, bcvk, or the bootc install flow can currently meet the intended in-pod least-privilege profile. The addendum marks this correctly as a prototype question.
