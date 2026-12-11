# Bootc Volume Populator

Bootc Volume Populator prepares a bootable raw-disk PVC from a bootc image.
The kind fixture in this repository writes deterministic simulated bytes.
Real conversion on a target cluster is validated manually by the project owner.

## Guides

- [Simulated kind fixture](kind-fixture.md) covers local Podman and Docker setup, the CI lanes and the release procedure.
- [Diagnostics](diagnostics.md) covers original-PVC annotations, events and remediation.
- [Cleanup and retained storage](cleanup-recovery.md) covers what uninstall keeps.
- [Runtime packaging](runtime-packaging.md) covers the controller image and installation trust.

Experiment notes and story evidence are listed in the navigation. They record what was observed. The product contract is the guide set above and the repository planning documents.
