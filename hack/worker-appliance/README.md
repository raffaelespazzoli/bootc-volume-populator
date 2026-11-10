# Fedora bootc worker appliance

The reusable worker OS uses the retained, digest-pinned Fedora 44 bootc source
from Story 1.2. The original upstream index is no longer available; the retained
source adds only project labels. `cloud-init-26.1-1.fc44.noarch` is the direct
addition. The image records every installed package NEVRA in
`/usr/share/bootc-populator/packages.txt`; retain that inventory and the build log.
The build compares the complete installed NEVRA set against
`build/worker-appliance/packages.lock`, including transitive dependencies and the
base packages. That manifest was extracted from the accepted worker OS digest
`sha256:7a310c7da715c75cccd05df6d607f11cc2c46e332858f336a46fb646998a87f2`.
A repository change that resolves different packages fails the build. This is a
version-closure check, not a promise of byte-identical image rebuilds or continued
availability of old RPMs. Updating the lock requires a reviewed dependency change
and new appliance conversion/boot evidence; do not regenerate it during builds.
The runtime consumes only the final immutable containerDisk digest. No package
bootstrap runs per conversion request.

Build and publish the bootc OS into the existing public worker repository:

```sh
podman build --platform linux/amd64 --pull=missing \
  -f build/worker-appliance/Containerfile \
  -t quay.io/raffaelespazzoli/bootc-volume-upload-worker:story14-bootc .
podman push --digestfile /tmp/worker-os-digest \
  quay.io/raffaelespazzoli/bootc-volume-upload-worker:story14-bootc
```

Convert its digest in an isolated bootstrap VM, independently of the provider.
The bootstrap Fedora Cloud utility VM is distinct from the resulting bootc
appliance and is not evidence that the appliance itself booted:

```sh
python3 hack/worker-appliance/bootstrap.py run --context etl7 \
  --source quay.io/raffaelespazzoli/bootc-volume-upload-worker@sha256:<os-digest> \
  --worker quay.io/raffaelespazzoli/bootc-volume-upload-worker@sha256:96ee2625a5283c739e1e7d3d5395c1c8de1d548ae10d146bdd39e06b52ee457c \
  --run-id <fresh-uuid> --build-seconds 3600 --evidence-dir /tmp/worker-bootstrap
python3 hack/worker-appliance/export.py --evidence-dir /tmp/worker-bootstrap \
  --output bin/worker-artifacts/worker.raw
python3 hack/worker-appliance/package.py --evidence-dir /tmp/worker-bootstrap
```

Export checks the exact stopped VM/VMI/launcher and PVC identities, streams the
read-only block device compressed into a sparse workspace file, then independently
checks its GPT and full artifact checksum. A partial export is never reused.
Use the workspace filesystem for the 10Gi raw disk, not memory-backed `/tmp`.
The resulting `lineage.json` maps OS digest, builder digest, disk checksum and
containerDisk digest; package/publish additionally verifies anonymous access.
Only the reusable public worker OS may be exported or published by this pipeline.

Packaging uses `scratch`, `/disk/disk.img`, raw format and UID/GID 107, matching
[KubeVirt's containerDisk requirements](https://kubevirt.io/user-guide/storage/disks_and_volumes/).
Production cloud-init payloads are embedded in the controller, hash-paired with
the invocation, and written to writable `/var/lib/bootc-worker` in the guest.
Source credentials arrive only via selected Secret virtiofs and remain in tmpfs;
cloud-init contains no credential values.

The target acceptance suite must separately prove boot and conversion using the
published appliance, private source authentication, verifier/handoff and external
consumer boot. Build/export success alone does not satisfy those gates.
