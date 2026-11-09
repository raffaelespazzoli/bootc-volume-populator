# Disposable VM converter experiment

This isolated experiment moves conversion into a Fedora 44 guest. See
[recorded runtime results](../../../docs/vm-worker-feasibility.md) for live proof;
the scripts alone are not release support or consumer boot evidence. The production
controller is unchanged. Historical pod-worker failures remain.

The guest image and source/worker references are digest-pinned. The guest installs
`podman-5:5.8.9-1.fc44.x86_64`, records repository metadata and the complete installed
RPM inventory to serial. Dependency versions come from that recorded transaction;
this is not an immutable offline package snapshot. Missing preinstalled disk tools
fail the run. Only public images and public Fedora package downloads are used.

The VM runs once, with 4 vCPUs, 8Gi guest memory, 16Gi memory limit and no CPU limit.
An immutable per-run cloud-init Secret avoids the inline 2048-byte payload limit.
Cloud-init masks/stops the serial getty before launching an independent systemd
conversion service. The service supplies serial output descriptors without attaching
a controlling terminal, disables terminal resets and sets `TERM=dumb`. Its supervisor
emits one structured result and requests poweroff for success or failure. An independent
service runtime limit and `ExecStopPost` poweroff also bound supervisor failures;
missing results still fail closed. Cloud-init itself no longer requests unconditional
poweroff. This addresses a suspected serial-getty race; its root cause is unconfirmed. KubeVirt's
`guest-console-log` (including native init sidecars) exposes the serial output. No
SSH password or authorized keys are supplied; sshd is stopped before conversion.
No service-account volume enters the guest. The launcher admission document records
platform-managed isolation; this experiment creates no privileged Kubernetes pod,
SCC, hostPath, node policy change or cluster feature-gate change.

Rootful Podman and the privileged builder run **inside the disposable VM**. `/dev`
and `/scratch` bind mounts refer to guest devices and guest storage, never cluster
node paths. The existing worker's rootless entrypoint is bypassed explicitly with
`--user 0 --entrypoint /usr/bin/image-builder`. Its default runtime configuration is
also bypassed with the pinned base's `/usr/share/containers/containers.conf`.

Fresh 40Gi scratch and 20Gi output `ontap-san` RWO **Block** PVCs become guest virtio
disks with unique serials. The guard requires exact serial/size, no partition children,
no mountpoints, no recognized filesystem and a whole writable virtio disk. Both
checks finish before scratch formatting; output is checked again before copying.
Only scratch is formatted. Image Builder creates a raw intermediate on scratch;
the existing GPT/integrity verifier checks it, size must fit output, then `dd` copies
with `conv=fsync` and exact-length SHA256 readback is compared. This tests candidate
Block output, not the prior Filesystem-output contract. Independent remount and
interruption trials have separate evidence and must not be inferred from a build. A failed copy leaves partial
output and is never accepted; retries always require a new run and fresh claims.

From the repository root (requires Python and the existing pinned prototype PyYAML
dependency; `kubectl` only for `run`):

```bash
python3 hack/prototype/vm/experiment.py render --context etl7 \
  --source "quay.io/raffaelespazzoli/bootc-volume-upload-test@$(cat /tmp/bootc-rootless-refactor/source.digest)" \
  --worker "quay.io/raffaelespazzoli/bootc-volume-upload-worker@$(cat /tmp/bootc-worker-progress.digest)" \
  --evidence-dir /tmp/bootc-vm-render
```

Review `manifest.yaml` and `inputs.json`. To execute use `run` instead of `render`
with a **new** evidence directory; supply the reviewed `--run-id` to reproduce names
and script values. The harness creates resources, never applies over existing ones.
It first server-dry-runs every object and validates admission before any create.
It saves returned UIDs/admitted objects, observed VM/VMI/launcher/PVCs, commands and
exit codes, events, and bounded serial logs (1MiB). It prints new serial output while
polling at 10-second intervals. The actual container is `guest-console-log`.

The guest deadline defaults to 3600 seconds, with a 600-second observation allowance
for startup/shutdown. On host observation timeout or observation/admission failure the harness atomically tests the
recorded VM UID and changes only that VM's runStrategy to Halted. A successful patch
requests stop; inspect retained VMI/launcher state to prove cessation. API failures
cannot prove a stop. All claims and diagnostics are retained on every path. There is
no reset/delete command. Missing, duplicate, failed, mismatched or truncated result
records fail closed; VMI `Succeeded` alone is never conversion success. Structured
serial result is experimental evidence, not a production trusted completion protocol.

Host-only safety checks:

```bash
python3 test/prototype/test_vm_harness.py
bash -n hack/prototype/vm/guest-convert.sh hack/prototype/vm/guest-supervisor.sh
python3 -m py_compile hack/prototype/vm/experiment.py hack/prototype/vm/disk-guard.py
```

## Separate read-only remount verifier

`render-verifier.py` renders a fresh verifier VM only after the conversion evidence
contains a valid successful result, the original output PVC UID and constraints,
one successful terminal converter VMI, and its successful terminal launcher. It
creates no resources. Snapshot checks establish only what the evidence recorded.
Immediately before any authorized execution, use `--check-live` to refresh VM/PVC
identity and scan all namespace Pods/VMIs for a potentially active user of the output:

