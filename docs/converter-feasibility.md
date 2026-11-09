# Converter feasibility experiment

**Latest strategy result (2026-11-08): the Fedora VM worker successfully converted and independently verified persistent raw output.** See [VM-worker results and design](vm-worker-feasibility.md) and [live evidence](vm-worker-evidence.json). The pod-worker results below are retained as history; the user authorized a VM isolation boundary after their SELinux failure.

Story 1.2 is an isolated experiment, not a supported converter or controller adapter.
The earlier pod prototype uses the approved rootless nested-Podman profile and Fedora44
bootc. Both rebuilt images are published and anonymous digest checks passed.

Latest pod-worker etl7 run (2026-11-08, after login refresh):

| Stage | Result |
| --- | --- |
| Approved rootless admission and ontap-san mounts | Passed; scratch40Gi/output20Gi bound |
| Rootless Podman startup and Fedora44 pull to scratch | Passed |
| Image Builder setup | Failed: SELinux relabel of cache to root_t denied |
| Raw conversion, independent remount, interruption/recovery | Unpassed; not reached |

The failing command was `chcon system_u:object_r:root_t:s0 /scratch/cache/osbuild`.
Worker phase Failed, exit1, structured stage converting. This is beyond the old clone
failure: Podman staging now works, but the pinned builder's setup does not work under
the approved profile. No security broadening or upstream-check bypass was attempted.
Local/prototype/API/kind checks passed; the separate Helm lifecycle test still timed out.
Historic attempts below are preserved. No VM is created or booted by this harness.

## Selected environment and images

The approved context is `etl7`; controller/worker namespace is `bootc-volume-upload`,
and tenant namespace is `bootc-volume-upload-test`. The controller/worker namespace
must already exist with an OpenShift MCS allocation before rendering. The harness reads
that allocation without changing namespace policy; it can create a missing tenant namespace. It creates unique, independent
Filesystem/RWO `ontap-san` claims: scratch 40Gi and output 20Gi. These are experimental
allocations, not a capacity policy. Worker requests 2 CPU / 8Gi, limits 4 CPU / 16Gi.
The output is a standalone experiment claim, not a library-managed prime.

Pinned build inputs (source resolved 2026-11-08; worker base 2026-11-07):

- Source: `quay.io/fedora/fedora-bootc@sha256:06f956b9fe717679760a9fbcd669fc0f9b3f7731244a5734db7970fafa3f681d` (Fedora 44 index digest; build selects amd64, version `44.20261108.0`).
- Worker base: `ghcr.io/osbuild/image-builder@sha256:df3f4e525945c868d8014b859cd4f1d2efd8d749e40d8e3b9b9e6a05ca3b95b0` (upstream v87.0.0 tag).

Saved Containerfiles perform no mutable package installs. Every built image is published
only below `quay.io/raffaelespazzoli/`; the cluster registry is not used. Never include
credentials in Containerfiles, build arguments, evidence, source image or worker output.
Build from the repository root:

```bash
podman build --platform linux/amd64 -f test/images/bootc/Containerfile -t quay.io/raffaelespazzoli/bootc-volume-upload-test:story-1.2-fedora44 .
podman build --platform linux/amd64 -f hack/prototype/Containerfile -t quay.io/raffaelespazzoli/bootc-volume-upload-worker:story-1.2-rootless hack/prototype
podman push --digestfile /tmp/bootc-source.digest quay.io/raffaelespazzoli/bootc-volume-upload-test:story-1.2-fedora44
podman push --digestfile /tmp/bootc-worker.digest quay.io/raffaelespazzoli/bootc-volume-upload-worker:story-1.2-rootless
```

The user must make newly created Quay repositories public. Check anonymous access before
running the worker; never compensate by injecting registry credentials. A manifest
inspection proves manifest access; a full anonymous copy proves layer access:

```bash
skopeo copy --src-no-creds docker://quay.io/raffaelespazzoli/bootc-volume-upload-test@sha256:REPLACE dir:/tmp/bootc-public-source-check
skopeo copy --src-no-creds docker://quay.io/raffaelespazzoli/bootc-volume-upload-worker@sha256:REPLACE dir:/tmp/bootc-public-worker-check
```

## Invocation and safety contract

Requires Python 3.11+ with PyYAML 6.0.3 (`hack/prototype/requirements.txt`), kubectl and skopeo. Fill the published digests explicitly.
Use a fresh UUID and fresh evidence directory for every attempt:

