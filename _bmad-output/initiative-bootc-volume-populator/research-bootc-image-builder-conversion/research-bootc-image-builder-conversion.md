---
title: 'Technical research: bootc-image-builder conversion'
type: technical
topic: 'bootc-image-builder conversion'
decision: 'Assess whether and how bootc-image-builder conversion behavior should be reproduced in bootc-volume-populator'
source: native-research
status: complete
claims: "4 verified, 2 unverified"
preset: standard
validation: normal
created: '2026-10-27'
updated: '2026-10-27'
---

# Technical research: bootc-image-builder conversion

**Decision this research serves:** Assess whether and how bootc-image-builder conversion behavior should be reproduced in bootc-volume-populator.

## Executive summary

`bootc-image-builder` is an image construction system that installs a bootable container into a real bootable disk layout and emits formats such as raw or QCOW2. Red Hat describes the operation as equivalent to installing a bootc image, with the resulting machine retaining registry-based bootc updates [1]. The supported path consumes a pre-pulled OCI image from container storage and runs the builder rootfully with `--privileged`; its documented container invocation also exposes output storage and relaxes SELinux labeling [1][2].

The implementation has since moved into osbuild’s unified `image-builder` project. Its public docs say the bootc container is the source of the filesystem and normally the buildroot; a separate buildroot ref is available if the source lacks build tools [2][3]. Raw and QCOW2 are artifact targets over that bootc input [4][5]. The current unified builder takes its partition layout from image-type defaults or a `disk.yaml` supplied inside the bootc image; that layout specifies partition table and filesystem payloads [7]. It also derives build configuration from the container (including `bootc print-config`), with historical and current locations for builder metadata [7]. Reproducing the behavior therefore means reproducing a disk installation/build pipeline, not copying OCI layers to a file.

This checkout has no committed application source or existing conversion implementation to compare. A major unresolved feasibility issue is whether the project can supply equivalent disk/filesystem-building operations under its intended Kubernetes privilege and storage constraints; the documented Red Hat procedure uses privileged execution. The evidence supports treating osbuild/image-builder as the behavioral reference and evaluating integration with it before attempting a separate implementation. Internal implementation stages and stable library/API boundaries are not fully documented by the sources reviewed.

## Integration and interoperability

The input contract is an image reference already present in the invoking user's container storage. This intentionally avoids registry credential access inside the build process; the operator/runtime must arrange pulling and storage visibility before invoking image-builder [2]. Red Hat's examples bind mount Podman's storage into the builder container [1].

The output contract is a bootable disk artifact: raw is a partitioned disk format and QCOW2 is a virtual disk format. The osbuild raw type supports bootc-source builds and selected blueprint customizations; package sets do not describe the operating-system payload because it comes from the container [4][5].

The standard Red Hat container invocation uses root, `--privileged`, output/config mounts, and `--security-opt label=type:unconfined_t` [1]. These requirements are materially different from a typical restricted Kubernetes workload. Public docs do not establish that the same pipeline can run safely with narrower capabilities, device access, or an arbitrary PVC mounted as output.

## Implementation reality

Image Builder defaults to using the source bootc container as the buildroot. If that source lacks tools required for conversion, `--bootc-build-ref` allows a separate buildroot image [2]. The available docs describe an inspectable osbuild manifest as the list of steps that assemble an image, and expose `bootc inspect` to show gathered source-image metadata; that inspect output is explicitly unstable [2]. The docs do not establish an enduring internal API suitable for direct embedding. The standalone bootc-image-builder repo was archived on June 18, 2026; its source was merged into `osbuild/image-builder`, and the old container is documented as a compatibility transition path [3][6].

Current repository coverage: none in the inspected checkout. There is no committed tree (`HEAD` is absent), and the working directory contains BMAD metadata only. Repository source search found no bootc, raw/QCOW2, QEMU, or conversion code. Thus this research identifies the external behavior but cannot compare it against a project implementation.

## Cross-dimension insights

The conversion boundary combines three distinct responsibilities: ensuring the input image is locally available, constructing/installing its filesystem into a bootable partitioned disk, and writing a selected disk artifact. The documented interface allows the builder to own all three, while the project's intended volume-populator context may already own image acquisition and PVC output. How to divide these responsibilities remains an architecture decision; current sources do not prove the builder can be embedded as a restricted in-cluster service.

## Recommendations

- Use the current `osbuild/image-builder` project as the behavior reference; do not base new work on the archived standalone repository [3][6]. Confidence: high.
- Before choosing a reproduction strategy, validate a real raw and/or QCOW2 build against the target Kubernetes/OpenShift security policy and PVC mode. The supported Red Hat examples require privileged execution [1], and the repository currently has no implementation.
- Treat container storage, buildroot tools, partition/filesystem creation, bootloader/initramfs setup, and disk-image emission as separate behaviors to account for in design. Confidence: medium; exact internal stage mechanics were not exhaustively verified from source.

## Open questions

- Which exact release/digest of `registry.redhat.io/rhel10/bootc-image-builder:latest` is in scope? The `latest` tag is mutable and its internal contents were not pulled or inspected in this research run.
- Can the unified image-builder pipeline run within the target pod's allowed capabilities, mounts, SELinux profile, and storage class? Requires a target-cluster prototype.
- What is the project's source tree and desired repository base? This checkout currently has no initial commit or application source.
- Does the target consume a raw image file on a Filesystem PVC, a raw Block-mode PVC, QCOW2, or more than one representation?

## Source appendix

| Ref | Supports | Publisher/date | Source |
| --- | --- | --- | --- |
| [1] | Conversion equivalent to install; disks remain bootc-updatable | Red Hat, rolling docs, accessed 2026-10-27 | https://docs.redhat.com/en/documentation/red_hat_enterprise_linux/10/html-single/using_image_mode_for_rhel_to_build_deploy_and_manage_operating_systems/using_image_mode_for_rhel_to_build_deploy_and_manage_operating_systems |
| [2] | Local storage input, buildroot behavior, manifest and inspect | osbuild project, rolling docs, accessed 2026-10-27 | https://osbuild.org/docs/developer-guide/projects/image-builder/usage/ |
| [3] | Unified image-builder successor and deprecation | osbuild project, rolling docs, accessed 2026-10-27 | https://osbuild.org/docs/bootc/deprecation-notice/ |
| [4] | Raw bootc artifact contract and supported customizations | osbuild project, generated 2026-10-01, accessed 2026-10-27 | https://osbuild.org/docs/user-guide/image-descriptions/bootc/raw/ |
| [5] | QCOW2 bootc artifact contract | osbuild project, generated 2026-10-01, accessed 2026-10-27 | https://osbuild.org/docs/user-guide/image-descriptions/bootc/qcow2/ |
| [6] | Source moved; archived June 18, 2026 | osbuild project, accessed 2026-10-27 | https://github.com/osbuild/bootc-image-builder |
| [7] | Image-contained disk.yaml, partition layout, config locations and variants | osbuild project, rolling docs, accessed 2026-10-27 | https://osbuild.org/docs/developer-guide/projects/image-builder/advanced/bootc/sources-of-configuration/ |

## Staleness map

Version and compatibility details are the fastest-aging claims; re-check the current image tag, image-builder migration status, and target-cluster privilege requirements by 2026-11-01, the earliest re-check date computed from the technical pack’s one-month freshness bar. This research did not pin the `latest` image digest, so it should be refreshed against the exact image version before a build plan is approved. Partition layout and build configuration are image-provided inputs and should be inspected for each supported source image.
