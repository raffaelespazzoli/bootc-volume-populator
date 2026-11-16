# Pod appliance contracts v3

Status: implementation contract, updated 2026-11-12. Final-3 packaged-Go target
acceptance passed on etl7 for the measured Block/Filesystem immediate/WFFC profiles,
including verified handoff, external boot, failure/rotation and coexistence checks.
See `docs/story-1.13-acceptance-index.json` and `docs/story-1.13-evidence.md`.
Admission remains opt-in; this evidence does not establish untested platform support.
Earlier transport-only checkpoints remain historical evidence.

## Runtime and security

New attempts use one restartPolicy Never Pod with a packaged Go launcher,
direct QEMU/KVM, a disposable qcow2 OS overlay and a bootc-derived guest carrying
the Go conversion binary. The controller supplies data only. QEMU fw_cfg exposes
bounded JSON at `opt/bootc/config`; the fixed packaged systemd unit loads
qemu_fw_cfg and executes the guest binary. Exit 0 means a committed success;
exit 2 means a committed failed conversion. Only those two exits authorize the
unit to power off through ExecStartPost and SuccessExitStatus=2. Pre-result,
runtime and result-publication errors exit 1 without intentional poweroff; the
launcher deadline then fails closed even if a readable success slot remains.
No request injects Python or installs packages. Image Builder remains the pinned
upstream engine in the isolated guest. The Go worker guards disks, orchestrates
identical manifest/build customization, bounds execution, verifies GPT/hash,
fsyncs/readbacks output and writes the bounded result. The binary verifies its
own SHA-256 against the frozen invocation before executing conversion.

The measured prototype runs under required SCC `restricted-v2`, namespace-assigned
nonroot UID, dropped ALL capabilities, no escalation, RuntimeDefault seccomp and
read-only outer root. It requests one externally provisioned
`devices.kubevirt.io/kvm` device. There are no host namespaces, hostPath, node
block disks, Kubernetes API token or controller identity. QEMU user networking
avoids host taps. The product does not install virtualization or device plugins.
Freeze the dedicated worker service account and this profile per attempt. Use
`openshift.io/required-scc: restricted-v2` rather than relying on an administrator
creator's SCC selection order: an early reader selected a historical root SCC
and failed nonroot startup. Final-3 live security/denial checks passed on etl7.

`worker.resources` overrides change only outer Pod scheduling requests and limits.
The packaged QEMU guest remains fixed at 2 vCPUs and 8 GiB RAM; these chart values
do not resize it. Size outer limits to include the guest and launcher/helper
overhead; reducing them does not reduce guest allocation.

The selected credential is a read-only projected Secret. The pinned virtiofsd
helper exports only this directory, read-only, with caching disabled and guest
UID/GID squashed to the outer UID/GID. `--sandbox none` relies on the existing
Pod namespace/SELinux/seccomp isolation; no capability or root is added. A helper
vulnerability remains part of this explicitly documented attack surface.
Explicit credentials retain authorized filtered immutable copies; defaults stay
directly mounted and rotatable. JSON credentials remain a live tmpfs symlink to
the mount. Legacy dockercfg is normalized only in guest tmpfs and refreshed
before every pull/planning/build consumer. No credential bytes enter configs,
images, scratch/output, results or diagnostics. Invalid selection never falls back.

Block PVCs are validated whole devices. Filesystem output is a fresh exclusive
`disk.img`, sized from measured available filesystem capacity capped by the
request and sector-aligned. ontap-nas rejected fallocate in the prototype; sparse
truncate does not promise reserved physical capacity. Runtime exhaustion fails.
Open disk descriptors remain attached to QEMU; no mutable arbitrary path is
supplied by a request. Scratch retains the guarded GPT layout and reserved slot.
Larger backing Block volumes remain allowed. Raw planning must fit requested
and discovered capacity; no compressed-size estimate or fixed raw ceiling exists.

## Version separation and immutable identities

