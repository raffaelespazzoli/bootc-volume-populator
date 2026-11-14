# Story 1.13 implementation evidence

Status: original Story 1.13 build accepted by automated gates; user-requested walkthrough improvement passed local verification; updated deployment acceptance remains outstanding. The final-3 target results below predate the optional KubeVirt API-discovery change.
Baseline evidence is in `story-1.13-baseline-evidence.json`. HEAD at the start of
this continuing implementation is `89663ee35c6fd81521526a1c23c629a8311630af`.
No commit or push of Git history is authorized.

## Direct-QEMU feasibility, 2026-11-11

All commands below ran from `/home/rspazzol/git/bootc-volume-populator`.
Each probe uses fresh randomly named resources and retains created UID snapshots
before execution. No existing request, failed output, or controller installation
was changed. The prototype injects the existing VM Python payload through a
NoCloud seed to isolate transport/security feasibility. It **does not** satisfy
the packaged-Go requirement and is not used by production admission.

- `python3 test/prototype/story113/probe.py --evidence /tmp/story113-block-probe-1`
  exited 0; created `story113-probe-217909a7`. Fresh 40Gi ontap-san Block scratch
  and 20Gi ontap-san Block output. Anonymous public pinned source. Direct QEMU,
  no VM/VMI resource. At 18:09 UTC, Image Builder and artifact verification had
  completed and the guest was writing/readback-checking the output.
- An initial Filesystem/default-credential run in
  `/tmp/story113-fs-private-probe-1`, Pod `story113-probe-f3ff8183`, failed before
  guest launch: ontap-nas rejects `fallocate` with `Operation not supported`.
  The source was public in this initial mapping-only run despite the directory
  name. Its empty output and identities are retained. This is a backend API
  limitation, not evidence that elevated privileges are needed.
- The corrected probe uses exclusive file creation, measured `statfs` available
  capacity rounded down to sectors and capped at the request, and sparse
  `truncate`. It does not promise physical reservation; runtime ENOSPC must fail.
  The command below exited 0 and created `story113-probe-26c372ad`:

  ```sh
  python3 test/prototype/story113/probe.py \
    --evidence /tmp/story113-fs-private-probe-2 \
    --image quay.io/raffaelespazzoli/bootc-volume-upload-worker@sha256:6dfe69315bcab46456a7166ea3a677a918a395bb8eeb0b59a6ec3d97e8b92fcb \
    --source quay.io/raffaelespazzoli/bootc-populator-private-story14@sha256:2e897a67e6abe2d5084e864968d174e535e487b5baa0c028795949aaa9aa8606 \
    --filesystem --credential-secret story14-default-legacy-auth
  ```

  At 18:09 UTC it had mounted selected credentials, pulled the actual private
  source and pinned builder, completed planning, and started conversion.

Both running conversion Pods were admitted under `restricted-v2`: namespace
nonroot UID, dropped ALL capabilities, no privilege escalation, RuntimeDefault
seccomp, read-only root filesystem, no Kubernetes API token, no host namespaces,
no hostPath. KVM is provided by `devices.kubevirt.io/kvm: 1`. QEMU uses user-mode
networking, a separate disposable OS overlay, and only the two requested PVCs.
Exact admitted SCC, SELinux, UID, resources, node and volume identities are in
`writer-observed.json` under each evidence directory. Final cessation and
independent full readback remain mandatory; Pod/QEMU success alone is not proof.

## Credential transport tooling

The old QEMU probe image does not contain virtiofsd (capability Pod
`story113-cap-3d86d8a7`). The cached custom virt-launcher contains it, but both its
tag and image digest were unavailable from Quay, so it was not selected for new
reproducible packaging. Read-only inspection of the public
`quay.io/kubevirt/virt-launcher:v1.6.2` resolved digest
`sha256:66f02bfd67bfdbe59ea9c0139270d9efba4e1491e1ef81bccde5bd6c7794333d`.
It contains virtiofsd 1.13.0. `test/prototype/story113/Containerfile` copies that
helper into the already pinned QEMU/guest probe. Dependency compatibility was
checked by executing the helper during build.

- `podman build --pull=missing -f test/prototype/story113/Containerfile -t quay.io/raffaelespazzoli/bootc-volume-upload-worker:story113-transport-probe .`
  exited 0; log `/tmp/story113-transport-build.log`.
- `podman push --authfile /tmp/bootc-story113-quay-auth.json --digestfile /tmp/story113-transport-digest quay.io/raffaelespazzoli/bootc-volume-upload-worker:story113-transport-probe`
  exited 0; log `/tmp/story113-transport-push.log`; result digest above.
- Anonymous `skopeo inspect --no-creds --format '{{.Digest}}'` against that
  digest-qualified image exited 0 and matched the published digest.
- Local helper startup as UID 1000 with ALL capabilities dropped and no-new-
  privileges reached its listening socket with `--sandbox none --readonly
  --cache never --inode-file-handles=never`; bounded timeout exited 124 by design.
  An earlier invocation exited 2 because this helper requires an equals sign in
  `--inode-file-handles=never`; the corrected command is the one tested.

The target helper additionally maps guest UIDs/GIDs to the outer unprivileged
identity. It exports only the selected read-only Secret directory, with caching
disabled so projected Secret updates can be observed. Namespace sandboxing is
not claimed: the helper uses the Pod's existing isolation and no extra
capabilities. Rotation, read-only negative tests and unrelated-resource denial
remain acceptance work. No credential bytes were printed or placed in images,
NoCloud seeds, result channels or output disks by the harness.

## Preparatory Go components

`internal/appliance` contains independently testable manifest-size parsing,
fresh unique guest-disk selection, and bounded subprocess/process-group
execution. No controller or worker dispatch uses this package yet.

- Initial direct `go test` invocation exited 1 because the shell selected
  Go 1.26.10 with `GOTOOLCHAIN=local`; the Makefile normally exports 1.27.3.
- Initial output-overflow test failed and caught an embedded `bytes.Buffer`
  `io.ReaderFrom` path bypassing `Write`. The wrapper now uses a named buffer.
- `GOTOOLCHAIN=go1.27.3 GOFLAGS=-p=1 GOPATH=/tmp/bootc-go GOMODCACHE=/tmp/bootc-gomod GOCACHE=/tmp/bootc-gocache go test -race -count=1 ./internal/appliance`
  exited 0 after the disk guard and process tests; log
  `/tmp/story113-go-foundation-test.log`. Coverage includes process cancellation,
  orphaned group reaping, output overflow terminating its producer, numeric
  manifest bounds, duplicate keys, duplicate serials, mounted/partition/read-only
  disks and wrong guest paths.
- `bash -n test/prototype/story113/launch-probe.sh` and
  `python3 -m py_compile test/prototype/story113/*.py` exited 0 before the current
  probes. These are syntax checks, not acceptance.

Full Go port, packaged guest/launcher, adopted new contracts, provider/chart
integration, compatibility matrix, final suites, security/failure matrix and
thorough review remain incomplete. Existing baseline success does not satisfy
these new-runtime gates.

## Implementation checkpoint — 2026-11-11 18:55 UTC

The preceding preparatory section describes an earlier checkpoint. The working
branch now includes the packaged Go guest/launcher, distinct schema-4 result and
verifier, schema-3 frozen records, new opt-in provider dispatch/rendering/cessation
and cleanup, and chart mode/profile/resources groundwork. These changes remain
uncommitted and are not final acceptance.