```bash
python3 hack/prototype/vm/render-verifier.py --context etl7 \
  --conversion-evidence /tmp/bootc-vm-conversion-4 \
  --evidence-dir /tmp/bootc-vm-remount-render --check-live
```

Review/server-dry-run the resulting manifest before create. The renderer does not
reserve storage or atomically prevent another authorized administrator from creating
a writer after its check. Execution requires continued exclusion of other users of
the claim, create-only unique verifier resources, captured admission/UID evidence and
bounded observation. This helper deliberately provides no create/delete/reset action.

The verifier uses the same pinned Fedora guest and console-service pattern, with no
network interface or Podman installation. It attaches only the existing output PVC
**read-only at both the PVC volume source and virtio disk target**. The cloud-init
Secret is immutable. The service has a 900-second limit and poweroff fallback. The
guest requires a unique serial, an unmounted whole read-only 20Gi virtio disk, and a
positive kernel read-only flag; it opens the device with `O_RDONLY|O_NOFOLLOW`.
It neither mounts nor writes the PVC. Root/cloud-init volumes belong to the disposable
verifier VM; the converted target guest is never booted.

Validation checks primary and backup GPT header CRCs, matching partition tables and
their CRCs, partition bounds, then SHA256 over **exactly the recorded artifact bytes**.
The backup GPT is located at the recorded artifact end (for example 10Gi), not the
larger physical output claim end (20Gi). Extra output capacity is excluded from the
artifact hash. `BOOTC_VM_VERIFY_RESULT` includes the fresh verification UUID, source
run UUID, source digest, output PVC UID, byte count, checksum and exit status.
`result_from_console(console, expected)` in the renderer rejects missing/duplicate,
failed or identity/hash/size-mismatched results. Accept it only together with terminal
VMI/launcher state and admitted read-only attachments. Timeout or missing result is
not successful persistence proof. Guest-only integrity checks do not establish target
bootability or interruption recovery.

Host-only checks: `python3 test/prototype/test_vm_verifier.py` exercises stale identities,
active users, read-only/offline rendering, disk/byte guards, result binding, valid GPT
at a logical artifact boundary, corrupted headers/tables and data hash mismatch.

## Deliberate partial-copy interruption and fresh retry

Use `--test-fault-after-partial-copy` only for a fresh isolated test run. Normal runs
leave the flag off. After real conversion and raw GPT/hash verification, the fault
hook writes/fsyncs 64 MiB of the artifact to the fresh output and verifies that prefix
against the source. It emits `BOOTC_VM_FAULT_READY`, then pauses under the existing
guest deadline without writing the remainder or a success record.

The host requires a matching currently Running VMI and launcher before requesting a
UID-bound VM halt. It saves `interruption-pre-halt.json`, requests Halted, and polls
for terminal/absent owned workers and no active namespace Pod/VMI using either claim.
API errors or an already-terminal guest do not prove a deliberate halt. Success of
this experiment is stored in `interruption.json`, never conversion `result.json`.
The process exit0 in this mode means the fault experiment completed, not disk conversion.

Render/run with the same explicit context and pinned image arguments shown above,
a new evidence directory and `--test-fault-after-partial-copy`. Preserve the old
claims after interruption. To render a separate negative integrity check:

```bash
python3 hack/prototype/vm/render-partial.py --context etl7 \
  --interruption-evidence /tmp/bootc-vm-interruption-1 \
  --evidence-dir /tmp/bootc-vm-partial-diagnostic --check-live
```

This renderer requires actual interruption evidence, not a fabricated success result.
Review and server-dry-run its Secret/VM before create; validate both read-only settings
survive admission (`disk.readonly` and `persistentVolumeClaim.readOnly`). Observe the
identity-bound `BOOTC_VM_PARTIAL_RESULT` and terminal VMI/launcher within the service
bound. Diagnostic success requires the persisted64MiB prefix hash to match **and**
full-artifact GPT/hash verification to reject the disk. Unexpectedly complete output,
wrong prefix, missing result or wrong identity fails this negative test.

Before retry, refresh the old VM/PVC identities and namespace-wide user checks; the
old VM must stay Halted and old writers must be terminal/absent. A completed read-only
diagnostic is required in the recorded procedure. Start an ordinary `experiment.py
run` with a new run UUID/evidence directory and fresh claims, same pinned inputs,
and no fault flag. Verify all new names/UIDs differ from the old inventory. Require
normal full-output verification/readback, a valid result and terminal success; a
fresh read-only verifier may then establish post-exit persistence. Retain the link
between interrupted and retry run IDs in the evidence. These operator-driven checks
are an isolated prototype procedure, not atomic production request coordination.

This procedure establishes discard-and-retry using fresh storage. It does not reset,
resume or reuse an interrupted prime in place. That integration choice remains part
of the controller's versioned VM worker/output contract.

Additional focused check: `python3 test/prototype/test_vm_partial.py`.
