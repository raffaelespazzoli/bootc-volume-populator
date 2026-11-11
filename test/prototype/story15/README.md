# Story 1.5 storage probes and dynamic acceptance

The standalone probe/read commands below are historical fixed-profile experiments.
They do not demonstrate dynamic source/size support; use the integrated matrix
for the current sizing contract.

These create-only probes use context `etl7` and namespace `bootc-volume-upload`.
They retain resources and never authorize population/handoff. Use a fresh scoped
name and evidence directory for every invocation. The values file supplies the
existing Story 1.4 digest pins; it must not contain registry credential bytes.

```sh
python3 test/prototype/story15/probe.py --name story15-probe-fs-UNIQUE \
  --values /tmp/story14-target-values-final.json --evidence /tmp/story15-fs-UNIQUE
# After the exact VM/VMI/launcher have terminated:
python3 test/prototype/story15/read.py --evidence /tmp/story15-fs-UNIQUE
python3 test/prototype/story15/probe.py --planning --name story15-probe-plan-UNIQUE \
  --values /tmp/story14-target-values-final.json --evidence /tmp/story15-plan-UNIQUE
```

Mapping uses a fresh 20Gi ontap-nas Filesystem PVC. Its read probe checks the
regular `disk.img` file through an O_RDONLY/O_NOFOLLOW descriptor in a token-free
restricted-v2 Pod. It reads only 4096 bytes; it is not full verification.

Planning uses fresh 20Gi Block output and 40Gi Block scratch, the exact pinned
builder/source, and the existing default legacy auth Secret directly mounted
inside the isolated guest. It pulls into scratch and invokes `image-builder
manifest` with the conversion's build configuration. Conversion/output writes are
intercepted: the probe emits only selected geometry and fixed diagnostic stages,
then powers off. A 3600-second systemd deadline bounds guest execution. No command
output or credential material is emitted. Manifest failure blocks sizing claims.

Observe with bounded API calls; retain create responses, VM/VMI/Pod/PVC identities,
terminal phases, restricted Pod termination status and sanitized marker lines.
No resource deletion is automatic. Scheduling/boot must also be bounded by the
operator running the probe; guest timeout alone cannot bound pre-boot scheduling.

`--measure` prepares a Filesystem conversion experiment using the measured
20Gi ontap-nas guest size. The probe runs manifest planning first and refuses
unknown geometry or a raw size other than the pinned 10Gi candidate before
calling build. This experiment is not yet acceptance evidence merely because
its command exists. One-second samples report scratch filesystem used bytes,
guest `MemTotal - MemAvailable`, aggregate guest CPU busy fraction, and elapsed
time. Sampled maxima are lower bounds on true peaks; they include guest/cache
activity and do not isolate individual builder processes. They cannot establish
a broad performance guarantee. No measurement is completion authority.

The integrated candidate matrix runs the real provider and original-claim handoff:

```sh
BOOTC_STORY15_VALUES=/tmp/story15-pinned-values.json \
BOOTC_STORY15_PREFIX=story15-UNIQUE \
BOOTC_STORY15_EVIDENCE=/tmp/story15-matrix-UNIQUE make test-story15
```

Supply JSON values with newly built controller/verifier Quay digest pins and the
unchanged pinned builder/appliance. Set `BOOTC_STORY15_SOURCE` to the desired
authenticated source digest, including a customized non-10Gi manifest source. The harness creates two isolated
WFFC derivative output classes; it never edits shared classes. It upgrades the
existing `story14` release, preserving its installation identity. Four sequential
cases cover Block/Filesystem and Immediate/WFFC (20Gi Block/30Gi Filesystem
by default), with restricted read-only
placement Pods for WFFC. Each requires trusted original PVC/PV UID handoff and
external consumer boot/cessation. Override each row with
`BOOTC_STORY15_BLOCK_IMMEDIATE_SIZE`, `BOOTC_STORY15_FILESYSTEM_IMMEDIATE_SIZE`,
`BOOTC_STORY15_BLOCK_WFFC_SIZE`, `BOOTC_STORY15_FILESYSTEM_WFFC_SIZE`.
It then checks undersized output (guest planning rejection before build; default
1Gi, override `BOOTC_STORY15_SMALL_OUTPUT_SIZE`) and disabled new admission before
restoring candidate defaults. No image-dependent scratch minimum is inferred.
The guest runs pinned `mkfs.xfs -N` before source pull to reject unsuitable scratch
formatting geometry; actual workspace exhaustion remains a runtime failure.
A failure stops the matrix and retains resources and logs. Negative-case failures
also attempt bounded restoration of accepted candidate settings and record both
outcomes; inspect the evidence before retrying with fresh names. Sanitized numeric guest
measurement markers are retained opportunistically before worker cleanup, never
used as completion authority. No test command claims a pass before its result.

While a candidate is in flight, `adopt.py --claim NAME --values
/tmp/MATRIX/candidate-values.json --evidence /tmp/FRESH-ADOPTION` tests controller
replacement with new-admission sizing disabled. It compares the request/input,
attempt sequence/ordinal/start time, invocation and worker/scratch/payload identities
before and after the new leader takes over, then restores the supplied values.
It never changes the accepted attempt. Run this only during a matrix case, with
that matrix's exact values and no competing Helm upgrade.

`legacy.py --baseline-record /tmp/BASELINE/population/record.json --evidence
/tmp/FRESH-LEGACY` performs a read-only comparison of a retained successful legacy
v2 record against its current trusted record and completed PVC/PV binding. It
requires the same input, invocation, attempt budget/identities, result and bound
claim UID. It does not claim a new checksum read or boot.
The strengthened adoption check also compares cycle/nextAttemptSequence. After the
replacement leader takes its lease, it removes only the original PVC's projected
reason annotation using UID/resourceVersion guards. It requires the replacement
controller to repair that annotation and create a fresh event for the exact PVC
while retaining the lease. The event, repaired claim and frozen record are saved;
leader transition alone is insufficient adoption evidence.

`audit.py --evidence /tmp/MATRIX/CASE` checks retained verified raw bytes,
external boot/cessation, and (for WFFC) original/scratch PVC annotations and
launcher/verifier node agreement. It also checks the exact placement consumer's
removal. This is read-only with respect to the cluster.
The matrix requires `retryLimit: 0` so each negative case proves one charged
admission. For the disabled-admission case, `audit.py --negative --evidence /tmp/MATRIX/CASE` reads scoped
VM/Pod/PVC identities to confirm no worker or scratch was launched. It does not
read Secret values. The guest-capacity negative instead requires a matching failed
verifier result, writer cessation, positive `planning`/`capacity-rejected` markers
and no `build-started` marker; it retains required/usable byte evidence. Failed prime storage remains retained by the existing policy.
Positive acceptance additionally requires exactly one complete bounded guest
measurement with no sampling errors. Missing diagnostics cannot establish the
story's measurement gate, even when independent disk verification succeeds.