Request records use schemaVersion 3 with `attempt.appliance`, never `attempt.vm`.
`attempt.worker` identifies the Pod. Appliance invocation freezes runtime image,
guest binary SHA-256, builder/verifier images, service account, deadline and
storage admission v2. The configuration object, scratch, credential copy,
writer and verifier all have independently persisted namespace/name/UID identities.
Pod UID enters the guest config through the launcher's downward API. The trusted
record binds that observed UID before any result can be accepted.

Persist create intent before Pod creation. Ambiguous create recovery uses the
same deterministic name and validates the full frozen spec before binding a UID.
A previously bound missing Pod or same-name replacement never permits relaunch.
Missing state is recovery, not a fresh budget. Retry/reopening expansion remains
Story 1.6; generalized abandonment/failed-prime cleanup remains Story 1.7.

Retained schema-1 fixture and schema-2 VM records keep their original renderers,
payloads, decoders, cessation checks and cleanup. VM storage-v2 result schema 3
is already occupied and is **not** the appliance wire version. Current chart
mode controls only new reservations. Recovery, verification and cleanup dispatch
from the durable record even after mode/pins change. Preserve legacy VM RBAC
and API observation during coexistence. Unknown/mixed runtime fields fail closed;
never migrate active attempts, reset budgets or reinterpret completed output.

## Result and cessation

The appliance uses result schemaVersion 4. The 4096-byte slot begins with the
16-byte magic `BOOTCAPPLIANCEV1`, followed by uint32 little-endian JSON length,
at most 2048 UTF-8 JSON bytes, and zero padding. Offset stays 65536, outside
scratch GPT metadata and the filesystem. Reject legacy magic, unsupported version,
duplicate/unknown/case-aliased/missing keys, null required values, truncated writes
and nonzero padding. Closed keys: `schemaVersion`, `invocationId`, `requestUid`,
`workerUid`, `attemptSequence`, `sourceDigest`, `runtimeSHA256`,
`converterExitCode`, `outcome`, `stage`, `category`, `bytes`, `sha256`,
`plannedBytes`, `outputBytes`. Failed preplanning results carry zero unknown
sizes. Success requires exit zero, positive aligned planned bytes equal produced
bytes, exact frozen identity, request/capacity bounds and lowercase SHA-256.

The launcher enforces startup/execution deadline, kills/reaps QEMU and helper
process groups on exit and cancellation, and treats helper loss as failure.
The guest systemd service also bounds execution and kills its full cgroup.
Only successfully committed results authorize intentional poweroff. QEMU exit alone is never success. Positive writer cessation requires
the exact retained Pod UID and immutable spec, terminal Pod state, and all its
expected containers terminated. Pod disappearance, force deletion, node loss or
an ambiguous execution state requires recovery, never inferred cessation or a
new writer. Deadline expiry is failure/stop intent, not cessation proof.

Before independent readback, exclude any other nonterminal Pod/VMI referencing
scratch or output. The appliance path discovers served KubeVirt APIs on each
check. When the KubeVirt group or VMI resource is absent, skip only the VMI
inspection; Pod inspection still applies. Discovery/list errors and a VMI API
served only at an unsupported version fail closed. Do not cache absence, so
later installation is observed. Retained legacy VM attempts still require their
recorded VM/VMI APIs; this exception does not authorize ignoring their resources. Persist exact writer identity and cessation before creating
the token-free restricted verifier. It mounts only read-only scratch/output,
opens without symlink following, validates the appliance slot and expected Pod/
request/tooling identity, and independently checks actual capacity, GPT/MBR/CRCs,
partition geometry and SHA-256. VM and appliance decoders mutually reject each
other's wire data. Logs remain bounded diagnostics, never outcome authority.

## Handoff, retention and cleanup

