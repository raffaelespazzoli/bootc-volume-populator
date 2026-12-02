# VM worker contracts v2

Status: Story 1.4 implementation contract, 2026-11-09, implementing the approved plan. This document specifies producer/consumer interfaces; it does not establish passing end-to-end acceptance.

## Compatibility and admission

The existing v1 Pod fixture and retained v1 results remain valid under their existing decoder and completion checks. New VM requests use request-record schemaVersion 2, never a Pod record with an ambiguous worker kind. Do not migrate running v1 attempts, change accepted inputs, reset budgets or reinterpret an old worker UID as a VM UID. Unknown record versions fail closed. V2 retains the same request/prime identities, installation identity, admission witness, input observation, serialized updates, cleanup obligations and expected-PV binding gate as v1. Story 1.4 remains a single-attempt implementation; broader retry/reopening is separate work.

Product admission is configuration-driven: Immediate/WFFC output class names, scratch class name, and an optional CSI provisioner allowlist (empty means any) come from Helm/controller options and are frozen per attempt. Claim and prime must share a single access mode of ReadWriteOnce or ReadWriteMany; request-owned scratch remains Block/ReadWriteOnce. Historical etl7 evidence used measured Trident class names as configured values, not product hardcodes. Reject unsupported storage profiles before launching a writer. Filesystem/1Gi remains the simulated fixture profile.

## Immutable invocation and API identity

Before creating resources, persist a fresh invocation UUID, worker containerDisk digest, builder digest, payload SHA-256, verifier image digest, service account, storage profile, accepted source digest and credential selection. The source digest and payload/appliance pairing cannot change during an attempt. Record VM, VMI, every observed launcher Pod, verifier Pod, payload Secret, scratch PVC and prime PVC by namespace/name/UID. Persist create intent before API creation and recover an ambiguous create only after full invocation UUID, ownership and spec checks. Once an object UID is recorded, a same-name replacement cannot be adopted.

`attempt.worker` in v2 identifies the VirtualMachine, not a Pod. `attempt.vm` contains `invocationId`, `vmi`, `launchers`, `verifier`, `payloadSecret` and immutable `invocation`. Invocation includes `applianceImage`, `builderImage`, `payloadSHA256`, `verifierImage`, `serviceAccount`, `storageClass`, `scratchBytes`, `outputBytes`, `artifactBytes`, `deadlineSeconds`. Optional API identities are absent until observed. Persist `createRequestedAt` before VM creation and `stopRequestedAt` before changing an owned VM from Once to Halted; these timestamps are immutable once set. An attempt with no create intent is distinguishable from an ambiguous create or missing previously created worker. VMI ownership must point to the recorded VM UID; launcher owner/created-by identities must point to the recorded VMI UID. A second VMI or unexpected launcher requires recovery rather than guessed adoption. Persist each independently validated VMI/launcher identity before later fallible observations. Before cleanup, discover deterministic temporary credential, scratch, payload and verifier candidates and persist their UIDs only after full ownership/spec validation; a failed save authorizes no deletion. An active recovered verifier blocks scratch cleanup.

VM `runStrategy: Once` prevents automatic rerun. No Deployment ownership chain is permitted. Workers have no controller service account, Kubernetes token, serviceAccount volume, host namespace, hostPath or node device. Root and privileged Image Builder execution exist only inside the isolated guest. Disable pod networking when not needed, and never attach the controller identity. Secret virtiofs attaches only the selected credential; source auth is separate from containerDisk pull authentication.

## Credential transport

An explicit selection uses the existing authorized, filtered, immutable request-owned Secret copy. A default selection references the configured local Secret directly and may observe rotation; do not copy it or require equality with preflight bytes. All keys in that selected default may be exposed to its worker under the user's approved policy, but no unrelated Secret may be mounted. Anonymous selection mounts none. Invalid selection fails without fallback.

The VM uses a read-only Secret virtiofs volume. Cloud-init contains only credential mode/type and mount tag/path, never credential bytes. The guest supplies the selected auth file to both the outer Podman source pull and the inner builder's registry authentication. Legacy dockercfg conversion, if needed, occurs only in guest tmpfs with restrictive permissions, never on scratch or output. Auth errors use fixed categories; commands and logs cannot include credential values. Delete only owned explicit copies after writer cessation; defaults and originals survive.

