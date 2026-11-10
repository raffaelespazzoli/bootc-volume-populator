# Story 1.4 target gates

`block-read-probe.json` is the exact nonroot, token-free read-only Block probe
that passed on etl7. It references retained Story 1.2 output by name and the
controller namespace's UID range. It is a recorded target fixture, not a portable
production manifest. Before rerunning, refresh PVC UID and writer-cessation
checks; never point it at an unverified or active writer's volume. Choose a fresh
Pod name and retain API identity/exit evidence. No existing disk is formatted or
written by this probe.

Recorded output PVC UID: `aced1509-f1cd-4c65-8716-dd46f3e37c35`.
Expected restricted SCC: `restricted-v2`.
Expected result: nonroot UID/GID, block=true, bytesRead=4096, exit 0.
This prerequisite is not a GPT/hash/handoff/consumer-boot acceptance test.

## Integrated private-source acceptance

`prepare.py` creates fresh, scoped test credentials and the immutable revision
key from the operator's existing local Quay login without printing credential
bytes. It grants only the selected tenant Secret read to the test controller.
Run it once; existing resources are not overwritten.

After publishing and anonymously pulling the worker containerDisk, provide a
values file with the stable installation ID/key, mode `vm`, ontap-san and pinned
Quay controller/appliance/builder/verifier images. Set the source allowlist to
the private Story 1.4 image. Never use the simulated kind registry pins here.

```sh
BOOTC_STORY14_VALUES=/path/to/pinned-values.json \
BOOTC_STORY14_REQUEST=story14-private-fresh-name \
BOOTC_STORY14_EVIDENCE=/path/to/fresh-evidence make test-story14
```

This creates an explicit-credential request, waits for trusted schema-v2
verification and exact original-PVC/PV handoff, then runs an external consumer
VM with only the bound original PVC as its root disk. Consumer success requires
a multi-user system serial-console marker, not merely VMI Running. The script
retains diagnostics and stops only that exact test VM after the check. This
consumer is test infrastructure and is outside product lifecycle management.

Use `request.py --credential default` with another fresh name to test direct
mutable-default consumption independently; collect population evidence with
`observe.py`. Restart/reinstall adoption and negative target outcomes require
separate recorded evidence and are not implied by a successful explicit run.
The existing kind integration suites remain simulated orchestration evidence.

For the separate legacy-default success run, create the test-only default with
`python3 test/prototype/story14/prepare.py --default-legacy-only` and set
`sourcePullSecretName: story14-default-legacy-auth` in the production values.
This creates a new mutable default; it neither copies it per attempt nor changes
or deletes another default Secret.

`adoption.py --record <observed-record.json> --values <production-values.json>
--action restart|reinstall --evidence-dir <fresh-directory>` captures exact
retained identities during an active attempt. Successful population after that
action remains a separate acceptance gate; retention alone is not success.

## Isolated negative handoff cases

The negative harness creates separate test-only controller source copies under
ignored `bin/`, substitutes only embedded guest payload files there, and publishes
separate Quay digest pins. Production has no fault-injection switch. The guest
uses disk identity guards and writes only new request-owned scratch/output.
Partial and corrupt GPT fixtures compute the hash of their actual persisted
bytes; verifier rejection is structural, not just an arbitrary hash mismatch.
Exit-mismatch emits a contradictory success record with actual exit 17.
These are synthetic invalid-output tests, not authentic conversion evidence.

For each of `partial`, `corrupt`, and `exit-mismatch`:

```sh
python3 test/prototype/story14/build_negative.py --case partial \
  --evidence-dir /path/to/fresh-build-evidence
python3 test/prototype/story14/negative.py \
  --pin /path/to/fresh-build-evidence/pin.json \
  --values /path/to/production-values.json --name story14-negative-fresh \
  --evidence-dir /path/to/fresh-case-evidence
```

Run cases sequentially, only after the previous attempt has completed temporary
cleanup. The new pin intentionally has a different embedded payload hash and must
not replace a controller responsible for an active different payload. Each case
requires positive writer cessation, the independent verifier UID, the expected
failure reason, no trusted successful result, an unbound original PVC, and owned
temporary cleanup. Failed library prime/finalizer remain retained. Restore the
production values with Helm before real default/restart success tests and at the
end of negative tests. Never point a fault payload at a successful output disk.

The additional `exit-alias` fixture retains `converterExitCode: 17` and adds
`ConverterExitCode: 0`. The closed, case-sensitive v2 decoder must reject it as
ResultInvalid before disk validation. Run it with refreshed controller/verifier
pins after any decoder correction; record pins per case, since earlier real
conversion evidence does not automatically validate a later verifier image.

If a bounded API read fails during observation, retain that failed command's
log and resume observation without redeploying or creating another attempt:

```sh
python3 test/prototype/story14/negative.py \
  --pin /path/to/original-build-evidence/pin.json \
  --values /path/to/production-values.json --name existing-request \
  --observe-only-uid EXPECTED_ORIGINAL_PVC_UID \
  --evidence-dir /path/to/fresh-resumed-evidence
```

This mode performs read-only checks for at most 30 minutes and rejects a changed
PVC UID. Record the original observation failure and resumed result separately.