Persist verified appliance evidence, writer/verifier/scratch/prime/PV identities,
converter/verifier exit codes, planned/usable/artifact bytes, checksum and positive
cessation before PopulateCompleteFn returns true. The unchanged library owns
prime provisioning, PV handoff and its finalizers. Final success requires the
original PVC bound to the recorded PV UID and exact claim UID. User-editable
annotations are only projections. Preserve the trusted result through cleanup,
upgrade, uninstall and reinstall. Successful output is never rebuilt.

Stop/cleanup uses full ownership/spec validation and UID/resourceVersion
preconditions. No deletion of a worker authorizes storage cleanup without prior
positive cessation. Preserve selected defaults/originals, completed disks,
ambiguous resources and retained failed primes. The controller's independent
observer continues safe cleanup obligations after callbacks cease. Dynamic
resources have no Deployment ownership chain; a reinstall reuses installation
identity and frozen runtime semantics.

## Measured compatibility and cessation details — 2026-11-11

The transport prototype completed anonymous Block and private-source Filesystem
conversion, independent 10 GiB GPT/hash readback, external consumer boot to
Multi-User System, and exact VM/VMI/launcher shutdown. The FS first boot exposed
0644 disk.img incompatibility with the consumer's UID 107. A restricted-v2
nonroot owner changed only mode to 0666; a second full readback retained SHA-256
`eb365aeea2e90e900675680f0fc47ee93c106dd662ea3dcc6ed8654c947bc009`, and a fresh
consumer boot/shutdown passed. The launcher therefore creates a fresh exclusive
file, truncates it to measured capacity, sets 0666 and fsyncs it before QEMU.
This avoids root, chown and added capabilities. Authorization is the PVC mount
and protected namespace, not per-file UID separation: every authorized mount
holder can modify the file. Never expose this PVC to other writers during
conversion or verification. This measured transport evidence uses the old guest
payload and does not waive fresh packaged-Go acceptance.

The writer carries the controller-owned `retain-writer` Pod finalizer. Persist
stop intent before UID/resourceVersion-preconditioned deletion. Keep the Pod
object until the kubelet has reported its exact sole appliance container
terminated and the Pod terminal; persist that cessation evidence before
removing this finalizer. Only then delete the Pod and eventually scratch and
credential copies. A missing Pod without durable cessation, a replaced Pod,
node loss, or forced-finalizer removal is recovery-required. A never-scheduled
writer with no terminal status remains retained conservatively. The finalizer
is exclusively on the provider's writer Pod; no library PVC/PV finalizer is
modified. Restricted SCC must be explicitly requested by writer and verifier.

The retained QEMU descriptor sets include read-write and read-only probe handles
with O_DIRECT for cache=none. Probe handles reopen only the already retained
`/proc/self/fd` identity and must pass SameFile validation. QEMU's protocol driver
is explicitly host_device for scratch and Block output, and file for Filesystem
output; the guest still receives virtio block disks in both cases. Target startup
experiments rejected implicit fdset protocol selection before this refinement.
A failed/nonzero launcher establishes cessation when its exact terminal Pod is
observed, but never authorizes handoff, even with a previously persisted success
slot. Independent successful verification is additionally required after a
successful launcher exit.

## Retry/reset extension v1 — Story 1.6

The independent retry extension in shared-contracts-v1 governs new reservations;
active schema-3 attempts retain their frozen invocation and schema-4 result.
A fresh sequence follows exact writer/verifier cessation and provider cleanup.
The preceding attempt evidence is retained while an output-only restricted reset
Pod clears the same prime. Reset is a charged stage of the fresh reservation.
The Go launcher still exclusively creates disk.img; reset never weakens its
file/device guards. Completed/verified output cannot enter this transition.

## Cleanup and retirement extension — Story 1.7

The optional shared cleanupDiagnostic v1 and conditional request retirement
contract apply without changing appliance/verifier/reset cessation or result
encoding. Observe retained library prime, PV and finalizer obligations separately
from provider callback cleanup. Preserve accepted results and frozen inputs;
source deletion alone never cancels an admitted appliance. Retirement never
removes library storage, library finalizers, or ambiguous writer evidence.