## Scratch result slot and shutdown

Scratch is a separate 40Gi Block PVC. Reserve the first 1MiB outside its conversion filesystem; conversion storage begins at byte 1048576. The result slot occupies bytes 65536 through 69631 (4096 bytes), outside GPT headers/tables and the filesystem. Initialization and formatting require validated fresh request-owned scratch, expected serial, whole-device size and absence of mounts; never initialize an adopted attempt's storage again.

The slot is `BOOTCRESULTV2` followed by three zero bytes (16-byte magic), a 4-byte unsigned little-endian JSON byte length, one UTF-8 JSON object of at most 2048 bytes, then zero padding to 4096 bytes. Missing magic, length outside 1..2048, nonzero padding, duplicate JSON keys, invalid types, invalid UTF-8 and unsupported versions fail closed. The slot is initialized empty before conversion. Only the supervisor writes the final slot, after waiting for the actual converter process exit; it fsyncs the slot and output and shuts down. Deadline, crash or partial write never establishes success.

Required JSON fields: `schemaVersion: 2`, `invocationId`, `requestUid`, `attemptSequence`, `sourceDigest`, `payloadSHA256`, `converterExitCode`, `outcome`, `stage`, `category`, `bytes`, `sha256`. IDs/digest/payload/sequence match persisted invocation. Exit code is an integer 0..255. Success requires exit zero, outcome `succeeded`, stage `verifying`, category `Success`, exact accepted artifact byte count and lowercase 64-digit SHA-256. Failed conversion records use the existing bounded failure vocabulary and never authorize output handoff, even when bytes/checksum happen to match. No logs, arbitrary diagnostic text or credentials enter the slot.

The controller also applies `deadlineSeconds` from immutable `createRequestedAt`, covering startup before the guest supervisor runs. Expiry fails the existing attempt and requests an identity-checked stop; it neither grants a retry nor proves cessation. After `writersStoppedAt`, the controller bounds verifier creation/scheduling/execution by the verifier Pod's existing 900-second limit from that persisted timestamp. Worker/downstream VM identities without a valid create timestamp are invalid state. Validated identity/security contradictions project `StateRecoveryRequired` without erasing accepted inputs; transient API errors retain retryable observation behavior and do not manufacture durable failure.

## Writer cessation and independent verifier

VM/VMI/launcher termination is necessary but insufficient for success. Before verification, observe the exact VM with Once completion and no active VMI, the recorded VMI terminal (Succeeded or Failed), and all recorded/discovered launcher Pods terminal or UID-confirmed deleted. For explicitly stopped failed/abandoned attempts, VMI deletion is acceptable only together with the exact retained launcher observed terminal and the exact VM reporting Stopped at the current observed generation with persisted Halted intent. Disappearance alone is never cessation evidence. Also deny verification while any nonterminal Pod/VMI references scratch or output. API errors are not absence. Persist the observed writer identities and cessation evidence before verifier creation. Do not recreate a disappeared writer or authorize a new writer from missing state.

The verifier is a token-free, restartPolicy Never, nonroot restricted Pod with dropped capabilities, runtime-default seccomp, no escalation, read-only root filesystem and only scratch/output read-only Block attachments. Read both devices using O_RDONLY and reject non-block files or symlink substitution. No credential volume is provided. The restricted-v2 Block-read prerequisite passed on etl7 on 2026-11-09; see Story 1.4 evidence. That 4KiB probe alone does not prove full verification or handoff.

Validate the bounded slot and expected invocation before reading output. Verify exact byte count, primary/backup GPT headers and CRCs, partition bounds/non-overlap, protective MBR type 0xEE and artifact coverage, and SHA-256 of exactly the artifact bytes. Backup GPT is at the artifact boundary, not necessarily the end of the larger PVC. Do not mount output or repair GPT. The verifier returns a bounded termination-message JSON (at most 2048 bytes), with schemaVersion 2, invocationId, sourceDigest, payloadSHA256, bytes, sha256, converterExitCode, outcome, stage and category. The controller obtains verifier Pod identity from the API and verifies its immutable spec/mounts and exit status; message identity is an additional match, never authority by itself. Logs and serial markers remain diagnostics only.

## Durable result, handoff and cleanup