```bash
SOURCE=quay.io/raffaelespazzoli/bootc-volume-upload-test@sha256:REPLACE
WORKER=quay.io/raffaelespazzoli/bootc-volume-upload-worker@sha256:REPLACE
RUN_ID=$(python3 -c 'import uuid; print(uuid.uuid4())')
EVIDENCE=/tmp/bootc-converter-$RUN_ID
ARGS=(--context etl7 --source "$SOURCE" --worker "$WORKER" --run-id "$RUN_ID" --evidence "$EVIDENCE" --timeout 1800)
python3 hack/prototype/harness.py render "${ARGS[@]}"
hack/prototype/converter-preflight.sh "${ARGS[@]}"
hack/prototype/run-converter.sh "${ARGS[@]}"
hack/prototype/verify-output.sh "${ARGS[@]}"
```

Review `submitted.json` before execution. Preflight records actual OpenShift and
Virtualization 4.22 z-streams, node versions/architecture and storage-class properties.
Each run uses create-only names; collisions fail rather than adopt or overwrite resources.
`inventory.json` binds created resources to their actual UIDs. Preserve it with the
submitted and admitted pods, events, bounded logs and preflight results. No cleanup runs
automatically, including on timeout or API error; storage remains available for diagnosis.
Do not publish raw evidence without reviewing it for identifying details or unexpected
admission-injected sensitive data. This public-image experiment supplies no registry
credentials and does not read Secrets or kubeconfig contents into evidence.

The approved converter profile runs UID/GID/fsGroup 1000 in a pod user namespace
(`hostUsers: false`), with only SETUID/SETGID added after dropALL. Mapping-helper
file capabilities require `allowPrivilegeEscalation: true`; no privileged container,
SYS_ADMIN, host namespace, host path or host device is allowed. The root filesystem
is read-only. The approved exceptions also include Unconfined seccomp, Unmasked proc,
and `container_engine_t` with the namespace's exact MCS label. No further broadening
is automatic. The worker image creates UID1000 and subordinate IDs 1–999 and
1001–65535, entirely within the pod's 65536-ID mapping; existing newuidmap/newgidmap
binaries receive only their respective SETUID/SETGID file capability at build time.

Each attempt creates separate converter and verifier SCC/ServiceAccount/Role/RoleBinding
sets. Every Role permits only `use` of its named SCC, bound only to its own service
account. Neither account has API access or a mounted token. Verification retains
UID1000 and a pod user namespace for file ownership, but uses RuntimeDefault,
`container_t` with the same namespace MCS, default proc, dropALL and no privilege
escalation. It mounts only the output read-only. Inventory checks cover both SCCs and
both RBAC sets as well as claims and the converter; resource replacement or changed
policy fails closed. All resources are retained for review.

| Mount | Source | Access and purpose |
| --- | --- | --- |
| `/scratch` | request scratch PVC | read/write; image storage, home, cache and runtime |
| `/tmp` | same request scratch PVC | read/write; builder temporary work (upstream requires `/tmp`) |
| `/var/tmp` | same request scratch PVC | read/write; container-storage temporary files |
| `/output` | separate request output PVC | read/write only during conversion; read-only during remount check |

No other volumes/devices or nested builder pods are requested. Server-side dry run checks
admitted security/storage/invocation before creating a worker; the final admitted pod
records the SCC and actual security contexts. Both dry-run and actual admission must
match the requested SCC, identity, namespace MCS, effective container security and invocation.
If the approved profile fails, capture the concrete reason. Root, capabilities or broader permissions require individual
justification and user approval before another profile is implemented. Forbidden access
fails the feasibility gate and requires reopening AD-6, never an automatic escalation.

Worker-local staging uses Podman with VFS storage under `/scratch/storage` and an empty
auth file. Engine state, graphroot, runroot, cache, HOME, TMPDIR and image-copy paths
all use scratch; `CONTAINERS_GRAPHROOT` and `CONTAINERS_RUNROOT` prevent the builder's
resolver from selecting read-only system paths. Nested containers disable cgroups and
networking. Rootless Podman is checked before staging. The builder is invoked directly,
without bypassing its container setup or root checks:


```bash
podman pull --authfile /scratch/anonymous.json "$SOURCE_IMAGE"
image-builder build --cache /scratch/cache/osbuild --rpmmd-cache /scratch/cache/rpmmd --bootc-ref "$SOURCE_IMAGE" --bootc-default-fs ext4 --output-dir /output/attempt raw
```

