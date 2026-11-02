---
title: Bootc Volume Populator
status: draft
created: 2026-10-27
updated: 2026-10-27
---

# Product Brief: Bootc Volume Populator

## Executive Summary

Bootc Volume Populator will let OpenShift Virtualization users request a VM boot disk directly from a bootc container image pull spec. A user will create a data source and PVC; the populator will prepare the disk while the cluster provisions storage. The resulting PVC will be ready for an existing VM workflow to consume.

Today, users first convert a bootc image into a disk image, for example with `bootc-image-builder`, then make that artifact available to OpenShift Virtualization. This project removes that separate conversion workflow from the user's path. It packages the populator and its required components as a Helm chart for clusters where OpenShift Virtualization is already installed.

## Initial Technical Direction

Prototype **bcvk** first as the conversion engine. Its documented `to-disk` flow creates persistent disk images from bootc containers, including qcow2. This is a closer fit for the requested container-to-disk path than wrapping the existing `bootc-image-builder` command. However, bcvk's documented unprivileged example is for ephemeral VMs using a host virtualization stack; it does not establish that disk creation can run in an OpenShift worker pod with minimal privileges. The upstream `bootc install to-disk` path documents a privileged container requirement. Treat the bcvk choice as a prototype recommendation, not a production architecture decision, until a security and storage proof of concept passes. See the [bcvk README](https://github.com/bootc-dev/bcvk) and [`bootc install to-disk` documentation](https://github.com/bootc-dev/bootc/blob/main/docs/src/man/bootc-install-to-disk.8.md).

The key feasibility gate is to produce a bootable disk in the target PVC while granting the conversion workload only the permissions and device access it needs. If that cannot be achieved within the project's privilege constraint, revisit the conversion design before expanding scope.

## The Problem

Bootc images are distributed as container images, while a VM needs a bootable disk on persistent storage. The current conversion path asks an operator to run a privileged image-building container, manage its container storage mount and output files, and then connect the resulting disk to the VM workflow. That manual handoff slows experimentation and creates another process to secure and maintain.

## The Product

Provide a Kubernetes volume populator integrated with the cluster's existing CSI storage. Users point a custom data source at a bootc image pull spec and request a PVC. The populator converts the image and writes a bootable disk into the requested volume. Kubernetes' volume populator contract connects the custom data source to PVC population; it does not itself create or start a VM. See the [Kubernetes volume populator documentation](https://kubernetes.io/docs/concepts/storage/volume-populators-and-data-sources/).

Install and configure the controller, data source API, and supporting workloads through a Helm chart. Assume OpenShift Virtualization is installed; deploying or configuring OpenShift Virtualization is outside this product.

## Who This Serves

OpenShift platform and virtualization administrators, plus developers who build bootc images and want to use them as VM disks. They need a repeatable way to request a disk from an image reference without running a separate image conversion job by hand.

## Success Criteria

- A user can provide a bootc image pull spec through the data source workflow and receive a populated PVC.
- A VM can boot from the resulting PVC using the existing OpenShift Virtualization workflow.
- The Helm installation registers the data source/populator components and runs on the stated supported OpenShift version.
- The conversion workload's required privileges are documented, minimized, and accepted as a release gate.
- Failures are visible through Kubernetes resource status and events so users can identify image pull, conversion, and storage errors.

## Scope

**V1 includes:** image pull spec as the source; conversion into a PVC-backed boot disk; Kubernetes-compatible data source and populator behavior; support for OpenShift clusters with OpenShift Virtualization installed; Helm chart packaging; clear status and failure reporting.

**V1 excludes:** creating or starting VM resources; installing OpenShift Virtualization; general-purpose image conversion; production image building for non-bootc containers.

## Assumptions to Confirm

- [ASSUMPTION] Target OpenShift is 4.20 or later, using `dataSourceRef` for a custom resource source. OpenShift 4.20 enables volume population by default and ships a validator, but does not include populator implementations. Earlier releases differ in their volume populator source behavior. See [OpenShift 4.20 storage documentation](https://docs.redhat.com/en/documentation/openshift_container_platform/4.20/observability/storage/using-container-storage-interface-csi).
- [ASSUMPTION] V1 produces qcow2, subject to confirmation that the selected CSI storage and OpenShift Virtualization workflow support the chosen PVC format and access mode.
- Adopted technical design (2026-11-01): explicit credentials use a namespaced user Secret reference. The controller copies that authorized Secret into its namespace for the worker and deletes the copy after success/failure and recovery cleanup. If omitted, the worker mounts the local default Secret directly. Datasource/original PVC remain in the user namespace; prime/worker reside in the controller namespace. See architecture AD-2/AD-4/AD-7; enforcement remains security-gated.
- [ASSUMPTION] V1 targets a single architecture and a documented set of bootc images; the architecture and compatibility matrix remain to be selected.
- [ASSUMPTION] The initial deployment is for internal evaluation and implementation planning, not a public launch or commercial pitch.
