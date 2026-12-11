# Bootc Volume Populator

Bootc Volume Populator turns a [bootc](https://bootc-dev.github.io/bootc/)
container image into a bootable raw-disk PersistentVolumeClaim (PVC). You
point a PVC at a `BootcImage` object, and the PVC binds once it holds the raw
disk image built from that bootc image.

## The problem it solves

A bootc image is an ordinary OCI image that carries a full operating system.
To run it as a virtual machine you need a disk image, which normally means
running a converter on a workstation, uploading the result and importing it
into the cluster. This project does that conversion inside the cluster, on
demand, every time a PVC asks for it.

## How it fits

The project is a Kubernetes
[volume populator](https://kubernetes.io/blog/2022/05/16/volume-populators-beta/).
You create two objects in the same namespace:

- a `BootcImage` whose only field is `spec.image`, the image reference;
- a PVC whose `dataSourceRef` names that `BootcImage`.

The controller resolves the image digest, runs a converter Pod that writes a
raw disk onto a temporary volume, verifies it, and hands the volume over to
your PVC. A VirtualMachine can then use the PVC as its root disk, or
OpenShift Virtualization can clone it into new VMs.

## Scope

The project stops at the populated PVC. It does not create or manage
VirtualMachines, install virtualization, or publish disks anywhere outside
the cluster. Updating a running VM's operating system is the job of
`bootc upgrade` or a fleet manager, not of this populator.

## Where to go next

- [Architecture](architecture.md) explains the components, the conversion
  workflow, status reporting, retries and the security model.
- [Installation](installation.md) installs the Helm chart.
- [Getting started](getting-started.md) boots a VM from a bootc image and
  builds a golden base image for OpenShift Virtualization.
