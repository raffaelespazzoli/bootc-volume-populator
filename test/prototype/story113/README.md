# Packaged Go appliance acceptance

This directory separates transport feasibility from provider acceptance. All
commands require the authorized etl7 cluster. They retain exact identities and
failed resources; never reuse a run name or silently remove an ambiguous writer.
No command publishes a user output disk. OS export/package tooling is limited to
the reusable worker repository and checksum-verified bootstrap output.

`probe.py --evidence <fresh-directory>` runs the legacy payload transport probe.
`--runtime-sha256 <packaged-binary-hash> --image <outer-digest> --verifier-image <verifier-digest>`
selects the packaged Go runtime: its ConfigMap contains only `request.json`, the
launcher obtains its Pod UID through downward API, and the guest binary is baked
into the OS. `--filesystem`, `--source <digest>` and `--credential-secret <name>`
select fresh output mapping and a read-only selected-key default Secret mount.
`wait_verify.py --evidence <directory>` requires terminal exact writer identity,
no other volume users and unchanged PVC UIDs before independent verification.
`boot.py --evidence <directory>` tests a separate consumer and always records its
stop/cessation. These standalone probes do not establish provider handoff.

`make test-story113` runs the actual Helm-installed provider matrix using:

- `BOOTC_STORY113_VALUES`: JSON values with `worker.mode=appliance`, public Quay
  digests for controller/outer appliance/builder/verifier, packaged guest binary
  `runtimeSHA256`, stable installation/key identities and `retryLimit=0`.
- `BOOTC_STORY113_PREFIX`: fresh `story113-...` prefix, maximum 30 characters.
- `BOOTC_STORY113_EVIDENCE`: fresh local evidence directory.

The matrix exercises Block/Filesystem and Immediate/WFFC, independent output
verification, durable handoff/PV claim UID, external boot/shutdown, failed
prebuild capacity and disabled admission. It deploys release `story14` in
`bootc-volume-upload`, preserving the stable installation identity and retained
legacy requests. It creates scoped WFFC derivative storage classes and leaves
failed storage retained. Existing authenticated fixtures `story14-source-auth`
and the configured local default are prerequisites; their bytes are never
included in evidence. This is an integration test harness, not product-managed
consumer VM lifecycle.

Additional rotation, concurrent isolation, interruption/exhaustion and
mixed-runtime reinstall evidence is required by the story plan. Matrix success
alone is not permission to mark the story built. Final legacy and kind fixture
regression gates remain mandatory. Kind fixture tests simulate conversion and do
not prove KVM/OpenShift runtime support.

The outer measured profile is `restricted-kvm-v1`: required restricted-v2 SCC,
nonroot assigned UID, dropped capabilities, no escalation, read-only root,
RuntimeDefault seccomp, no token/host namespaces/hostPath and one externally
provided KVM device. Filesystem disk.img is exclusively created with mode 0666
for the measured consumer UID; PVC authorization and protected namespace prevent
other writers. See the versioned architecture contract for the exact rationale
and retention/cessation requirements.

The four positive matrix rows use the private standard source for Immediate
storage and the pinned public `test/images/bootc-sizing` customization fixture for
WFFC. The latter requests a 12Gi root minimum; the actual raw plan is measured,
not inferred. The gate requires two different independently verified raw sizes.
`BOOTC_STORY113_<CASE>_SOURCE` (case uppercased, hyphens replaced by underscores)
can select another pinned source for an individual row.

`rotation.py` takes the same image/hash/verifier/source pins plus `--authfile`,
`--format json|legacy` and `--when before|during`. It creates a fresh isolated
default Secret and records only its UID/resourceVersions. Before-use testing
rotates an invalid value to valid while a harness-only scheduling gate prevents
execution. During-use testing replaces valid credentials with a deliberately
invalid test value after private pull begins, observes kubelet projection without
printing bytes, and requires the subsequent independent reader to reject success.
It deletes only its own UID-matched Secret after exact writer termination. Both
formats and both timings are required; these probes complement provider selection
and authorization tests rather than replacing them.

