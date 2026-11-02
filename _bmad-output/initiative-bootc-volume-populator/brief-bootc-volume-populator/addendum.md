# Addendum: Technical Context and Constraints

## Conversion options raised

- **`bootc-image-builder`:** can produce qcow2 from a bootc image using a privileged Podman invocation with host container storage mounted. Wrapping this flow may be straightforward, but its privilege and host-storage requirements may not fit a Kubernetes populator container.
- **`bcvk`:** identified as a potentially simpler bootc conversion path. Its exact capabilities, output handling, privilege needs, and suitability for producing a PVC-backed disk remain to be validated.

## Product constraints from the brief

- The source experience should allow a user to point to a container pull spec through the volume populator and data source workflow.
- Keep the populator's required privileges to a minimum.
- Assume OpenShift Virtualization is installed in the target environment.
- Package and install the solution as a Helm chart.
- V1 ends with a populated PVC that an existing OpenShift Virtualization workflow can use; it does not create or start VM resources. Adding VM creation or launch would require work beyond the volume populator's contract.
- This brief supports internal project planning.

## Questions for downstream technical design

- Which bootc image architectures, boot modes, and output disk formats are supported?
- Does conversion happen directly into the target PVC, or through an intermediate artifact?
- Credential mechanism and placement are now adopted in architecture AD-2/AD-4/AD-7 (2026-11-01): local default mount or inward copy of an explicit user Secret, with cleanup after success/failure. Authorization/default eligibility and recovery enforcement still require security validation.
- Which PVC access modes and storage backends are supported?
- Which CSI provisioner/data-source API versions and OpenShift Virtualization versions are in scope?
- What security context and cluster permissions are required by the chosen conversion path?

## Research notes

- Kubernetes volume populators use a custom data source referenced by a PVC; the populator prepares the volume while the storage system provisions it. The feature is GA in Kubernetes 1.33. See [Kubernetes volume populators and data sources](https://kubernetes.io/docs/concepts/storage/volume-populators-and-data-sources/) and the [Kubernetes 1.33 GA announcement](https://kubernetes.io/blog/2025/05/08/kubernetes-v1-33-volume-populators-ga/).
- OpenShift Container Platform 4.20 uses `dataSourceRef` for custom resource data sources, enables volume population by default, and supplies a data source validator, but does not include a populator implementation. Versions 4.12–4.19 use the older `dataSource` behavior with a narrower set of source objects; confirm the supported release and API version in the technical design. See [OpenShift 4.20 storage documentation](https://docs.redhat.com/en/documentation/openshift_container_platform/4.20/observability/storage/using-container-storage-interface-csi).
- The current [bcvk README](https://github.com/bootc-dev/bcvk) describes `bcvk to-disk` creating persistent disk images, including qcow2. Its no-privilege example is `bcvk ephemeral`, which reuses a host virtualization stack; that does not establish that `to-disk` can run in a minimally privileged Kubernetes pod.
- Upstream [`bootc install to-disk` documentation](https://github.com/bootc-dev/bootc/blob/main/docs/src/man/bootc-install-to-disk.8.md) says the command must run in a privileged container to access block devices. Whether bcvk's VM-based flow can safely and practically change that boundary in OpenShift remains unverified.
- [bootc documentation](https://bootc.dev/bootc/) describes bootc as delivering transactional operating-system updates through OCI/Docker images. A conversion route still needs to be tested against the target OpenShift Virtualization and storage environment.