The pinned unified CLI calls `setup.EnsureEnvironment` before building; that setup
includes relabeling, mounts and device setup whose feasibility is not established by
the Podman smoke test. No speculative unshare wrapper or host-root workaround is used.
This candidate invocation follows upstream documented storage and CLI contracts; only
actual worker logs establish how far the pinned binary executes. `--bootc-default-fs`
sets a missing filesystem default; it is not a Kubernetes volume-mode selector. The
verifier discovers exactly one `.raw` beneath `/output/attempt`; its actual relative path
is recorded, not guessed. It rejects nonregular/symlink, short or unaligned output,
invalid GPT/header/table checksums, absent partitions, out-of-bounds partitions and
missing backup GPT signature. It records full-file SHA-256 and length with source digest
and run ID, flushes storage, and requires exact equality after independent read-only
remount. The backup GPT check is signature-only; partition type and backup-table consistency are not validated. These checks provide an integrity probe only; they do not prove a valid OS,
filesystem contents, bootability or direct Block-PVC support. Successful worker exit and
a valid bounded termination result are both required before the independent verifier.

## Interruption and reset

`activeDeadlineSeconds` bounds target work; observation has an additional 60-second
margin. On timeout or API uncertainty no output is accepted and no resource is deleted.
The harness has **no in-place reset operation**. Once the recorded writer has failed,
run the following check with the same invocation/evidence:

```bash
python3 hack/prototype/harness.py reset-check "${ARGS[@]}"
```

It validates recorded UIDs and claim specs, rejects successful/uncertain requests and
checks every pod mounting either claim for active/terminating users. A permitted retry
gets a new UUID and fresh scratch/output claims; retained partial output cannot mix with
that attempt. Existing data is not deleted. An administrator may later reclaim only the
recorded experiment resources after reviewing evidence and rechecking UIDs and users;
this harness never removes finalizers or PVs. Actual interrupted-stage behavior and
storage remount must still be measured before Story 1.4 adopts a reset contract.

## Verification evidence

- `./test/prototype/converter-harness.sh`: ten offline safety tests pass (2026-11-07).
  Covers missing/unsafe inputs, forbidden profiles, bounded timeout, partial output,
  UID/spec guards and new-claim isolation; this is not target feasibility evidence.
- `python3 -m py_compile hack/prototype/harness.py hack/prototype/verify-disk.py`: passed.
- `bash -n hack/prototype/converter-entrypoint.sh hack/prototype/run-converter.sh hack/prototype/converter-preflight.sh hack/prototype/verify-output.sh`: passed.
- `GOPATH=/tmp/bootc-go GOMODCACHE=/tmp/bootc-gomod GOCACHE=/tmp/bootc-gocache timeout 300 make fmt-check vet lint generate-check build test helm-check`: exit 0 during implementation, 2026-11-07.
- `timeout 900 make --keep-going test-api test-integration helm-test`: exit 2 during implementation. API checks passed; integration request `fixture-e2899583e8a9-output` and Helm request `fixture-51dbaf2e93e8-output` exceeded the existing phase wait. Diagnostics retained separately at `/tmp/bootc-story12-integration-e2899583e8a9-diagnostics` and `/tmp/bootc-story12-helm-51dbaf2e93e8-diagnostics`. The first request later advanced to in-progress without intervention; no final-suite pass is claimed. No resources were deleted.
- Public source metadata reports amd64, CentOS Stream 10, compose `CentOS-Stream-10-20261106.0`, `containers.bootc=1`, `ostree.bootable=1`, upstream revision `a531bcca95ca33d9e0f9db0626f4db45baf75602`.
- Build/publication and actual target results are recorded below as operations finish.
- Final repository/API/kind/Helm suites are tracked in the story plan by the build owner.

## Primary references