Before PopulateCompleteFn returns true, atomically persist the current attempt result including VM/VMI/launcher/verifier UIDs, invocation/payload/source identities, successful converter and verifier exits, byte length/checksum, scratch UID, prime UID and current bound PV name/UID. Failure to save leaves completion false/error. Verify the prime's protected record-UID witness and PV claimRef before accepting result. Retain this evidence across worker deletion, handoff, uninstall and reinstall.

The library owns prime provisioning and PV handoff. The provider never patches PVC binding status, deletes failed primes/PVs/finalizers or introduces another population controller. Final succeeded projection requires the original PVC UID Bound to the exact recorded PV UID with matching claimRef. Tenant-editable annotations are projections only. Successful requests never rebuild.

Cleanup stops and verifies cessation of owned VM/VMI/launchers and verifier before deleting owned payload/credential copies or scratch. Use API UID/resourceVersion preconditions and immutable-spec checks. An exact matching Pending verifier that has no assigned node, start time or container statuses may be cancelled with UID/resourceVersion preconditions; confirm deletion on a subsequent observation before storage cleanup. Scheduled or ambiguously executing readers still require terminal evidence. Retain ambiguous or failed resources and report manual recovery; never delete a resource based only on labels. Preserve output and retained completion evidence. Uninstall leaves all dynamic resources, and reinstall uses the same installation identity. Cancellation/retry expansion and failed-prime automation remain outside this story.

## Required evidence

Retain unit/golden rejection cases for partial/corrupt slot and output, identity/exit mismatch, malformed/oversized messages and v1 compatibility. Target evidence must separately establish: bootc appliance provenance and anonymous digest pull; private-source explicit/default authentication without leakage; full restricted verifier readback; provider handoff; external consumer boot; restart/reinstall adoption and one-writer exclusion. No one check substitutes for another.

The v2 result wire key set is closed and case-sensitive: reject any unknown or case-aliased key before struct decoding. A differently cased exit field cannot override the required `converterExitCode`; additions require a new negotiated schema version.

## Story 1.5 storage admission contract — 2026-11-10

Historical storage-version-1 contract. The correction below governs new attempts.

The standalone etl7 prerequisites in `docs/story-1.5-evidence.md` establish one
candidate at the existing appliance/builder/source pins with configured class
names pointing at the measured Trident backends used in that environment:
20Gi Block output (RWO, and later RWX when claim/prime agree) or 20Gi
Filesystem/RWO output, with Block/RWO scratch. The Filesystem PVC exposes
`/disk.img` as a 21,474,443,264-byte guest disk/file; its measured overhead is
393,216 bytes. The pinned manifest planner produces a 10,737,418,240-byte raw
artifact, and actual conversion, independent restricted full readback and
external boot matched. Separately, the initial integrated matrix passed Block
and Filesystem with Immediate and WFFC binding, provider handoff, external
boot/cessation and three admission negatives. Final verification after review
fixes also passed the complete matrix at fresh final pins; human walkthrough
remains pending. Story 1.15 removes Trident/ontap product hardcodes and admits
matching RWX Block output under the same configured-class policy.

Request schemaVersion and the closed result wire remain v2. A new optional
`invocation.storage` admission object has explicit `version: 1` and exactly
one of `profile` or `failure`. Absence means the legacy Story 1.4 invocation;
legacy records and payload rendering retain their old semantics. Unknown
admission versions fail closed. Persist the admission before resource creation
and freeze it with the existing invocation. Never reselect it from current
administrator defaults during adoption.

A profile records the measured source and builder digests, output mode/class
and StorageClass UID, binding mode, selected node, separate scratch class,
requested output/scratch bytes, actual expected guest output bytes and planned
raw bytes. Only the measured source/tooling/configuration is admitted. Output
and scratch class names are taken from administrator configuration and frozen
per attempt; optional provisioner allowlisting is empty-means-any. Independent
WFFC derivatives are administrator-created and do not modify shared classes.
Admission defaults disabled until the administrator enables the candidate and
configures classes. Dynamic sizing (below) admits sector-aligned positive
output requests rather than a single fixed 20Gi size. A rejected admission
retains only bounded reason and, for capacity failures, volume/required/available
byte integers. It cannot carry an accepted input or authorize a worker.