Both legacy-payload transport probes completed full 10 GiB conversion, independent
restricted-v2 readback and external boot/shutdown. Block evidence is
`/tmp/story113-block-probe-1`; private Filesystem evidence is
`/tmp/story113-fs-private-probe-2`. Block SHA256:
`43178ef0a572faa1339b2cef9dc832eea8293b36da5bc2beabef4775e8e9fb26`.
Filesystem SHA256:
`eb365aeea2e90e900675680f0fc47ee93c106dd662ea3dcc6ed8654c947bc009`.
The first FS consumer failed with Permission denied on 0644 disk.img. An exact-PVC
nonroot mode-only repair to 0666 passed a second independent full-disk readback
with the same checksum; fresh `boot2` reached Multi-User System. Its VM UID is
`2e95a6e3-9394-4ad6-8943-5503a80a2fb8`, VMI UID
`ca6c9179-f22d-4e0d-93a5-d25d1c343b46`; shutdown evidence confirms VMI and launcher
removed. `python3 test/prototype/story113/boot.py --evidence /tmp/story113-fs-private-probe-2 --suffix boot2`
exited 0. The original failed FS run and failed consumer diagnostics remain
retained. This is transport feasibility, not the new Go runtime's acceptance.

Go OS build source is
`quay.io/raffaelespazzoli/bootc-volume-upload-worker@sha256:51c83cacfd8c596c4c50e1dc0cbfdc03978516ecba9bdb2814d6e3bd0c0c6786`.
Its packaged guest binary SHA256 is
`80bc5055415545dcb6a80b8abd11b0714ab1fa29ccb7c139362e6a6c97320801`.
Bootstrap exact argv is `/tmp/story113-go-bootstrap-command.json`; it exited 0
and produced 10737418240 bytes with SHA256
`e63e44842dc366ad6db0c5a06056d18a870b376590f4de85f5a924e152df0456`.
`python3 hack/worker-appliance/export.py --evidence-dir /tmp/story113-go-bootstrap-1 --output bin/story113-go-appliance-1/worker.raw`
exited 0, independently verifying the reusable OS export. ContainerDisk packaging
is running. The source has evolved since this candidate binary was built; final
packaging must use the final binary hash and repeat acceptance.

The new Go verifier was built with `podman build -f build/appliance/Containerfile.verifier -t quay.io/raffaelespazzoli/bootc-volume-upload-worker:story113-verifier .`
and published with `podman push --authfile /tmp/bootc-story113-quay-auth.json --digestfile /tmp/story113-verifier-digest quay.io/raffaelespazzoli/bootc-volume-upload-worker:story113-verifier`; both exited 0.
Pinned digest: `sha256:e93aeb1aaa3b9f6e7bdfc1234ecb5c03571694346a1b8979c6f8ab6b96d6d57b`.
The auth file's contents were never printed or included in evidence.

With `GOTOOLCHAIN=go1.27.3 GOFLAGS=-p=1 GOPATH=/tmp/bootc-go GOMODCACHE=/tmp/bootc-gomod GOCACHE=/tmp/bootc-gocache`:

- `go test ./internal/provider ./internal/protocol -run 'Appliance|LegacyVMCleanup' -count=1`
  exited 0 (`/tmp/story113-appliance-lifecycle-test.log`), covering distinct result
  rejection, exact writer identity/cessation, durable handoff, retained evidence
  cleanup, frozen invocation mutation rejection, and old VM cleanup with changed
  new-admission configuration. Initial new fixture failures were caused by
  retained old scratch metadata and an aliased test identity pointer; corrected
  fixtures passed without weakening identity requirements.
- `go test ./internal/provider ./internal/state ./internal/worker ./cmd/controller`
  exited 0 (`/tmp/story113-resources-test.log`) after adding frozen resource and
  security-profile fields. Final race/static/API/kind/Helm/target gates remain.