`failure.py --evidence <probe>` requires actual terminal writer identity and a
failed independent verifier. `--category` additionally checks a matching bounded
failed result. `--interrupt-stage output-write|output-readback` signals only the
fresh probe's launcher before flush or during post-flush readback, respectively.
The launcher must terminate/reap its child groups; the reader cannot accept a
successful result. `probe.py --deadline-seconds <bounded-seconds>` and
`--scratch-gib <bounded-GiB>` exercise real deadline and storage-exhaustion failures.
The latter must be assessed with measured scratch use, not merely a generic
conversion failure. These arguments configure isolated probes, not product test
hooks. Exact fsync/result write failures are separately covered by Go fault tests.

`adopt.py` requires active schema-2 and schema-3 claims and validates mode change,
Helm uninstall retention and reinstall with frozen identities. Its result is only
the adoption gate; both requests must subsequently complete, retain their exact
PV identities and pass their external consumer checks. `isolation.py` audits the
running provider Pod, exact disk/credential mounts, immutable runtime/config,
missing API token and actual Forbidden API operations as worker/tenant identities.

The nonroot, network-disabled `qemu_fdset.py` regression uses only a disposable
local regular file and the pinned image. Target block-device diagnostics remain
necessary: QEMU requires explicit host_device for fdsets backed by block devices.

When the host API-stream export is too slow, the explicit retained-bootstrap
fallback is `hack/worker-appliance/publish-retained.py`. It requires a matching
successful bootstrap inventory/result and exact-identity recovery evidence,
plus the recorded read-only exporter identity. It publishes only checksum-matched
reusable OS bytes; failed or partial local exports are never packaging input.
Build its pinned tool with `build/appliance/Containerfile.packager` and supply the
published digest through `--tool-image`. Its data ConfigMap is immutable, the
Pod requires restricted-v2, and its own selected registry credential is removed
with UID/resourceVersion preconditions after terminal observation.

`hack/worker-appliance/compose-retained.py --build <build-evidence> --authfile <private-auth> --tool-image <composer-digest>`
uses `build/appliance/Containerfile.composer`. This second restricted Pod mounts
no PVCs. It anonymously verifies the published OS and pinned QEMU base, preserves
the base layers, and repacks the OS at the launcher's fixed path with mode 0444
alongside the hash-matched launcher and pinned helper. It publishes the outer
image, removes its local blobs, and anonymously fetches and verifies the full
result again. The terminal evidence names all input/output image and raw/binary
hashes; its Pod and credential are then removed. No user disk is accepted.

After that lineage exists,
`hack/worker-appliance/finalize-composed.py --evidence <build-evidence> --authfile <private-auth>`
publishes the controller/verifier from the unchanged recorded binaries, records
the build-recipe/source hash and all command exit codes, and writes final pins.
It refuses a reused finalization journal and never silently retries uncertain
publication. The host full-download path and cluster path leave distinct failed
and successful command records. Both are tooling workflows; production workers
never receive registry push credentials or publish output disks.

`profile.py --evidence <fresh-directory> --image <final-outer-digest> --node <target-node>`
repeats the narrower-profile experiments using a restricted, nonroot Pod with no
PVCs, credentials, API token or KVM resource. It requires actual QEMU rejection
without `/dev/kvm` and actual virtiofsd namespace-sandbox rejection, retaining the
admitted profile and bounded diagnostics. A different result requires reviewing
the measured profile; it is never silently treated as the expected failure.

For fresh complete packaging, `hack/worker-appliance/build-go.py --evidence
<fresh-directory> --authfile <private-auth> --cluster-publication` runs the same
compiled-guest/bootstrap pipeline and then the restricted packager/composer path.
It avoids transferring the full raw disk through the host API stream. Successful
bootstrap observations must still match live VM/VMI/launcher/PVC identities.
The first publication records anonymous full verification as pending; only the
composer's fresh anonymous input/output fetch and exact raw/runtime hashes allow
finalization. The default host-export workflow remains available.