For WFFC, freeze the original consumer-selected node and require the prime's
selected-node annotation to agree. Propagate that constraint to owned scratch
and worker/verifier scheduling using node-name affinity, without setting Pod
nodeName or replacing the scheduler/library. Do not wait for scratch Bound
before creating the worker. Reject changed selected-node identities and
unmeasured PV topology instead of silently weakening placement.

Before build, the isolated guest reruns the pinned `image-builder manifest`
with the same source and build customization, omitting execution-only build
cache/output-directory flags. Accept one raw truncate stage with the validated
filename/decimal-size schema. Require its logical size to equal the frozen raw
size and fit the guarded output capacity; unknown or changed sizing stops
before conversion. Never use compressed registry bytes. Runtime ENOSPC or
artifact-size mismatch remains failure and cannot authorize handoff.

Filesystem remains a raw guest block disk to the converter; KubeVirt supplies
its disk.img mapping. After writer cessation, the restricted verifier mounts
that output PVC read-only and opens the fixed disk.img path O_RDONLY/O_NOFOLLOW/O_NONBLOCK,
checks a regular file and exact frozen file capacity, and performs the existing
GPT/CRC/protective-MBR/SHA-256 checks over the raw artifact boundary. Block
verification keeps read-only device access. No mount repair or GPT resizing is
permitted. Measurements remain bounded diagnostic metadata outside the closed
outcome JSON and never establish completion. Credentials, one-writer checks,
trusted result persistence, library handoff and final expected-PV/claim-UID
binding gates remain unchanged.

Scratch StorageClass UID is also frozen in the profile, along with its separate
class name. Startup reads the explicitly enabled candidate's scratch class;
lookup failure or an unsupported class disables new candidate admission without
stopping legacy/frozen recovery or cleanup. It logs only the fixed diagnostic
CandidateAdmissionDisabled: StorageUnavailable or UnsupportedConfiguration, never
the API error or object contents. A later restart can refresh this optional
startup identity after the configuration/read issue is corrected;
each new admission freezes that identity, and resource creation/adoption checks
the live UID plus measured backend/binding parameters. Output derivatives retain
their own distinct frozen class UID. Existing records never consume the refreshed
startup identity. Nonempty PV node-affinity/mount-option profiles remain outside
this measured candidate and fail closed; scheduler placement is not generalized
to arbitrary topology.

Capacity rejection projects `capacity-volume`, `capacity-required-bytes` and
`capacity-available-bytes` under the existing annotation prefix. These bounded
integers describe the conservative candidate policy, not compressed-size or
minimum-possible-disk estimates. They remain projections only; the frozen
admission failure is the trusted source.

## Dynamic sizing correction — 2026-11-10

New requests persist `invocation.storage.version: 2` and profile
`sizingVersion: 2`. Freeze output/scratch requested bytes, storage class identities,
mode and selected node as before. `rawBytes`, `outputDeviceBytes` and invocation
`artifactBytes` are zero while unknown; these zeros cannot authorize success.
The profile's legacy `sourceDigest` is empty in this version; the existing
immutable `input.resolvedDigest` binds the authenticated source authoritatively.
The builder/appliance remain pinned. Admission requires exact positive int64,
sector-aligned requested output bytes; scratch must leave the 1MiB prefix and
34 trailing GPT sectors. This is a layout check, not an XFS/workspace sufficiency
promise. Larger backing Block PVs are valid. Storage backend/topology constraints
and the two-field source API are unchanged.

The guest guards unique serial, whole-disk identity, writable/unmounted state,
sector alignment and bounded int64 capacity. Scratch capacity must cover its
request. Output capacity is discovered independently of the request; no fixed
filesystem overhead is subtracted. After authenticated source/builder pulls,
run the pinned manifest planner with the same build inputs/configuration.
Accept one bounded decimal raw truncate size, at least the structural 1MiB
minimum and at most int64, aligned to 512 bytes. Require planned bytes <= requested
output bytes and <= discovered output bytes. Write an exclusive, fsynced tmpfs
plan before build; never overwrite it. Build output must equal that plan exactly,
pass GPT/hash checks, and read back identically from the unchanged output device.
No controller execution or pre-VM raw-capacity claim is introduced.

