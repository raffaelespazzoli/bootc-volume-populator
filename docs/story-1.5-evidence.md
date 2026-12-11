# Story 1.5 candidate storage evidence

Status: dynamic sizing correction and all final execution checks passed; all seven walkthrough blocks accepted. Earlier sections below retain historical fixed-profile evidence; current results are in the final dynamic-sizing section. No release-support claim is made.

The run began at `98de389ce2fcde12c076152771af2ea03d0d075f` after the
clean-start and baseline gates recorded in `story-1.5-baseline-evidence.json`.
No Git commits or pushes are authorized. Controller/verifier test images use the existing Quay repositories. The additional public sizing fixture was approved by automatic review after its exact public base and COPY-only additions were verified; no credentials or user output disks were published.
Exact prerequisite commands, pins and exits
are recorded in `story-1.5-prerequisite-evidence.json`.

## Filesystem mapping and restricted access

On etl7, a fresh 20Gi `ontap-nas` Filesystem/RWO PVC exposed a
21,474,443,264-byte disk through the pinned worker appliance. The difference
from the requested 21,474,836,480 bytes was 393,216 bytes. This is one observed
geometry at these pins, not a universal filesystem overhead bound.

After the exact probe VM stopped and its VMI/launcher reached Succeeded, a
token-free restricted-v2 Pod opened `/output/disk.img` with
`O_RDONLY|O_NOFOLLOW`. It observed a regular file of the same size, mode 0644,
owner/group 107:107; admission ran the reader as UID 1001350000. The 4096-byte
read succeeded with exit zero. No SCC or privilege change was needed. This
small read establishes access, not full raw-disk verification.

Evidence: `/tmp/story15-probe-fs-20261110/`, including VM/VMI/Pod/PVC identities,
terminal observations, and the restricted read Pod/result.

## Manifest planning

The first invocation reused `build --cache` with the `manifest` subcommand and
exited 1. A fresh diagnostic probe confirmed that the pinned binary rejects
`--cache`; its `manifest --help` exited zero and advertised `--rpmmd-cache`,
`--bootc-ref`, and `--bootc-default-fs`. Removing the build execution cache and
output-directory arguments made manifest generation succeed. Both failures and
all storage were retained; no failed planning probe executed conversion.

The pinned manifest uses schema version `"2"` and an `org.osbuild.truncate`
stage with `filename: "disk.raw"` and decimal-string size. In the measured
Filesystem guest, planning produced **10,737,418,240 logical raw bytes** before
build. The probe accepted only that exact size and checked it against the
observed output device capacity before executing the original build command.
Registry compressed bytes were not used. Pulling and inspecting the image took
place inside the isolated guest.

The earlier corrected planning-only command completed in 137.952 seconds,
including source/builder pulls; that is not conversion duration. Evidence:
`/tmp/story15-probe-plan-20261110/`, `/tmp/story15-probe-plan2-20261110/`,
`/tmp/story15-probe-plan3-20261110/`, and
`/tmp/story15-probe-measure-20261110/progress.txt`.

