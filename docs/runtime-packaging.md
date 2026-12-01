# Runtime packaging and installation trust

Decision date: 2026-11-26. This supersedes new KubeVirt worker admission and the
AD-18 bootc worker-OS/containerDisk release path. Historical evidence under
`docs/story-*` and `vm-contracts-v2.md` stays as a record of those earlier runs.
Customer inputs remain bootc images. The product still stops at the populated PVC.

## One image

`cmd/bootc-volume-populator` is the only controller, reset and verify process.
`controller`, `reset` and `verify` select the role before any Kubernetes client
or token is created. A legacy argument list keeps its old meaning: `--mode` is
reset, verifier flags stay read-only, and other flags stay the controller.
The kind fixture worker remains a separate image at
`test/images/fixture/Containerfile`. Reset and controller publication use the
same digest.

## Installation trust

One read-only installation CA bundle is mounted with `--trust-bundle`. HTTPS
registry clients use only that bundle. A missing, malformed or rejecting bundle
fails closed. TLS verification is never disabled and there is no ambient-root
fallback. Fixture HTTP remains the explicit insecure allowlist.

The accepted attempt copies the bundle into an immutable Secret and records
`trustSHA256`. A rotation or restart keeps using that copy. Other requests read
the current installation bundle. Completed output is not deleted because trust
changed.

## Appliance builder

New appliance attempts embed the image-builder OCI archive on the guest disk and
`podman load` it into that attempt's scratch storage. They do not pull a builder
image at population time. An invocation that still carries `builderImage` keeps
the registry pull. Schema 2 KubeVirt records are not migrated, reinterpreted as
Pods, or used to start another writer. Reconciliation returns
`StateRecoveryRequired` and does not delete retained output.

## Maintainer release

`hack/worker-appliance/cloud-release.py` is the release entry. It pins
Fedora Cloud Base Generic 45-1.4
(`Fedora-Cloud-Base-Generic-45-1.4.x86_64.qcow2`, SHA256
`50bdc5e70f6a24f540932d15411c1c6ae9fcfa40fb990d876d83c5cc823b2ad0` from
`Fedora-Cloud-45-1.4-x86_64-CHECKSUM`), customizes it with `virt-customize`,
embeds the builder archive, and plans one outer QEMU image. It does not use an
RPM lock file, containerDisk, packager or composer, and it does not run
virt-customize or publish from a cluster. Kind success remains simulated
evidence. Target conversion, matching-PV handoff and external boot are still
required and are not claimed here.