Storage-v2 requires result JSON `schemaVersion: 3`; v2 downgrade is rejected.
The existing bounded slot framing remains unchanged. The closed v3 key set adds
required integer `plannedBytes` and `outputBytes` to the v2 key set. Pre-planning
failures carry zero planning/byte fields and never authorize handoff. Success
requires positive planned bytes equal produced `bytes`, fitting requested and
usable capacity. Supervisor reads bounded plan/artifact files only after the
converter exits zero. The restricted independent verifier checks invocation,
request/attempt/source/payload identity, exact wire version, requested bound,
actual read-only device/file capacity equal the reported usable capacity,
GPT/MBR/CRC and SHA-256 over exactly planned bytes. GPT backup remains at the
artifact boundary even on a larger volume; protective MBR uses saturated
32-bit coverage for large GPT disks. No disk repair or resizing is performed.

Persist `result.vm.plannedBytes` and `result.vm.outputBytes` with verified bytes,
checksum and the existing writer/verifier/PV identity chain before handoff.
Recovery rechecks these bounds without consulting mutable defaults. Legacy
storage-v1 records use the byte-preserved `payload-storage-v1` directory and
closed v2 result; pre-storage legacy records retain `payload-legacy`. Their
record/rendering checks and successful output are not migrated or reinterpreted.

Administrator `worker.candidate.enabled` (CLI `--candidate-enabled`) replaces
`sourceDigest`; the old chart property is rejected rather than silently filtering
sources. Disabled admission and unavailable scratch-class lookup block only new
requests; frozen/legacy recovery continues. Fixture image allowlisting remains
fixture-only; VM source resolution uses HTTPS and selected credentials for the
requested registry. Existing authentication, no-redirect and digest checks remain.

20Gi output and 40Gi scratch are defaults/test examples, not required equalities
or measured minima. Planning or runtime ENOSPC never allows handoff. Subprocess
failures whose cause is unavailable remain `ConversionFailed`; no credential-
sensitive stderr parser is introduced. Final corrected target acceptance remains
outstanding until explicitly recorded by the parent run.

### Sizing rejection evidence and formatter feasibility

For storage-v2, the guest writes the bounded exclusive plan before its capacity
comparison, including when output is too small. A failed schema3 result can carry
positive `plannedBytes` and actual `outputBytes` with produced `bytes: 0`.
The verifier independently checks the backing capacity for this failure as well;
a mismatch changes the category to `OutputVerificationFailed`. Only an identified
`InsufficientCapacity` result whose planned bytes exceed the minimum of requested
and actual bytes becomes immutable `attempt.vm.capacityResult`. Recovery validates
its wire/attempt/source identity and failure-only state. It cannot coexist with a
completion result. PVC annotations/events project required planned bytes and
available `min(requested, actual)` bytes; the retained result also preserves actual
capacity. Unknown planning and unrelated runtime scratch exhaustion do not invent
required byte counts.

The guest runs pinned `mkfs.xfs -N` on the guarded scratch partition before source
pull. Formatter incompatibility becomes `UnsupportedConfiguration`; this does not
establish image-dependent scratch sufficiency or a controller-known XFS minimum.
Bounded `planning`, `capacity-rejected` and `build-started` stage markers distinguish
a positive pre-build rejection from mere missing output. The target negative audit
requires planning/rejection markers and excludes build-started/output stages.

## Cleanup and retirement extension — Story 1.7

The optional shared cleanupDiagnostic v1 and conditional request retirement
contract apply without changing VM/VMI/launcher cessation or result encoding.
Observe retained library prime, PV and finalizer obligations independently from
provider callback cleanup. Preserve immutable accepted results and frozen inputs;
missing source objects do not cancel an admitted VM. No library storage deletion
or force termination is authorized by record retirement.

### Explicit-stop evidence retention — Story 1.7

Before an explicit Once-to-Halted mutation, retain the independently validated,
recorded launcher Pod with the provider's `retain-writer` finalizer using its
observed UID/resourceVersion. Preserve KubeVirt ownership and other finalizers;
a failed retention update blocks this stop mutation. This is an API evidence
retention safeguard, not a new cessation signal or result format. Persist the
existing positive VM/VMI and terminal-launcher cessation chain before releasing
only the provider finalizer during cleanup. Restart resumes from that retained
Pod and protected record. Missing legacy launchers or a deleting launcher not
already protected remain ambiguous and require recovery; never infer cessation
from absence or retrofit a finalizer after deletion has begun.