- [Pinned v87.0.0 README and CLI prerequisites](https://github.com/osbuild/image-builder/blob/v87.0.0/README.md).
- [Pinned upstream runtime Containerfile](https://github.com/osbuild/image-builder/blob/v87.0.0/Containerfile).
- [Upstream CLI usage and worker-local source storage](https://osbuild.org/docs/developer-guide/projects/image-builder/usage/).

## Image build observations (2026-11-07)

The source Containerfile build command above exited 0, producing local image ID
`6ce549c7e2377a75ae0e510ad60913d42631c916b80b1f84c088785188f1279c`.
A token-free, network-disabled local nonroot check used:

```bash
podman run --rm --network none --user 65532 --entrypoint /bin/sh quay.io/raffaelespazzoli/bootc-volume-upload-test:story-1.2-fedora44 -c 'cat /etc/os-release; bootc container lint'
```

It confirmed CentOS Stream 10 (Coughlan), then exited 1 with `Linting: Permission denied
(os error 13)`. This is not a successful source lint result or target security test.
No root/capability exception was applied to make the check pass.

Source publication completed with exit 0; immutable published reference:
`quay.io/raffaelespazzoli/bootc-volume-upload-test@sha256:b9ec4e975001325e551a242fcf631668bca67e9f5de2c12c2e7bbb0ad0a0b153`.
After the user made the repository public, the following exited 0 and reported the
same digest and `amd64`:

```bash
skopeo inspect --no-creds --format '{{.Digest}} {{.Architecture}}' docker://quay.io/raffaelespazzoli/bootc-volume-upload-test@sha256:b9ec4e975001325e551a242fcf631668bca67e9f5de2c12c2e7bbb0ad0a0b153
```

This proves anonymous manifest/config access, not a full uncached layer pull.

The pinned builder base pull exited 0. A local nonroot, network-disabled inspection
confirmed Image Builder **87.0.0**, commit `0dae1c434328181a4383c0830c9b77fb92f40e88`,
osbuild **194**, Python **3.14.8**, Podman availability and the CLI flags used by the
worker. Explicit `--cache` and `--rpmmd-cache` keep both caches on scratch; the observed
CLI default cache location otherwise pointed under `/output`. The first worker build
with repository-root context exited 125 because `.dockerignore` excluded the copied
scripts. The documented dedicated `hack/prototype` context fixed that without changing
ignore rules; the build exited 0 with local image ID
`a52edb891ce1bfed09d18b755fea50d8aa0673469134cc5093e0923afdd206e6`.

An additional anonymous source digest pull used an explicit empty `{"auths":{}}`
auth file and exited 0:

```bash
podman pull --authfile /tmp/bootc-prototype-anonymous.json quay.io/raffaelespazzoli/bootc-volume-upload-test@sha256:b9ec4e975001325e551a242fcf631668bca67e9f5de2c12c2e7bbb0ad0a0b153
```

The local layer cache was already populated by the build, so this verifies an anonymous
digest pull with cache reuse; it does not claim a full fresh layer transfer. The real
worker is configured to stage the same digest with its own empty auth file.

Worker publication completed with exit 0; immutable published reference:
`quay.io/raffaelespazzoli/bootc-volume-upload-worker@sha256:96ee2625a5283c739e1e7d3d5395c1c8de1d548ae10d146bdd39e06b52ee457c`.
After the user made the repository public, both commands exited 0 (inspection reported
that digest and amd64; pull returned the expected local image ID):

```bash
skopeo inspect --no-creds --format '{{.Digest}} {{.Architecture}}' docker://quay.io/raffaelespazzoli/bootc-volume-upload-worker@sha256:96ee2625a5283c739e1e7d3d5395c1c8de1d548ae10d146bdd39e06b52ee457c
podman pull --authfile /tmp/bootc-prototype-anonymous.json quay.io/raffaelespazzoli/bootc-volume-upload-worker@sha256:96ee2625a5283c739e1e7d3d5395c1c8de1d548ae10d146bdd39e06b52ee457c
```

The worker pull also reused local layers. Both published images are accessible anonymously;
a full uncached local download was deliberately avoided.


## Actual target result (2026-11-07)

The restricted experiment ran from **13:24:22.205142 UTC** to **13:26:06.675477 UTC**.
The harness exited **1**. The container started and finished at **13:25:58 UTC** with
exit **125**. Image Builder reported version 87.0.0 and osbuild 194, then the Podman
version/startup probe failed:

```text
cannot clone: Operation not permitted
Error: cannot re-exec process
```

This happened before `podman pull` or `image-builder build`. The failure does not identify
which kernel/seccomp/user-namespace check denied cloning, and does not establish that
root alone or any particular capability would suffice. No security exception was used.
The structured failure was `outcome=failed`, `stage=pulling`, `category=ConversionFailed`.

Actual platform: OpenShift **4.22.8**, OpenShift Virtualization operator **4.22.9**, amd64.
Both new ontap-san claims bound successfully (40Gi scratch, 20Gi output, Filesystem/RWO).
Actual admitted SCC was **restricted-v2**, container UID and fsGroup **1001350000**,
SELinux level **s0:c37,c9**, RuntimeDefault seccomp, drop ALL capabilities, no privilege
escalation, nonprivileged, read-only root filesystem and no service-account token mount.
Only the two specified PVCs were mounted; no host namespaces, host paths or block devices
were requested or admitted.

The exact invocation, UTC timestamps, recorded object UIDs, admitted security/storage
fields and sanitized logs are retained in
[converter-feasibility-evidence.json](converter-feasibility-evidence.json).
The fuller local evidence directory is
`/tmp/bootc-converter-1183b264-374a-429f-ba9c-e3777696e774`; it includes submitted/dry-run/
admitted manifests, events, inventory, logs, preflight and timestamped commands.
Unnecessary node names and addresses are omitted from the repository evidence.

The following resources remain in `bootc-volume-upload`, deliberately retained for review:

| Kind | Name |
| --- | --- |
| ServiceAccount | `converter-1183b264` |
| Pod (Failed) | `converter-1183b264` |
| Scratch PVC (40Gi, Bound) | `converter-1183b264-scratch` |
| Output PVC (20Gi, Bound) | `converter-1183b264-output` |

The requested `bootc-volume-upload-test` namespace was also created and remains empty.
No experiment resource, unrelated storage, PV or finalizer was deleted.

At **13:26:56.046551–13:27:02.292541 UTC**, `verify` exited **1** and rejected the failed
worker before creating a remount verifier. At **13:27:02.293249–13:27:08.544274 UTC**,
`reset-check` exited **0**, confirming matching resource identities, terminal failure and
no active pod using either claim. It performed no deletion or reset; it permits only
fresh claims for a future authorized attempt. This is a read-only safety observation,
not proof of interrupted-conversion recovery or a successful retry.

The security/conversion gate and the required kind/Helm final-suite gate remain unpassed.
Story 1.4 must not adopt this experiment as a supported output/reset contract. The user subsequently approved the exact UID-0-only diagnostic proposal described below,
with all other restrictions preserved, to test the rootful Podman path. Upstream documents root requirements for many
builds, but its privileged example is forbidden here and is not a proposed workaround.
Root-only may still fail at namespaces, mounts, ownership operations or devices; this
experiment has not established a sufficient allowed profile. Any exception requires
individual approval. Forbidden requirements would fail the gate and reopen AD-6.


## Approved root-only diagnostic: blocked before execution

On 2026-11-07 the user explicitly approved the exact proposal in
`/tmp/bootc-story12-root-only-proposal/README.md`: a fresh `converter-root-ad7a2cf6`
service account, UID-0-only SCC, SCC-use ClusterRole plus namespace RoleBinding only to
that service account, and fresh `converter-root-ad7a2cf6-scratch` (40Gi) and
`converter-root-ad7a2cf6-output` (20Gi) claims in `bootc-volume-upload`.
Drop ALL capabilities, RuntimeDefault seccomp, no privilege escalation, read-only rootfs,
no API token, no host access and the two-PVC mount boundary remain unchanged. No other
security exception was approved. The ordinary prototype harness still rejects root;
a separate explicitly approved diagnostic runner uses the inspectable proposal.

The continuation attempted `python3 /tmp/bootc-story12-root-only-run.py` at
**15:28:26.179823 UTC** and ended at **15:28:26.618676 UTC**, exit **1**. The first
read-only existence check could not resolve the target cluster API DNS name. A host-side
`kubectl --context etl7 --request-timeout=15s get namespace bootc-volume-upload -o name`
check also exited **1** with the same DNS failure; `getent hosts` exited **2**. No network
settings were changed, and no IP address, alternate cluster or TLS bypass was substituted.

**No new SCC, RBAC binding, service account, PVC or pod was created.** Server-side dry run
and the root-only worker were not reached, so this is an infrastructure blocker rather
than a root-only converter result. There are no newly created object UIDs to record.
The earlier restricted experiment's retained resources were not changed; their current
state could not be refreshed through the unavailable API.

Exact commands/times/exits and the authorization scope are recorded in
[converter-feasibility-evidence.json](converter-feasibility-evidence.json); fuller local
records are in `/tmp/bootc-converter-root-ad7a2cf6-evidence`. Resume the same approved
create-only proposal after target DNS/connectivity is restored, rechecking absence of
all proposed resources and validating server-side admission before pod creation.
Root-only feasibility, raw output, remount verification and interruption/recovery remain
unpassed. Root alone is not claimed sufficient, and no further security broadening or
deletion is authorized by this diagnostic.


## Approved root-only retry after VPN restoration

After the user restored VPN access and requested retry, target connectivity passed.
The same approved root-only proposal ran at **15:48:33.452487–15:49:32.568481 UTC**,
2026-11-07. All proposed names were verified absent before create-only operations.
Server-side dry run was validated before pod creation; actual admission used
`converter-root-ad7a2cf6`, UID **0**, fsGroup **1001350000**, SELinux **s0:c37,c9**,
RuntimeDefault, drop ALL, no escalation, nonprivileged/read-only rootfs, no token and
only the two new PVCs. Exact commands and created object UIDs are recorded in the evidence JSON.

The container exited **125** at **15:49:24 UTC**; the runner exited **1**:

```text
Error: creating runtime temporary files directory: mkdir /run/libpod: read-only file system
```

The earlier clone error was not observed in this first UID-0 attempt because execution
stopped at an earlier runtime-directory check. That absence did **not** establish that
UID 0 bypassed the clone path; the next attempt below disproved that inference. This is a runtime-directory
configuration failure under the preserved read-only root filesystem, not proof that
writable rootfs or additional capabilities are required. Source staging and conversion
were not reached. The failed pod, service account, SCC, narrowly scoped ClusterRole and
RoleBinding, and both new claims remain retained. No security expansion or deletion
was performed. Full local evidence: `/tmp/bootc-converter-root-ad7a2cf6-evidence-20261107T154833Z`.

The next action was to configure Podman's temporary state on the existing
scratch PVC, rebuild the pinned worker, and retry with fresh isolated storage while
preserving the exact approved root-only security profile. The normal harness continues
to reject root. This is configuration remediation, not another security exception.


## Scratch runtime-path fix and second UID-0 result

The pinned worker's packaged `/usr/share/containers/containers.conf` identified
`engine.tmp_dir` default `/run/libpod` and `engine.image_copy_tmp_dir` default `/var/tmp`.
Its CLI also exposes `--tmpdir`. The reproducible fix adds
`hack/prototype/containers.conf`, copies it into the worker, and selects it with
`CONTAINERS_CONF=/usr/local/etc/bootc-prototype/containers.conf`:

```toml
[engine]
tmp_dir = "/scratch/run/libpod"
image_copy_tmp_dir = "/tmp"
```

Both locations are already on the scratch PVC. No mount or security permission was
added. Fresh claims and Never restart prevent reuse of persisted libpod temporary state.
A targeted TOML test checks both paths stay within scratch mounts and outside output;
the prototype suite passed **12 tests**, exit **0**, and worker shell syntax passed.
The normal harness still rejects root, including container-level nonroot overrides.

Build and publication both exited **0**, with exact timestamps in the evidence JSON:

```bash
podman build --platform linux/amd64 -f hack/prototype/Containerfile -t quay.io/raffaelespazzoli/bootc-volume-upload-worker:story-1.2-scratch-runtime hack/prototype
podman push --digestfile /tmp/bootc-worker-scratch-runtime.digest quay.io/raffaelespazzoli/bootc-volume-upload-worker:story-1.2-scratch-runtime
```

New immutable worker:
`quay.io/raffaelespazzoli/bootc-volume-upload-worker@sha256:e5620a2a9d4388b9391119acc0c8a7c4fe81288ae705dd40f68fca024c147444`.
Anonymous digest inspection and an empty-auth-file pull both exited **0**. The pull
reused existing local layers; it is not claimed as a full uncached transfer.

The retry ran **15:53:36.787754–15:54:25.041029 UTC** on 2026-11-07, using fresh run ID
`9a40fb31-d3b1-4c48-b88d-45d53e5ebf44`, pod `converter-root-runtime-9a40fb31`, and fresh
40Gi scratch / 20Gi output claims with that prefix. Existing SCC, service account and
SCC-use RBAC were reused only after checking their recorded UIDs and exact restrictions.
Server-side dry run was validated before pod creation. Actual admission retained UID 0,
SCC `converter-root-ad7a2cf6`, RuntimeDefault, drop ALL, no escalation, no token,
read-only rootfs, assigned SELinux/fsGroup, and only the two intended PVCs.

The `/run/libpod` error disappeared, but the container exited **125** at **15:54:15 UTC**;
the runner exited **1**:

```text
cannot clone: Operation not permitted
Error: cannot re-exec process
```

Therefore **UID 0 alone does not resolve the clone/re-exec denial for this worker under
the retained restrictions**. The earlier UID-0 runtime-directory failure did not prove
that cloning would succeed. No trace identifying the exact denied syscall or minimum
additional permission has been collected, so no capability or seccomp exception is
claimed sufficient. No such exception was attempted.

Source staging and Image Builder conversion remain unreached; persistent raw output,
independent remount and interrupted-conversion recovery remain unpassed. All three
failed experiment pods and their claims remain retained; the approved root-only SCC,
service account and narrowly scoped SCC-use binding also remain. No storage, PV,
finalizer or prior evidence was deleted. Full latest evidence is
`/tmp/bootc-converter-root-runtime-evidence-20261107T155336Z`; sanitized profile, commands,
UIDs, publication and log evidence are in the repository evidence JSON. Existing final
kind/Helm suite failures remain recorded; they were not broadly rerun during this
blocked security experiment. No release-support or Story 1.4 output/reset contract is
established, and further security broadening requires separate review and approval.


## Image-volume and directory-source verification — 2026-11-08

A live probe on etl7 succeeded: `bootc-volume-upload-test/image-volume-probe-4056fa07`
mounted the existing public bootc test image by digest using `volumes[].image`, then
read `/source/usr/lib/os-release` and confirmed `/source/usr/bin/bootc` exists.
Python statvfs confirmed read-only storage. The pod ran nonroot (UID 1001360000)
under restricted-v2 with drop ALL, no privilege escalation, read-only rootfs and no
API token. No Podman command or conversion was invoked. Exit 0, phase Succeeded;
execution 2026-11-08 11:55:58–11:55:59 UTC. The one completed probe pod is retained;
no PVC, SCC or RBAC was added or changed. This proves the image-volume path on the
scheduled etl7 node, not every-node or private-image credential behavior.

Cluster nodes report Kubernetes v1.35.6 and CRI-O 1.35.5. `kubectl explain
pod.spec.volumes.image` exposes the API. FeatureGate status lists ImageVolume in
older release entries but not the 4.22.8 entry; the live runtime test, rather than
inferring support from that omission, is the decisive evidence.

The same probe captured the actual Image Builder 87.0.0 build help and version.
No directory/rootfs source option exists in that supported CLI. Inspection of
pinned v87.0.0 command registration and bootc resolution confirms the path
`--bootc-ref` -> `ResolveBootcInfo` -> `runContainer` -> `NewContainer`, which calls
Podman run and mount. The legacy `--rootfs` option and `--bootc-default-fs` choose
filesystem type, not a source directory. `--bootc-pull-container` is still a
container-reference option, not a filesystem source. There is no verified
command that substitutes `/source` for the bootc container reference.

Therefore Kubernetes-side image acquisition works, but adopting it for conversion
requires a converter input-path change or a different supported converter. No
architecture change has been made and Story 1.2 conversion remains blocked.

Manifest, security/outcome fields, actual CLI help and pinned source references:
[image-volume-probe-evidence.json](image-volume-probe-evidence.json). Full temporary
logs and admitted pod: `/tmp/image-volume-probe-4056fa07`.


## Rootless nested Podman smoke test — 2026-11-08

The user approved the proposed nested-container security exceptions. On etl7 in
bootc-volume-upload-test, the RuntimeDefault test still failed at `podman version`
with `cannot clone: Operation not permitted`. Changing only seccomp to Unconfined
allowed Podman 5.8.9 to start and report rootless=true. That attempt then hit a
read-only `/var/tmp` staging path. Repeating the same security profile with the
existing scratch emptyDir also mounted at `/var/tmp` and TMPDIR=/tmp succeeded:
Podman pulled the pinned Alpine image, ran its shell, printed NESTED_PODMAN_OK,
and the outer pod terminated Succeeded/exit 0.

The successful outer pod uses hostUsers:false, UID1000, a dedicated SCC requiring
pod-level user namespaces, drop ALL plus SETUID/SETGID, allowPrivilegeEscalation:true
for mapping helpers, SELinux container_engine_t with the namespace MCS label,
procMount:Unmasked, seccomp Unconfined, and read-only rootfs. It has no API token,
privileged mode, SYS_ADMIN, host namespace, hostPath, or host device. The inner
container's UID0 is inside nested user namespaces; the outer process is nonroot.
The initial admission request needed the namespace's existing MCS level explicitly
specified; no namespace label or SELinux enforcement was changed.

This is a successful nested-Podman proof, not conversion validation. It used the
upstream Quay Podman image, VFS on emptyDir, a tiny Alpine source, --network=none,
and --cgroups=disabled. It did not run the converter worker or Image Builder, use
ontap-san PVCs, or establish a minimal production security profile. Unconfined
removes seccomp filtering; a narrower working profile has not been derived.
Story 1.2 conversion remains unvalidated. No new image was built or pushed.
The pods and dedicated SCC/SA/Role/RoleBinding are retained for inspection.

Exact manifests, admitted security profiles, timestamps, image digests, exit states
and logs: [rootless-podman-probe-evidence.json](rootless-podman-probe-evidence.json).
Temporary full evidence: `/tmp/bootc-rootless-probe`.


## Rootless/Fedora refactor publication and checks — 2026-11-08

The current test source is Fedora44, verified by /usr/lib/os-release with bootc present.
The rootless worker retains Image Builder87.0.0/osbuild194 and has UID1000, subordinate
ID ranges and SETUID/SETGID file capabilities on the mapping helpers. No mutable package
installation was used. Published immutable references:

- Source: `quay.io/raffaelespazzoli/bootc-volume-upload-test@sha256:2e897a67e6abe2d5084e864968d174e535e487b5baa0c028795949aaa9aa8606`.
- Worker: `quay.io/raffaelespazzoli/bootc-volume-upload-worker@sha256:08ef57275250a6840757a8bacdf9b81ac7419db2816f1618297e5535517147be`.

Both builds/pushes and anonymous inspections/cache-reusing pulls passed. The prototype
suite passed17 tests; formatting/vet/lint/generation/build/race-unit/Helm-render checks
passed. API and kind integration passed. The complete cluster group exited2 because
Helm lifecycle timed out on fixture-e84892a1c577-output. Diagnostics are preserved at
`/tmp/bootc-rootless-refactor/helm-failure-diagnostics`; no failure was waived.

Quick review found one resumed-admission verification gap, which was patched and
regression tested. It also recorded the still-unmet real-conversion gates. The first
live refactor invocation failed authentication on the initial read-only namespace GET;
no new SCC, RBAC, pod or PVC was created. That is not converter failure evidence.
Full publication commands/logs, checks and exact target command/times are in
[rootless-refactor-evidence.json](rootless-refactor-evidence.json).


## Login-restored live result — 2026-11-08

User refreshed login; namespace GET passed. Fresh run
`453e6a52-00f8-48c5-ac1c-f2eb2fd33e92` created its scoped security resources and two
ontap-san claims. Pod `bootc-volume-upload/converter-453e6a52` ran on
`dl380g9-8.etl7.ocp.rht-labs.com`, 12:44:43–12:56:52UTC (12m9s). Submitted, dry-run
and actual security checks passed. Podman initialized rootlessly and completed the
anonymous Fedora44 pull into VFS scratch storage. During staging, scratch usage was
observed at4.4GiB of40GiB; this is not a final sizing bound or performance SLO.

Image Builder then failed at its first container setup relabel:

```text
chcon: failed to change context of '/scratch/cache/osbuild' to 'system_u:object_r:root_t:s0': Permission denied
error: entrypoint setup failed: error running chcon system_u:object_r:root_t:s0 /scratch/cache/osbuild: exit status 1
```

Container exit1; termination result failed/stage converting/ConversionFailed. Harness
run exit1. Verify exit1 correctly refused the failed worker, so no independent verifier
pod was launched. Read-only reset-check exit0 confirmed a stopped failed writer and
required fresh claims for any retry; it did not delete/reset storage. This is not an
intentional interruption or successful recovery test. No raw output was accepted.

Failed pod, both PVCs and both converter/verifier SCC/SA/Role/RoleBinding sets remain
retained. No permissions were broadened and ImageBuilder checks were not bypassed.
Rootless staging on this target is now proven, while ImageBuilder feasibility under
the approved profile remains blocked and its conversion direction requires review.
Exact commands/times/UIDs/admitted profile/claims/logs are in the `loginRestoredRun`
section of [rootless-refactor-evidence.json](rootless-refactor-evidence.json).