Reference semantics: [Image Builder manifest command](https://osbuild.org/docs/developer-guide/projects/image-builder/usage/)
and [osbuild truncate schema](https://raw.githubusercontent.com/osbuild/osbuild/main/stages/org.osbuild.truncate.meta.json).
Actual pinned tool observations above establish this candidate's command/schema.

## Measured candidate and remaining gates

The real Filesystem conversion and guest readback completed with exit zero.
Planned and actual raw bytes both equal 10,737,418,240; elapsed guest work was
860.276 seconds against the unchanged 3600-second deadline. Across 853 one-second
samples, peak scratch allocation was 9,069,174,784 bytes on a
42,880,466,944-byte scratch filesystem, and peak guest memory used was
1,437,847,552 bytes. Aggregate CPU non-idle fraction was 0.233614 (idle/iowait
excluded; steal included). Sparse allocation explains why allocated scratch use
can be below the logical 10Gi raw size; do not use it to infer raw capacity.

The independent restricted reader then passed GPT/CRC/protective-MBR checks and
SHA-256 over all 10Gi, matching the guest checksum
`ff870565d3bb6f6aff80fa432e23a64c2905f542cbaf4d89a381293d0f497496`.
It exited zero after 246.363 seconds within its unchanged 900-second bound.
Observed scratch filesystem capacity minus sampled peak allocation was
33,811,292,160 bytes. Configured 8Gi guest memory minus the sampled used peak was
7,152,087,040 bytes; this is a configured-budget comparison, not measured
MemAvailable, since guest-reserved memory is not separately recorded.

Production admission and verification changes passed the initial real matrix at
`/tmp/story15-matrix-c1-20261110/`. All four output/binding combinations passed
independent verification, original-claim PVC/PV UID handoff, external boot and
UID-checked consumer shutdown. Both WFFC cases used the selected node
`dl380g9-8.etl7.ocp.rht-labs.com`; original/scratch PVCs and worker/verifier Pods
agreed. This does not establish other node/topology combinations.

Local unit/race/static/build/generation/Helm checks passed with 112 Python tests;
API, kind integration, the credential matrix, and Helm lifecycle checks also
passed. At that initial handoff, post-review reruns and walkthrough remained
required; final verification is now recorded below. Exact commands, exits, pins, retained failures and four-row acceptance
traceability are in `story-1.5-implementation-evidence.json`.

Resource samples use one-second intervals. Sampled maxima are lower bounds on
true peaks; guest memory/CPU include activity beyond the builder process. No
scratch minimum or resource-headroom claim is established from this single candidate beyond its retained 40Gi policy; no smaller scratch profile is inferred
from the observed allocation peak. The probes retain existing four guest CPUs, 8Gi guest
memory, 16Gi launcher memory limit and a 3600-second guest execution deadline.

The standalone converted Filesystem disk also passed external consumer boot to
Multi-User System. The consumer was then stopped with exact VM/VMI/launcher UID
checks; VMI and launcher removal were observed. Evidence is retained under
`/tmp/story15-probe-measure-20261110/consumer/`. This is a direct probe PVC, so
original-claim handoff and the integrated matrix remain separate gates.


## Initial integrated target results

Every row used 20Gi requested output, 40Gi Block scratch, and 10Gi planned and
independently verified raw bytes. Filesystem guest/file capacity was exactly
21,474,443,264 bytes; Block capacity was 21,474,836,480 bytes. The controller pin
was `sha256:08075b19b894cc6e0cee66388b641d6c25518f2196fee5468d005d3b90ec12dd`
and verifier pin was
`sha256:1bff14839f79b88734d29b611bd07a9b103d9050a17a4bfc0ed97dd8b24a6153`;
full Quay references and unchanged builder/appliance/source pins are in the JSON.

| Case | Guest seconds | Samples | Scratch peak bytes | Memory used peak bytes | CPU non-idle fraction |
| --- | ---: | ---: | ---: | ---: | ---: |
| block-immediate | 693.268 | 693 | 9063456768 | 1359646720 | 0.270023 |
| filesystem-immediate | 882.912 | 875 | 9066545152 | 1425031168 | 0.226487 |
| block-wffc | 689.916 | 690 | 9062981632 | 1475284992 | 0.268019 |
| filesystem-wffc | 895.857 | 880 | 9062981632 | 1399279616 | 0.2266 |

All four measurements reported no sampling errors. Reported scratch filesystem
capacity was 42,880,466,944 bytes; subtracting the sampled peaks gives observed
headroom, not a guaranteed minimum free-space bound or a smaller supported policy.
Resources and deadlines were not increased.

The 8Gi output and 8Gi configured scratch negatives reported required/available
bytes of 20Gi/8Gi and 40Gi/8Gi respectively. Disabled sizing reported
`UnsupportedConfiguration`. Each consumed one attempt, left the original claim
unbound, and created no worker VM/Pod or scratch PVC; failed primes remain retained.
Candidate defaults were restored and the replacement leader was confirmed.
Successful requests completed temporary worker/credential/scratch cleanup, while
all seven request budgets, invocations and results remained unchanged.

Changed-default in-flight adoption passed with the full cycle and next-attempt
sequence compared and a fresh exact-request projection event from the replacement
leader (`/tmp/story15-adoption-c2-20261110/`). The earlier c1 helper only observed a
leader transition and selected frozen fields; it is explicitly limited evidence.
Legacy v2 accepted input/invocation/budget/result and completed binding also stayed
unchanged (`/tmp/story15-legacy-c1-20261110/`); that check claims no new raw read.

The initial matrix was supplemented by the current retained-evidence audits.
The final harness now invokes those audits directly; the post-review
matrix below ran the final harness and final artifact pins from fresh identities.


## Final verification after review fixes

All final suites passed: 118 Python tests; Go race tests; formatting, vet, lint,
generation consistency, build and Helm render checks; API/kind integration,
credential rotation/isolation and Helm upgrade/uninstall/reinstall lifecycle.
The real etl7 final matrix passed all four positive cases and three rejection
cases, including the strengthened identity, cessation, scoped Secret absence and
configuration-restoration audits. Fresh in-flight adoption and legacy preservation
checks also passed. All seven durable records and completed cleanup survived the
restored candidate controller. Exact commands, exits, final pins, identities and
measurements are in [the final evidence ledger](story-1.5-final-evidence.json).

| Final case | Guest seconds | Scratch sampled peak bytes | Memory sampled peak bytes |
| --- | ---: | ---: | ---: |
| block-immediate | 679.907 | 9070960640 | 1392734208 |
| filesystem-immediate | 1851.598 | 9064755200 | 1369112576 |
| block-wffc | 703.879 | 9062985728 | 1369559040 |
| filesystem-wffc | 879.191 | 9064325120 | 1497493504 |

Filesystem/Immediate took approximately 31 minutes, materially longer than the
initial run, but passed the original 3600-second guest and 900-second verifier
bounds. Its launcher was Running, Ready and unpaused during the slow write.
These samples do not promise throughput or smaller capacity/resource requirements.

Independent review corrections cover optional startup lookup/recovery isolation,
nonblocking unsafe-file rejection, exact Block PV capacity, failure-safe test
configuration restoration, evidence identity/cessation checks and missing tests.
Two limitations remain recorded in the initiative deferred-work ledger: pre-existing
subprocess ENOSPC failures may report generic ConversionFailed, and a possible
fast-verifier evidence polling race remains unverified. Both preserve fail-closed
population behavior. Human walkthrough is the remaining review gate; all changes
are uncommitted and HEAD remains the original baseline.

## Dynamic sizing correction

New attempts accept customized bootc sources without a measured-source allowlist or fixed 10Gi/20Gi size policy. The guest generates the osbuild disk manifest before conversion, freezes its required raw bytes, and requires them to fit both the requested PVC capacity and discovered usable destination capacity. The produced artifact must match that per-attempt plan; independent GPT/hash and backing-capacity verification precedes handoff. Legacy/storage-v1 records keep their original payloads and sizing semantics.

OCI registry manifest retrieval does not establish raw disk size: the pinned planner needs locally pulled source contents/configuration. No image execution was moved into the controller and no pre-VM capacity proof is claimed. Filesystem overhead is discovered, never extrapolated from the one earlier 393216-byte observation. Scratch remains configurable; the pinned formatter dry-run precedes source pulls, and actual exhaustion fails without claiming a universal minimum.

The [public sizing fixture](https://github.com/raffaelespazzoli/bootc-volume-populator/blob/master/test/images/bootc-sizing/Containerfile) adds a 12Gi root filesystem minimum to the recorded public Fedora source. A real isolated planning probe returned **14,487,126,016 raw bytes** (about 13.49Gi), including the complete disk layout. This is the required size used by the new live matrix, not an assumption from compressed image bytes or the root setting alone.

Current fully completed live rows:

| Case | PVC request | Planned and verified raw bytes | Observed usable bytes | Guest seconds | Result |
| --- | --- | --- | --- | --- | --- |
| block-immediate | 20Gi | 14487126016 | 21474836480 | 763.728 | Passed |
| filesystem-immediate | 30Gi | 14487126016 | 32211927040 | 1064.016 | Passed |
| block-wffc | 20Gi | 14487126016 | 21474836480 | 774.441 | Passed |
| filesystem-wffc | 30Gi | 14487126016 | 32211861504 | 1021.235 | Passed |

Every completed row includes original PVC/PV UID handoff, independent persisted verification, bounded resource samples and external consumer boot/cessation. These samples do not establish performance guarantees or universal resource minima.

The original dynamic matrix observer exited after an API read timeout during Filesystem verification. Exact retained identities were used to resume; the passed Block conversion was not repeated. Read-only observation now retries three times within bounded timeouts; mutation calls remain unretried. The original exit and resumed outcome remain separately recorded.

The updated harness supports `BOOTC_STORY15_SOURCE` and per-row output-size overrides; defaults are 20Gi Block and 30Gi Filesystem. Its negatives are a guest-planned insufficient-capacity failure before build and disabled new admission. The old 8Gi scratch minimum/source-allowlist negatives are historical. Capacity diagnostics expose bounded required/available bytes, and positive planning/rejection markers establish pre-build failure. WFFC applies to output, with Immediate ontap-san Block scratch.

Full local/race/static/generation/build checks, API/kind/credential checks and the final Helm lifecycle passed. The real in-flight admission-disabled adoption check passed and restored defaults. All 12 completed legacy/storage-v1 records preserved inputs, attempts, budgets, results and PVC/PV identities. The four-row target matrix, both negative cases, restoration and final state audits passed.

Exact commands, exits, pins, identities and retained evidence are in [the correction ledger](story-1.5-sizing-correction-evidence.json). Remaining limitations include generic subprocess ENOSPC diagnosis, a possible fast-verifier evidence polling race, and startup prerequisite lookup requiring restart after a transient failure. The user accepted all seven walkthrough blocks and explicitly authorized committing everything on 2026-11-11.

### Final continuation on 2026-11-11

The original Filesystem/WFFC request succeeded during the API outage, but its final measurement and verifier-placement evidence could not be recovered after cleanup. Its output was preserved and only that row was repeated with a fresh request. The repeated row passed every acceptance check. The 1Gi request failed with `InsufficientCapacity` after planning and before `build-started` or output writing; the disabled-admission request failed with `UnsupportedConfiguration` without worker/scratch/credential resources. Both original negative PVCs remained unbound. Accepted Helm settings were restored and the final state audit passed. No production changes were made during this continuation, so previously passed local and cluster regression suites were not repeated.