The launcher supplies retained disk descriptors through QEMU's documented
`-add-fd`/`/dev/fdset` interface ([QEMU invocation reference](https://qemu-project.gitlab.io/qemu/system/invocation.html)), avoiding mutable request-supplied host paths. The target packaged-runtime run must verify these exact arguments with the pinned QEMU build.


## Packaged Go candidate and fault verification checkpoint

The first outer candidate publication exited 0 and anonymous digest inspection
exited 0, resolving to
`quay.io/raffaelespazzoli/bootc-volume-upload-worker@sha256:18b262bda13c1792a786a2eec8a8ec40b161b91d38ac3edc1a5159fbc5c44ea9`.
Its containerDisk lineage is `/tmp/story113-go-bootstrap-1/lineage.json`, with
containerDisk digest `sha256:0ec4560861929c1b5eb72e0f9ff8dcb91a5d3e34a5b5ed0623ea81d2072c95f2`.
The upload was slow but advancing (355 MB, 702 MB, then 1.188 GB acknowledged);
no publication retry or identity substitution was needed. Push command:
`podman push --authfile /tmp/bootc-story113-quay-auth.json --digestfile /tmp/story113-go-outer-digest quay.io/raffaelespazzoli/bootc-volume-upload-worker:story113-go-outer`.
Anonymous check: `skopeo inspect --no-creds --format '{{.Digest}}' docker://quay.io/raffaelespazzoli/bootc-volume-upload-worker@sha256:18b262bda13c1792a786a2eec8a8ec40b161b91d38ac3edc1a5159fbc5c44ea9`.

The first actual Go Block run is `/tmp/story113-go-block-probe-1`, writer
`story113-probe-aae1e753`, UID `805c4c9c-5d64-41d4-8716-d094141e0bd1`.
Creation exited 0; execution and independent readback are pending. This candidate
predates later source changes and is not final acceptance provenance.

With the Go/cache environment above, `make fmt test` exited 0
(`/tmp/story113-consolidated-test.log`), including all 129 Python tests and Go
race tests. New fault tests reject short writes, fsync errors, short/corrupted
result readback, cancelled copying, invalid GPT, symlink/preexisting filesystem
output, and verify fresh output permissions. Provider tests reject injected
lifecycle/probes and replaced configuration UID, preserve frozen admission and
legacy VM cleanup. `go test ./internal/provider ./internal/worker` exited 0
(`/tmp/story113-placement-test.log`) after using exact selected-node affinity.
The later full final gates and real-runtime failure/security matrix remain pending.

The first Go candidate failed before guest boot. Its exact retained writer and
independent verifier both terminated unsuccessfully; no result or handoff was
accepted. A local disposable reproduction exposed QEMU fdset direct-I/O flag
selection. Adding only read-write O_DIRECT was insufficient: QEMU needs a
read-only probe descriptor as well. The regression
`python3 test/prototype/story113/qemu_fdset.py --image quay.io/raffaelespazzoli/bootc-volume-upload-worker@sha256:18b262bda13c1792a786a2eec8a8ec40b161b91d38ac3edc1a5159fbc5c44ea9 --evidence /tmp/story113-fdset-regression-1`
exited 0 (nonroot, no network, dropped capabilities, disposable local file;
inner QEMU timeout 124 proves successful bounded startup).

Outer fdset candidate `sha256:0aec157c9ff16084c5b852b96995cbecd72a3a1f02a10a1aa6dc73595ab29a6d`
still failed immediately on target. Fresh diagnostic Pods with no credential
mounts isolated the second cause: `/dev/fdset` defaults to QEMU's regular-file
protocol even when its descriptor references a block device. Explicit
`file.driver=host_device` booted successfully and exited 0; explicit regular-file
mapping also booted successfully. Diagnostic manifests are
`/tmp/story113-qemu-{start,block,block-driver}-diagnostic.json` and Pods have the
same names. They use only disposable diagnostic storage; prior failed conversion
storage was not reused. The launcher now retains both access modes, reopens only
`/proc/self/fd/<retained-fd>` with SameFile verification, and selects a fixed
backend from admitted Block/Filesystem mode. These fixes still require fresh
packaged-Go conversion acceptance.

`go test -race ./internal/appliance ./internal/provider` exited 0 after the
first fdset and failed-launcher handoff changes (`/tmp/story113-fdset-race.log`).
DeadlineExceeded, OOMKilled and Error launcher outcomes reject otherwise valid
success evidence while preserving positive cessation for cleanup. This is
separate from a guest-reported failed result after normal QEMU poweroff.

Guest candidate 2 bootstrap and export both exited 0. Exact bootstrap argv is
`/tmp/story113-go-bootstrap-command-2.json`; export command was
`python3 hack/worker-appliance/export.py --evidence-dir /tmp/story113-go-bootstrap-2 --output bin/story113-go-appliance-2/worker.raw`.
Its OS source is `sha256:87f38d3228e5c6e8117dcb0716508e84c07a8af22dff7d34888c6f71bd91b5c9`,
raw bytes 10737418240, SHA256
`e389ba2fd7e1c733ad7cfa522aa050b1928479f7aee029e9d5c22334a63b31ef`.
Final packaging is deliberately deferred until runtime findings are consolidated.

## Candidate Go execution and coexistence checkpoint

Outer backend candidate `sha256:95cf27f3e87185a4b256628b006b181ca5732ad72bfe5e692a9943bf8e533b1d`
booted packaged Go successfully. Block `/tmp/story113-go-block-probe-3` and private
Filesystem `/tmp/story113-go-fs-private-probe-2` passed device guards, scratch
formatting, source/builder pulls, manifest capacity planning and image building;
artifact verification was in progress at this checkpoint. Guest bytes still use
the first candidate hash `80bc5055415545dcb6a80b8abd11b0714ab1fa29ccb7c139362e6a6c97320801`.

`rotation.py --format json --when during` with the above candidate pins and the
private source exited 0 (`/tmp/story113-json-during-1`). Exact isolated Secret UID
`fcdfc241-2b31-4040-a441-4574177b18ad` changed resourceVersion after private pull
started; actual projection of the deliberately invalid replacement was observed
without printing key bytes. The next consumer failed and independent verifier
UID `756fccfe-7314-49a0-9df2-8b509ed6a35c` returned a matching schema-4
ConversionFailed result with zero output bytes. The isolated Secret was deleted
with UID/resourceVersion preconditions after exact writer termination. The
original configured default was not modified. Other format/timing cases remain.

The candidate controller is
`quay.io/raffaelespazzoli/bootc-volume-upload-worker@sha256:2576a25cda36112fcab084c7c9543d4277f11954867d5aae7ae5444750b08bd1`.
Candidate values `/tmp/story113-candidate-1-values.json` preserve installation
identity. Helm upgrade exited 0. Fresh claims `story113-mixed-vm-1` and
`story113-mixed-appliance-1` retain distinct schema-2/schema-3 identities.
`python3 test/prototype/story113/adopt.py --claim story113-mixed-vm-1 --claim story113-mixed-appliance-1 --values /tmp/story113-candidate-1-values.json --legacy-values /tmp/bootc-story113-target-baseline/candidate-values.json --evidence /tmp/story113-mixed-1/adoption`
passed mode change, uninstall retention and reinstall frozen-identity checks;
its exact Helm commands/exits are in that directory. Subsequent successful
completion remains necessary and is not implied by this adoption result.

`python3 test/prototype/story113/isolation.py --claim story113-mixed-appliance-1 --tenant-service-account default --evidence /tmp/story113-mixed-1/isolation`
exited 0: actual restricted-v2 worker identity, exact two-PVC and selected-key
mounts, read-only config/runtime/credentials, no token, fresh FS mode 0666, and
Forbidden worker/tenant Secret metadata reads and protected-state mutation/Pod
creation attempts. Secret values were never requested by the denial probes.

A helper shutdown race was identified: virtiofsd EOF can precede QEMU Wait during
normal guest poweroff. The launcher now supervises both exits separately and
requires both zero exits within a one-second teardown rendezvous. Early helper
loss, any nonzero exit, missing peer cessation and parent cancellation/deadline
fail; both groups are reaped. `go test -race ./internal/appliance` exited 0
(`/tmp/story113-supervision-test.log`) with deterministic tests for both exit
orders and every nonzero outcome. This fix is not in the in-flight candidate
pins. Final-pin private conversion and coexistence must be repeated.

## API interruption and exact-identity recovery

The consolidated `make test fmt-check vet lint generate-check build helm-check`
checkpoint exited 0 (`/tmp/story113-prepackage-gates.log`). Packaging started with
`GOPATH=/tmp/bootc-go GOMODCACHE=/tmp/bootc-gomod GOCACHE=/tmp/bootc-gocache GOFLAGS=-p=1 python3 hack/worker-appliance/build-go.py --evidence /tmp/story113-packaged-final-1 --authfile /tmp/bootc-story113-quay-auth.json`.
All four compiles, guest build/publication and anonymous inspection exited 0;
bootstrap observation exited 1 during an etl7 API/DNS outage. Original command
exits and diagnostics are preserved in that directory. No uncertain writer was
recreated and no new clean-start gate was substituted.

After DNS/API connectivity returned, `python3 /tmp/story113-recover-bootstrap.py`
exited 0. It read and matched every retained bootstrap resource UID and immutable
input, required the exact VM-owned VMI and launcher Succeeded, and recovered the
matching structured result from the retained guest-console container. Recovery
proof is `/tmp/story113-packaged-final-1/bootstrap/recovery.json`. OS source:
`quay.io/raffaelespazzoli/bootc-volume-upload-worker@sha256:3ddaeb6e26f12c1afb59b5a33f9c2fee72cd476b22dab9620f9a484312978530`;
raw bytes 10737418240; SHA256
`d3618ad43e1ba1493563474de34fa3fc29be2e12cab1c40f462c62d16e7d6b5d`.
All four binaries were recompiled from current sources and exactly reproduced
`binary-sha256.json`; commands/exits are in `resumed-recompile.json`. Export and
publication continue from the same recovered raw output with a separate
`resumed-commands.json`, never erasing the initial failed command.

The retained standalone Block candidate writer was Succeeded; private FS writer
was Failed from the known old helper teardown race. Fresh independent readers
were started only after exact terminal identity and competing-writer checks.
The legacy VM from the coexistence run completed under appliance mode: verified
10 GiB SHA256 `633cf9ae3fa1d7dfd8c1e88ab9cdb41cda100029dc850d7ce2c8fd62a8d527e3`,
original PV UID `893b041b-bc88-4414-ac6c-cd6809b5815f`, all cleanup complete.
The old appliance candidate conservatively failed ConversionFailed with its
prime retained and no durable successful result. Therefore the earlier adoption
identity gate passed, but complete mixed-runtime acceptance requires a fresh
repeat using the corrected final outer pin.

The resumed API-stream export command
`python3 hack/worker-appliance/export.py --evidence-dir /tmp/story113-packaged-final-1/bootstrap --output bin/story113-65643d02/worker.raw`
exited 1 at its 1500-second stream deadline. The partial local file is not
publication input. Bounded diagnostics found the read-only remote exporter
blocked in `pipe_write` and the API connection making slow progress. The waiting
local publication orchestrator was stopped before publication to prevent a tag
race; its identity and stop evidence remain in `resumed-orchestrator-stop.json`.

The authorized fallback uses the same verified reusable OS PVC read-only in a
restricted-v2, nonroot, tokenless Pod, with no builder daemon. Its immutable
request includes the exact OS source, byte count and SHA256; it checks all raw
bytes before pushing a deterministic OCI containerDisk. A selected-key registry
credential is ephemeral to that Pod. Terminal Pod and Secret deletion use UID
and resourceVersion preconditions and confirm absence. Anonymous inspection,
full pull, compressed/config/manifest/diffID hashes and raw tar-entry hash must
pass before outer assembly. No user output is publication input.
`python3 -m unittest discover -s test/prototype -p test_appliance_oci_pack.py`
exited 0 (four tests). Packager build and push exited 0, pin
`quay.io/raffaelespazzoli/bootc-volume-upload-worker@sha256:2aeea21185e66b06a8483971db707212f2a1e9b7753a0001f5d1012cd87c7e4f`.
The active fallback command is
`python3 hack/worker-appliance/publish-retained.py --bootstrap /tmp/story113-packaged-final-1/bootstrap --evidence /tmp/story113-packaged-final-1/cluster-package --authfile /tmp/bootc-story113-quay-auth.json --tool-image quay.io/raffaelespazzoli/bootc-volume-upload-worker@sha256:2aeea21185e66b06a8483971db707212f2a1e9b7753a0001f5d1012cd87c7e4f`.
Its command journal and sanitized resource identities remain in that evidence
directory; publication and final acceptance are not yet claimed.

The standalone candidate Block consumer reached `multi-user.target`; a serial
kernel message split the friendly target text, so the new harness now accepts
the literal target name too. Read-only recovery
`python3 /tmp/story113-recover-block-consumer.py` exited 0, and the exact consumer
VMI and launcher were removed after shutdown. The private Filesystem candidate
also booted its fresh Go-created mode-0666 file without repair and shut down;
that candidate's known launcher failure still prevents treating it as complete
runtime acceptance. These observations remain candidate evidence, not final pins.

Candidate consumer command exits were subsequently collected: standalone private
Filesystem `boot.py` exited 0; legacy coexistence `story14/consumer.py` exited 0;
the original Block observer exited 1 (missed interleaved target text), with its
separate exact-identity recovery exiting 0. The fallback additions also passed
`python3 -m unittest discover -s test/prototype -p 'test_*.py'` (133 tests, exit 0,
`/tmp/story113-post-fallback-python.log`).

Host anonymous transfer remained slow, so outer composition moved to a separate
restricted, nonroot, tokenless Pod with **no PVC mounts**. It anonymously fetches
the immutable containerDisk and QEMU base, checks manifest/blob/diffID hashes,
checks the exact raw hash, and composes only the required mode-0444 raw path plus
the final launcher and pinned helper. Base layers are reused. The attempted
cross-layer hardlink optimization failed the tiny local OCI unpack experiment,
so the disk is repacked in-cluster instead of relying on unsupported permissions
semantics. The composed OCI image is anonymously fetched again into a fresh
local directory inside the Pod, with disk and executable hashes rechecked.

`podman build -f build/appliance/Containerfile.composer -t quay.io/raffaelespazzoli/bootc-volume-upload-worker:story113-oci-composer .`
exited 0. The initial composer push was rejected by automatic approval review
for insufficiently specific publication authorization; no bypass was attempted.
The parent established the approved plan's explicit reusable-tooling Quay
publication authorization and received approval for the same scoped push.
`python3 -m unittest discover -s test/prototype -p 'test_appliance_oci*.py'`
exited 0 (seven tests), including raw mismatch publication refusal, exact layer
and binary hashes, permissions, and anonymous corrupted-blob rejection.


## Host-sleep continuation, 2026-11-12

User confirmed renewed etl7/Quay access and explicitly resumed this work.
Read-only API observation succeeded: composer `story113-os-compose-65643d02`
retains created UID `2f4adca0-a979-491c-9a3d-6715d0661765` and is Succeeded.
Local observer last saved Running; no final lineage or composition credential
cleanup record exists yet. Recover and validate these before finalization; do
not recreate the composer or infer acceptance from its phase alone. Baseline
HEAD remains `89663ee35c6fd81521526a1c23c629a8311630af`. Existing edits are
this authorized implementation; no commit has been created.

## Retained composition recovery and final pins — 2026-11-12

`python3 /tmp/story113-recover-composition.py` exited 0 from the repository root.
It matched the exact retained composer UID, immutable configuration and complete
Pod spec (allowing only the scheduler-assigned nodeName), restricted-v2 admission,
zero container exit and bounded result identities/hashes. Anonymous host digest
inspection matched the composed outer image. It then deleted only the matching
terminal Pod and selected publication Secret with UID/resourceVersion
preconditions and confirmed both absent. The first read-only validation attempt
rejected scheduler-added nodeName before mutation; the corrected comparison
preserves all other spec checks. Recovery commands and observed terminal evidence
are under `/tmp/story113-packaged-final-1/cluster-composition/`.

`python3 hack/worker-appliance/finalize-composed.py --evidence /tmp/story113-packaged-final-1 --authfile /tmp/bootc-story113-quay-auth.json`
exited 0. Every build, push and anonymous inspection command exited 0, recorded
in `cluster-final-commands.json`; original failed/export journals remain intact.
Final provenance is `/tmp/story113-packaged-final-1/lineage.json`:

- Outer: `quay.io/raffaelespazzoli/bootc-volume-upload-worker@sha256:aaf9c5d4a286a2a277865040b0e025faa7a2a11394ca1e134fa640422b839922`.
- Controller: `quay.io/raffaelespazzoli/bootc-volume-upload-worker@sha256:2e8b45ff7f452c89e7e395800e0ab80d3f20f9825869d36a36e0cc575f242fa4`.
- Verifier: `quay.io/raffaelespazzoli/bootc-volume-upload-worker@sha256:e93aeb1aaa3b9f6e7bdfc1234ecb5c03571694346a1b8979c6f8ab6b96d6d57b`.
- Guest binary SHA256: `ab3911b914fffb820e1994e7b46d89c688f1bd480bb47128d18eb991faa75f96`.

The source/binary checks reproduced the retained compile hashes. Publication
proves reusable tooling provenance, not final conversion acceptance.

With `GOTOOLCHAIN=go1.27.3 GOFLAGS=-p=1 GOPATH=/tmp/bootc-go GOMODCACHE=/tmp/bootc-gomod GOCACHE=/tmp/bootc-gocache`,
`timeout 1800 make test fmt-check vet lint generate-check build helm-check`
exited 0 (`/tmp/story113-resumed-local-gates.log`) and
`timeout 1200 ./hack/kind/build-images.sh` exited 0
(`/tmp/story113-resumed-fixture-images.log`). Earlier host-interrupted final
suite logs have no confirmed completion and are not counted as passing gates.
The fresh target matrix, rotation cases and kind deployment suites are running;
their outcomes and review remain completion gates.

`python3 /tmp/story113-narrow-profile.py` exited 0 and retained the exact Pod and
termination evidence in `/tmp/story113-final-narrow-profile`. With the final
outer image, restricted-v2, assigned UID 1001350000, RuntimeDefault seccomp,
dropped ALL capabilities and no PVC/Secret/token mounts, withholding the KVM
resource left `/dev/kvm` absent and QEMU exited 1 on KVM initialization.
The same profile with virtiofsd `--sandbox namespace` exited 1 on unshare
(`Function not implemented`). Thus KVM allocation and `--sandbox none` are
measured requirements of this target profile; no additional Pod privilege was
introduced. The helper's sandbox-none attack surface remains documented.

`python3 test/prototype/story113/isolation.py --claim story113-final-1112-block-immediate --tenant-service-account default --evidence /tmp/story113-final-isolation`
exited 0. It matched the exact running final-pin provider writer and its two
owned PVCs/selected credential key; confirmed nonroot restricted-v2, dropped
capabilities, read-only runtime/config/credentials and no API token; and observed
actual Forbidden worker/tenant Secret metadata reads and protected-state mutation,
plus denied tenant Pod creation. It never requested Secret values.

The repository now carries `test/prototype/story113/profile.py` to reproduce the
narrower-profile check with explicit final image, node and fresh evidence path.
Its command in `/tmp/story113-resumed-completed-commands.json` exited 0 against
`/tmp/story113-final-profile-reproducible`. Python syntax and whitespace checks
also exited 0. This test-only addition does not change packaged source hashes;
the production source hash was rechecked against final lineage and matched.

Final-pin helper interruption during source pull and the 60-second launcher
deadline each ended in exact terminal writers and independent failed readers.
The 2Gi-scratch case also failed safely before planning/build/output, with a
matching schema-4 `ConversionFailed`, converter exit 1 and zero output bytes.
Its numeric measurements show 2,066,915,328 peak-used bytes of 2,078,277,632 usable
scratch bytes (about 99.45%), without sampling errors. This is measured runtime
exhaustion evidence; it does not invent a controller-known scratch minimum or
reinterpret the generic category as an exact ENOSPC diagnosis. Exact commands,
exit-zero acceptance checks and timestamps are in
`/tmp/story113-final-failures-journal.json`; resources and readback evidence stay
under `/tmp/story113-final-failure-{helper,deadline,scratch}`.

The final-pin JSON during-use rotation test exited 0, observed the changed key
projection and required a matching failed independent result before removing
only its isolated UID-matched Secret. Evidence is
`/tmp/story113-final-rotation-json-during`; the broader rotation command journal
is `/tmp/story113-final-extra-rotations-journal.json`. Other positive/rotation,
storage matrix, coexistence and interruption gates remain in progress here.

## Shutdown failure found by fresh final-pin acceptance

The first final-pin provider matrix exited 2: Block conversion completed build,
artifact verification, flush and guest readback, but the launcher exited 1 during
shutdown. The provider conservatively failed `ConversionFailed`, retained failed
output and accepted no handoff. JSON/legacy before-use standalone runs showed the
same launcher failure despite independently valid output. Their old observer could
return zero because it checked only disk readback; that observer gap is now fixed
and covered by `test_appliance_probe_acceptance.py`. Revalidating the JSON evidence
with corrected `wait_verify.py` exited 1. Original successful-reader records stay
retained, but those before-use cases are not passing runtime acceptance.

No success rule has been relaxed. Isolated no-PVC short-boot experiments measured
natural helper exit 0 before QEMU exit 0 by 0.324 seconds (2Gi guest) and 0.455
seconds (8Gi). A fresh 2Gi dirty-scratch diagnostic measured a 0.942-second gap,
close to the current one-second supervisor rendezvous. Go Wait/reap timing still
requires direct diagnosis before choosing a correction. Diagnostic-only launcher
telemetry now reports numeric exit codes, bounded Wait/reap booleans, cancellation
and elapsed milliseconds; it never reports command arguments or raw errors.

Automatic approval review initially rejected publication of that diagnostic
launcher tag for insufficiently specific export authorization. The parent
inspected the two-file build context (pinned base plus Go launcher only), presented
the plan/user's reusable-tooling Quay authorization, and obtained approval for the
same scoped publication. Its push exited 0; image
`quay.io/raffaelespazzoli/bootc-volume-upload-worker@sha256:c041e11142ec55bcd936f21d054cb1726c177cfcd98c3148d19c471352d33d69`.
The current diagnostic init-copies this binary into a fresh isolated probe solely
to identify shutdown behavior; it is explicitly excluded from packaged production
acceptance. No user output or credentials were publication input.

`timeout 7200 make test-api test-integration test-credentials helm-test` exited 0
(`/tmp/story113-resumed-kind-gates.log`), covering the actual Helm lifecycle.
These passing regression gates precede the shutdown correction and do not waive
rerunning affected/final gates after that correction and review.

The instrumented Go supervisor identified the failure precisely: helper Wait
returned zero at 218,959ms, then QEMU Wait returned process exit zero at 220,445ms
but reported cancellation from the expired one-second rendezvous. ErrWaitDelay
was false and process-group reaping succeeded. The corrected zero-exit rendezvous
is five seconds; nonzero exits still fail immediately, both zero exits remain
required, missing peers fail boundedly, and the request deadline always wins.
A delayed real-subprocess regression and deadline-precedence test were added.

A fresh corrected diagnostic (`/tmp/story113-go-supervision-fixed`) exited 0:
helper zero at 211,791ms, QEMU zero at 213,424ms, no Wait error/delay/cancellation,
successful reaping and `guest-stopped`. This deliberately undersized output case
also preserved the guest's capacity rejection. The diagnostic image was published
by the parent after scoped review using the existing authorization. Temporary
numeric instrumentation was removed from production after causality was
established; exact instrumented sources remain under
`/tmp/story113-fixed-launcher/source`. This avoids treating diagnostic init-copy
execution as packaged production acceptance.

The full original-pin failure driver finished with exit 0 for helper loss,
deadline, measured scratch exhaustion, interruption during output write and
interruption during output readback. Each independent reader rejected success.
These remain original-pin evidence and do not replace final-2 acceptance.

`GOTOOLCHAIN=go1.27.3 GOFLAGS=-p=1 GOPATH=/tmp/bootc-go GOMODCACHE=/tmp/bootc-gomod GOCACHE=/tmp/bootc-gocache timeout 1800 make test fmt-check vet lint generate-check build helm-check`
exited 0 after the supervisor fix, corrected acceptance harness and cluster
publication refinement: 140 Python tests, Go race tests and all listed checks
(`/tmp/story113-fixed-complete-prepackage-gates.log`). Source and binary provenance
require fresh packaging: even the host-only Go-package change alters the compiled
guest hash, so no unchanged-guest assumption was used. Final-2 packaging is now
running with the new explicit `--cluster-publication` option; it validates normal
or recovered bootstrap identity, preserves existing host-export behavior, and
requires full anonymous input/output verification in the composer before final
lineage. Final target matrices, reviews and all post-review gates remain open.

### Result-publication shutdown correction (2026-11-12)

A fault-device regression proved that result `Sync` failure, corrupt readback,
or short readback can leave an independently readable, otherwise valid success
slot. `verify.ApplianceOutput` accepted that slot with a valid GPT disk while
`persistResult` correctly returned an error. The previous unconditional
`ExecStopPost` poweroff could then hide the guest error behind a clean QEMU exit.
The proof command (exit 0) was
`GOTOOLCHAIN=go1.27.3 GOFLAGS=-p=1 GOPATH=/tmp/bootc-go GOMODCACHE=/tmp/bootc-gomod GOCACHE=/tmp/bootc-gocache go test ./internal/appliance -run TestPublicationFailureRetainsVerifiableSuccessProof -v`;
its temporary test and output are retained at
`/tmp/story113-publication-proof_test.go` and `/tmp/story113-publication-proof.log`.

The corrected contract separates committed success (worker exit 0), committed
conversion failure (exit 2), and every uncommitted/runtime failure (exit 1).
Only the first two authorize `ExecStartPost` poweroff, with `SuccessExitStatus=2`.
Uncommitted failure keeps the guest running until the launcher's enforced
execution deadline fails the writer, preventing handoff even when valid success
bytes remain. No log output authorizes completion. Permanent regression tests
exercise remaining valid bytes, commit classification, and binary exit mapping.
`GOTOOLCHAIN=go1.27.3 GOFLAGS=-p=1 GOPATH=/tmp/bootc-go GOMODCACHE=/tmp/bootc-gomod GOCACHE=/tmp/bootc-gocache go test -race ./internal/appliance ./cmd/appliance-worker ./internal/verify ./internal/provider`
passed exit 0 (`/tmp/story113-guest-commit-fix-tests.log`). Local user systemd
verification was unavailable (`systemctl --user is-system-running`, exit 1,
no user bus); this is not live guest transition evidence.

Final-2 packaging is an obsolete candidate after this correction. Its composer
Pod `story113-os-compose-91f542f2` (UID
`b185b23d-22cb-4dcb-80fa-f0d0615cb8f9`) failed exit 1; root's full packaging command
also exited 1. Exact terminal Pod and temporary registry Secret were removed
with UID/resourceVersion preconditions and confirmed absent, recorded in
`/tmp/story113-packaged-final-2/cluster-composition/auth-cleanup.json` and
`commands.json`. No final lineage was accepted. The former harness deleted the
Pod before capturing logs, so the cause cannot be established. Composition now
retains bounded, allowlisted stage/error-class diagnostics before cleanup;
registry output and credential contents are excluded.

The complete corrected local command
`GOTOOLCHAIN=go1.27.3 GOFLAGS=-p=1 GOPATH=/tmp/bootc-go GOMODCACHE=/tmp/bootc-gomod GOCACHE=/tmp/bootc-gocache timeout 1800 make test fmt-check vet lint generate-check build helm-check`
passed exit 0 in `/tmp/story113-commit-fix-final-local-gates.log` (141 Python
checks, all Go race tests, formatting/static/generation/build/Helm rendering).
Its preceding run `/tmp/story113-commit-fix-complete-local-gates.log` exited 2 at
import grouping in two new tests; formatting was corrected before the complete
rerun. No production behavior was changed to satisfy that formatting gate.

Read-only inspection of the pinned guest base with a network-disabled container
found no old conversion service or configured failure-poweroff action in its
`/etc/systemd/system` inventory (`/tmp/story113-base-unit-inventory.log`, exit 0).
The guest Containerfile disables cloud-init-local, cloud-init-main, cloud-config,
and cloud-final, and enables only the packaged conversion service. This static
inventory does not replace the planned wrong-runtime live failure probe.

The corrected-source fixture rebuild
`GOTOOLCHAIN=go1.27.3 GOFLAGS=-p=1 GOPATH=/tmp/bootc-go GOMODCACHE=/tmp/bootc-gomod GOCACHE=/tmp/bootc-gocache timeout 1200 ./hack/kind/build-images.sh`
completed exit 0 (`/tmp/story113-fixed-fixture-images.log`). It writes its own
`/tmp/bootc-fixture-tracer/bin`, not the frozen appliance packaging binaries.
`timeout 7200 make test-api test-integration test-credentials helm-test` completed
exit 0 (`/tmp/story113-fixed-kind-gates.log`), including all credential rows and
canary checks, Helm upgrade/uninstall retention/reinstall, and successful retained
output reader. This suite started before the guest-publication exit-class fix;
that fix does not change the controller or fixture runtime. The complete local
race/static/build suite above covers the corrected guest source. These kind tests
remain simulated orchestration evidence, not target conversion evidence.

### Fresh corrected artifact and acceptance run (final-3)

Parent executed the scoped publication command
`GOPATH=/tmp/bootc-go GOMODCACHE=/tmp/bootc-gomod GOCACHE=/tmp/bootc-gocache GOFLAGS=-p=1 python3 hack/worker-appliance/build-go.py --evidence /tmp/story113-packaged-final-3 --authfile /tmp/bootc-story113-quay-auth.json --cluster-publication`
and confirmed exit 0 (`/tmp/story113-packaged-final-3.log`). This is reusable
worker tooling, never tenant output. Full lineage is
`/tmp/story113-packaged-final-3/lineage.json`: outer image
`quay.io/raffaelespazzoli/bootc-volume-upload-worker@sha256:b4e145e17419db776468faa42bdba76555433d5523563d30d5e1514ce7b644ea`,
controller digest `07ab6df3fca929bf743316f1d0a5a64e0076e9df95bcdc45ff026c2e83810239`,
guest runtime SHA-256
`3cf2fca9a62f91e98bb9d401edca16fdc7691f96a0069acb8bf37104fc7677f6`.
Fresh anonymous input and outer verification passed, including the 10 GiB raw
hash `ce8f3c86ac31bdddd71d9570c51752c68e57aceb4a518a545bd444d2e97754fb` and launcher/helper
hashes. Temporary packager/composer writers and publication credentials were
removed with identity preconditions. Final-2's composition failure did not recur;
its cause remains unknown.

Fresh acceptance uses `/tmp/story113-final3-values.json` and prefix
`story113-final3-1112`. An initial values-generation typo prevented that file
from being created, so the initial matrix command exited 2 before any matrix
resource mutation; `/tmp/story113-final3-matrix-input-error.log` preserves it.
The corrected matrix and isolated probes run only against final-3 pins. Their
completion is not implied by this packaging checkpoint.

`profile.py` passed exit 0 (`/tmp/story113-final3-profile-command.json` records
the exact command): removed KVM is rejected and the helper namespace sandbox
fails under the narrowed outer profile. The live running-writer isolation audit
passed exit 0 (`/tmp/story113-final3-isolation-command.json`, evidence
`/tmp/story113-final3-isolation-running`), proving exact disks/credential key,
restricted-v2/nonroot/no token, and actual scoped API denials. An earlier audit
query ran before request admission and exited 1; it made no mutations and is
retained in `/tmp/story113-final3-isolation.log`.

The wrong-runtime-hash negative probe failed as intended: exact writer
`story113-probe-f424a18f` exited 1 after precisely 90 seconds, matching its launcher
deadline. It emitted guest-start but neither guest-stopped nor a conversion-device
stage. Independent verification rejected output. The assertion passed exit 0;
`/tmp/story113-final3-failure-uncommitted-guest/guest-shutdown-boundary.json` records
that live evidence. This demonstrates the conditional-poweroff boundary without
exposing unfiltered guest console output or using logs as completion authority.

Final-3 isolated failure suite completed exit 0 with all six scenarios:
helper loss, 60-second deadline, uncommitted guest failure at 90 seconds, 2 GiB
scratch exhaustion, output-write interruption, and output-readback interruption.
`/tmp/story113-final3-failures-journal.json` records every exact create/observe
command and exit; `/tmp/story113-final3-failures.py` is the sequential driver.
Each exact terminal writer was observed before a read-only independent verifier
rejected completion. Scratch failure retained a matching failed schema-4 result
with zero bytes; its writer exited normally because publication committed.
The uncommitted guest case instead failed the launcher at its deadline.

The first two provider rows passed end to end against final-3: Block immediate
and Filesystem immediate. Both passed independent persisted verification,
expected-PV handoff, external VM boot to multi-user target, consumer cessation,
and placement/resource audit. Evidence resides in
`/tmp/story113-final3-matrix/block-immediate` and `filesystem-immediate`.
Block guest runtime was 874.45 seconds; Filesystem guest runtime was 1008.05
seconds. Both launcher Pods exited 0 after output readback. Their external
consumers were `story14-consumer-934002a8` and `story14-consumer-40b3d30a`.
The full matrix remains pending until its WFFC and rejection rows complete.

Both JSON credential-rotation cases completed exit 0, recorded in
`/tmp/story113-final3-extra-rotations-journal.json`: rotation before use produced
a verified 10 GiB output with a successful writer; rotation during use observed
the changed projection and rejected the failed conversion independently.
Legacy-format cases remain in progress at this checkpoint.

The final-3 rotation driver subsequently completed exit 0 with all four rows:
JSON and legacy formats, each before use and during use. Both before-use rows
have a successful writer and independently verified 10 GiB output; both during-use
rows observed the changed projection and produced independently rejected failed
results. Exact commands and exits are in
`/tmp/story113-final3-extra-rotations-journal.json`; owned rotation Secrets were
cleaned by the harness. No old final-1 failed-writer readback is counted here.
Read-only adoption prechecks also confirmed retained schema-2 success
`story113-mixed-vm-1`, retained schema-3 failure `story113-mixed-appliance-1`, and
fresh schema-3 success `story113-final3-1112-block-immediate`; actual adoption
mutations remain deferred until the matrix releases exclusive Helm ownership.

The complete fresh final-3 matrix command
`BOOTC_STORY113_VALUES=/tmp/story113-final3-values.json BOOTC_STORY113_PREFIX=story113-final3-1112 BOOTC_STORY113_EVIDENCE=/tmp/story113-final3-matrix timeout 36000 make test-story113`
completed exit 0 (`/tmp/story113-final3-matrix.log`). Its `result.json` records
four real packaged-Go positive rows (Block/Filesystem, immediate/WFFC), two
negative rows (undersized output and disabled admission), and verified raw sizes
`[10737418240, 10737418240, 14487126016, 14487126016]`. All positive rows include
external consumer boot and cessation plus placement/resource audits. The WFFC
consumers were `story14-consumer-f3738da4` and `story14-consumer-12a9ca44`.
The larger source proves image-specific planning, rather than a fixed raw size.
The capacity negative published a committed failure and was independently rejected;
disabled admission created no worker. Final candidate Helm values were restored
and saved as `restored-candidate-values.json` before releasing exclusive ownership
of the `story14` release to the separate mixed-runtime adoption test.

For Filesystem WFFC, the controller removed its verifier before the harness's next
terminal snapshot. The retained verifier snapshot is therefore Running; terminal
success is recorded in durable controller evidence, including verifier UID
`89f4cc8a-3309-44fa-bf07-29e14d8a5616`, explicit converter/verifier exit codes 0,
matching runtime/invocation, verified 14,487,126,016 bytes and checksum. Current
PVC Bound/succeeded and external consumer boot were additionally observed.
Verifier disappearance alone is not counted as proof.

Parent's complete diff audit requested correction of a stale two-line `Guest`
doc comment that still described unconditional shutdown. The comment now states
that only committed outcomes authorize systemd poweroff and publication failure
leaves the guest running until the launcher deadline. Line count is unchanged.
Rebuilding all four packaged binaries with the exact original flags
(`GOTOOLCHAIN=go1.27.3 CGO_ENABLED=0 GOFLAGS=-p=1 GOPATH=/tmp/bootc-go GOMODCACHE=/tmp/bootc-gomod GOCACHE=/tmp/bootc-gocache`,
`go build -trimpath -ldflags=-buildid= -o /tmp/story113-comment-check/<name> ./cmd/<name>`)
completed exit 0; appliance-worker, appliance-launcher, verifier and controller
are each byte-for-byte identical to the final-3 hashes. Exact commands/hash
comparisons are `/tmp/story113-comment-check/results.json`.
The comment changes source SHA to
`3b8a4ba4f50f3ce629654784e1df1b882d640682115420b3730eadbb10c7db53`;
`/tmp/story113-comment-check/provenance.json` records its relationship to the
packaged source hash. No deployed binary changed and completed behavioral gates
were not rerun for this documentation-only correction.

### Completed mixed-runtime lifecycle acceptance

`python3 /tmp/story113-final3-coexistence.py` completed exit 0. Its exact commands,
exit codes and timing are in `/tmp/story113-final3-coexistence/commands.json`, with
mode-change/uninstall/reinstall commands in `adoption/commands.json`.
Both active schema-2 legacy VM and schema-3 appliance attempts retained their
frozen request/runtime/worker identities across mode change and uninstall/reinstall,
alongside retained completed and failed records. All recorded temporary resources
survived uninstall with matching UIDs. Reinstall adopted the existing attempts.

The adopted legacy request `story113-final3-mixed-vm` then passed independent
verification and exact original PVC/PV UID handoff. Its external consumer
`story14-consumer-2a6fab9e` reached multi-user target and passed UID-checked
cessation. The adopted appliance `story113-final3-mixed-pod` likewise completed:
writer UID `6fa00fe1-5541-4ef9-9a9f-c5cd4f5e8007` exited 0 after full readback;
verifier exited 0 with matching schema-4 success, 10,737,418,240 bytes and checksum
`9352c9061d8f8a7abfb94f54194e575631a1121f5259df0e592a534d9a0877a4`.
Its independent verifier ran from 16:14:12Z to 16:19:05Z. External consumer
`story14-consumer-d8dd6f59` reached multi-user target and passed cessation.
The driver result records both active runtime versions, retained failed/completed
states, and both handoff/boot successes. Final Helm restore and mode-specific
leader wait passed. A fresh `helm --kube-context etl7 get values story14 --namespace
bootc-volume-upload -o json` (exit 0) exactly matched saved final-3 candidate values;
`final-values-observed.json` and `final-values-check.json` retain the comparison.

Implementation acceptance is complete. Parent-owned formal thorough review,
walkthrough/final workflow records remain separate gates; this checkpoint does
not mark the story done or authorize any Git commit/push.


### Sanitized durable acceptance index and review fixes

[The repository acceptance index](story-1.13-acceptance-index.json) retains final-3
pins, compiled hashes, exact suite commands/exits, all matrix row identities and
results, rotation/failure outcomes, and coexistence/restore proof. It contains no
credential values, raw disk bytes or large logs. Its boundaries distinguish
protected completion evidence from console observations and identify the one
verifier snapshot collected before cleanup completed. Full raw observations remain
in the referenced temporary evidence directories, but their essential conclusions
are now retained in the repository.

Post-acceptance review changed packaging tooling only: builds now write the original
source fingerprint and intended Linux/amd64 compilation target before compilation,
verify binary target metadata, and require resumed finalization to match that
original fingerprint plus this build's bootstrap/publication/composition identities.
Missing original provenance fails closed; historical final-3 evidence is not
backfilled to claim the new checks ran. Offline regression tests cover changed or
missing provenance, cross-build lineage mismatches, and inherited host target
settings. Provider additions are regression tests only, for failed stop-intent
persistence and schema-based resolver policy across admission-mode changes.
Final-3 remains the measured target artifact; these later tooling fixes have not
been republished or represented as new live-target evidence. Parent runs the full
post-review verification and owns story/plan/status synchronization.

### Post-review full verification

The complete local command `GOTOOLCHAIN=go1.27.3 GOFLAGS=-p=1 GOPATH=/tmp/bootc-go GOMODCACHE=/tmp/bootc-gomod GOCACHE=/tmp/bootc-gocache timeout 1800 make test fmt-check vet lint generate-check build helm-check` passed exit 0 after all review fixes (144 Python tests and all Go race/static/generation/build/Helm render checks). The initial fixture rebuild exited 1 before building because sandbox access prohibited chmod in Podman runtime storage. The same authorized rebuild with host access passed exit 0, followed by `GOTOOLCHAIN=go1.27.3 GOFLAGS=-p=1 GOPATH=/tmp/bootc-go GOMODCACHE=/tmp/bootc-gomod GOCACHE=/tmp/bootc-gocache timeout 7200 make test-api test-integration test-credentials helm-test`, exit 0, including actual Helm upgrade/uninstall retention/reinstall. Exact command ordering and logs are retained in `/tmp/story113-post-review-gates.json` and the durable acceptance index. This resolves the sandbox prerequisite failure; it is not omitted from the evidence.

A fresh post-review etl7 matrix uses prefix `story113-review-1112`, evidence `/tmp/story113-post-review-matrix`, and the unchanged final-3 image pins. All four retained runtime binaries were rechecked against the final-3 binary hashes. The target matrix and subsequent retained-runtime run remain pending at this checkpoint.

The post-review matrix was interrupted by infrastructure connectivity: the command exited 2 after a bounded `oc get pvc` API timeout during Block WFFC observation. Both Immediate rows already passed full handoff/consumer/audit gates. Direct queries to both VPN DNS servers (10.9.48.31 and10.9.48.32) timed out; Quay resolves normally and the VPN/link/route remain active. A host-network check fails identically, ruling out the sandbox. No worker was restarted/deleted and no prior failed command is overwritten. Restore connectivity, inspect exact identities, and resume the unfinished acceptance work from `/tmp/story113-post-review-matrix`. This final gate remains incomplete; the story is not built.


After the user reconnected the VPN, etl7 `/readyz` returned `ok`. Identity-checked recovery preserved the original Block WFFC request UID `b330f96f-df48-48c9-8941-230bf07b1f0a` and worker UID `4594bccc-3448-4022-bbc1-b536c7e12e6f`. Protected completion recorded independent verification, 14,487,126,016 bytes, explicit converter/verifier exit 0, expected PV/claim identity and completed cleanup. Its external consumer `story14-consumer-144af98d` reached multi-user target and passed cessation verification; recovery driver and consumer command both exited 0. The final worker/verifier diagnostic snapshots and guest measurements had already been cleaned during the outage, so this recovered row is **not** represented as passing ordinary `audit.py`. The durable acceptance index preserves this limitation. Remaining rows and one separate Block WFFC diagnostic case use fresh names; the passed Immediate rows and completed original Block WFFC conversion are preserved.


### Second connection recovery, 2026-11-13

The resumed observer exited 1 on DNS failure while capturing Filesystem WFFC diagnostics (`/tmp/story113-resume-post-review-matrix.log`); negatives, supplementary diagnostics and coexistence had not started. On user-requested resume, etl7 `/readyz` returned `ok` and HEAD still matched the baseline. The exact retained Filesystem request `0194dc30-e5d4-4249-815a-189b32b5edc6` completed successfully: worker `6997036b-dad4-42a0-b482-ed56016b3ee2`, verifier `53a19d94-1a60-4431-96d6-7180363421bf`, both recorded exits 0, verified 14,487,126,016 bytes, SHA-256 `7ff26fd00c0465e06ed0fb84a5684205a4be7473638e6ef48575bf0e8e84e458`. The protected result was observed at 2026-11-12T18:23:33Z. Automatic cleanup removed final snapshots before reconnection; the original row is not represented as passing ordinary audit. Its consumer check and fresh diagnostic coverage are being completed without recreating the original request or overwriting either failed observer run.

Retained Filesystem consumer recovery completed exit 0: `story14-consumer-39c33ce6` reached multi-user target and passed exact-identity cessation verification. Its original output is preserved. Fresh Block and Filesystem WFFC diagnostic cases run concurrently under unchanged candidate Helm values; no admission mutation occurs until both complete.

Fresh concurrent Filesystem diagnostics failed closed at builder preparation/pull, before planning, with `ConversionFailed`; the sanitized subprocess contract does not expose the underlying dependency cause. Evidence remains at `/tmp/story113-post-review-final-resumption/filesystem-wffc`. Concurrent Block diagnostics passed builder pull and reached build-started. Then etl7 authentication expired: `oc --context etl7 whoami` and authenticated API reads returned Unauthorized. The parallel observer driver exited 1; a replacement Filesystem PVC could not be created. No further test resources are created until login is restored. The story remains blocked, with all prior passes and original output disks preserved.

Authentication was restored by the user; `oc --context etl7 whoami` exited 0. Diagnostic Block request `d24a692c-d054-4dce-a27d-c682614ecbcc` completed independent verification during the interruption, but cleanup removed final diagnostic snapshots. Its retained output passed external consumer `story14-consumer-a428d5d4` boot and exact cessation, recovery exit 0. The diagnostic gap remains explicit. Fresh diagnostic attempts use Block request `653be627-8216-4e7a-bd43-a0c5e47e18a4` and Filesystem request `1ff988c0-7296-4c48-9564-d6b58383fe57`; prior requests and failed observer logs are preserved.


### Host reboot and evidence retention correction

After the next reconnect on 2026-11-13, authentication worked and Git HEAD remained unchanged, but host uptime and missing `/tmp/story113*` paths showed that the reboot cleared temporary evidence and resumption scripts. Historical raw logs referenced above are therefore no longer available locally. The command outcomes, pins and identities already copied to `story-1.13-acceptance-index.json` survive in the uncommitted workspace; no lost snapshots are reconstructed or claimed observed. Both latest diagnostic guests had reached artifact verification before interruption. Their terminal cluster states are being inspected. All new sanitized evidence is retained in the workspace rather than only `/tmp`.


### Persistent post-review matrix completed

`python3 docs/story-1.13-resume-evidence/complete-matrix.py` completed exit 0 after the initial import-name collision was corrected. Both fresh diag4 WFFC rows passed the unchanged full `audit.py`, including terminal writer evidence, independent verification of 14,487,126,016 bytes, bounded complete guest measurements, placement agreement and external consumer boot/cessation. The small-output case passed committed prebuild `InsufficientCapacity` rejection; disabled admission passed `UnsupportedConfiguration` without worker authority. Both candidate restoration outcomes passed. Exact identities, commands and results are retained in `story-1.13-resume-evidence/` and the main acceptance index; bulky sanitized snapshots remain in persistent `bin/story113-resume/`.

The two earlier post-review Immediate cases were not rerun. Their exact protected results and PVC/PV claim identities were rechecked live, and their previously observed consumer/audit exit-0 outcomes are explicitly distinguished from the historical raw logs lost on reboot. Together these cover all four storage/binding positives and both negatives after review fixes. Previous interruptions and the one safe builder-pull failure remain recorded rather than reclassified as passes. Fresh post-review retained-runtime acceptance is the remaining live gate.


### Final completion, 2026-11-13

The persistent matrix and coexistence wrappers both exited 0. Fresh retained-runtime acceptance passed mode change, uninstall retention and reinstall adoption for active schema-2 VM and schema-3 appliance attempts, alongside retained failed/completed records. Both adopted requests completed independent verification and exact PVC/PV handoff. External consumers `story14-consumer-9af95c2d` (legacy) and `story14-consumer-db5db3f1` (appliance) reached multi-user target and passed exact-identity cessation. The legacy guest booted slowly but within its original bounded test; it was not restarted. Final Helm values match the saved candidate exactly, with an appliance-mode leader confirmed.

`story-1.13-resume-evidence/coexistence-final-evidence.json` retains the identities, results, adoption commands and shutdown proofs; `wrapper-exits.json` preserves terminal successes and initial orchestration failures. The main acceptance index consolidates these results with final local/API/kind/credentials/Helm passes, prior measured rotations/failure/isolation proofs, and all interruptions. All four retained runtime binaries were rehashed after reboot and still matched the measured final-3 artifacts. No product behavior changed during resumption; no additional images were published.

Thorough review completed all four lenses: seven findings fixed, eleven rejected with recorded evidence/scope reasons, and one medium unverified directory-entry crash-durability question deferred. The unknown safe builder-pull failure remains disclosed; subsequent identical-pin diagnostic runs passed. Generalized retry/abandonment cleanup remains outside this story. Evidence supports the tested etl7 restricted profile and documented storage/firmware boundaries, not universal platform support.

Story 1.13 is built, not accepted/done. Source, tests and records remain **uncommitted; awaiting user review and commit**. HEAD is unchanged at `89663ee35c6fd81521526a1c23c629a8311630af`; no Git commit or push was performed.


### Walkthrough improvement, 2026-11-14

User requested skipping VM/VMI volume-use checks when their CRDs are absent. Appliance exclusivity now checks live discovery without caching absence, skips absent VMI resources, and retains Pod checks. Discovery/list failures and an incompatible-only served VMI version fail closed. Legacy VM lifecycle behavior is unchanged. All 15 new regression cases and the full local test/static/generation/build/Helm-render command passed exit 0; existing published final-3 controller pins do not contain this source improvement. KVM device provisioning is still required externally, and full operator-free target acceptance remains unproven.
