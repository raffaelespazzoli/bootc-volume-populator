---
id: 5
type: story
title: "Measure and enforce the candidate storage envelope"
parent: epic-prove-population-path
covers: [R3, R5, R9, R12]
after: [4]
hitl: true
risk: high
---

# Measure and enforce the candidate storage envelope

## Description

Extend the integrated path with measured scratch/output sizing and supported-candidate checks for volume/access modes, storage classes, selected-node propagation and two-volume topology including WaitForFirstConsumer. Measure representative conversion duration, CPU, memory and temporary storage; implement diagnostic rejection of undersized/incompatible combinations based on evidence, not compressed image size. Human platform/storage owners supply candidate classes and images. Untested combinations remain unsupported; publish candidate limitations consumed by epic 2, not an epic 4 release-support claim. Story 1.4 deliberately starts with real Block/RWO (20Gi output, 40Gi scratch); this story must investigate and validate real Filesystem conversion, verifier mapping and provider handoff rather than infer support from the retained simulated Filesystem fixture. See ../../architecture-bootc-volume-populator/vm-contracts-v2.md for the approved boundary.

## Requirements

Verify: Run the documented kind topology checks and target storage/sizing matrix with bounded waits. Record binding placement, durability, measurements and safe diagnostic failures for undersized/incompatible claims; every claimed candidate has actual passing evidence and all untested cases are labeled.

## References

- parent — _bmad-output/initiative-bootc-volume-populator/tickets/epic-prove-population-path/epic-prove-population-path.md

## Agent Record

### Identity and baseline

Codex parent with delegated implementation and four independent review lenses; GPT-6 family, exact runtime model variant unavailable. Canonical starting revision: `98de389ce2fcde12c076152771af2ea03d0d075f`. The clean-start and baseline gates passed before this ongoing build; the current changes are this build's own work. No commits or Git pushes were made.

Baseline commands and exits: [baseline evidence](../../../../../docs/story-1.5-baseline-evidence.json). Current verification: [sizing correction ledger](../../../../../docs/story-1.5-sizing-correction-evidence.json). Earlier fixed-profile results remain historical and do not establish dynamic sizing.

### Implementation and changed files

New storage-v2 admissions remove measured-source and fixed 10Gi/20Gi size restrictions. The isolated guest generates the disk manifest, compares required raw bytes with requested and discovered usable output capacity, and freezes the result before conversion. Closed result schema 3 carries planned/output bytes through the supervisor, independent GPT/hash/capacity verifier, provider and recovery state. Capacity failures retain bounded required/available diagnostics on the original PVC. Scratch is configurable; the pinned formatter checks structural feasibility before source pulls, without inventing a universal image-dependent minimum.

The implementation retains supported Trident classes, Block/Filesystem RWO output, Immediate Block scratch and WFFC output derivatives, frozen placement/identity, one writer, cessation before verification, library-owned handoff and credential isolation. Legacy/storage-v1 records retain original payload bytes and validation. The chart uses candidate.enabled and no longer requires an unused fixture image in VM mode. Tests and harness cover dynamic sizes, actual-capacity mismatch, pre-build rejection, source changes, recovery and retained evidence.

Changed/added files (77; no deleted files):

- [Makefile](../../../../../Makefile)
- [_bmad-output/initiative-bootc-volume-populator/architecture-bootc-volume-populator/architecture-bootc-volume-populator.md](../../../../../_bmad-output/initiative-bootc-volume-populator/architecture-bootc-volume-populator/architecture-bootc-volume-populator.md)
- [_bmad-output/initiative-bootc-volume-populator/architecture-bootc-volume-populator/technical-design-bootc-volume-populator.md](../../../../../_bmad-output/initiative-bootc-volume-populator/architecture-bootc-volume-populator/technical-design-bootc-volume-populator.md)
- [_bmad-output/initiative-bootc-volume-populator/architecture-bootc-volume-populator/vm-contracts-v2.md](../../../../../_bmad-output/initiative-bootc-volume-populator/architecture-bootc-volume-populator/vm-contracts-v2.md)
- [_bmad-output/initiative-bootc-volume-populator/deferred-work.md](../../../../../_bmad-output/initiative-bootc-volume-populator/deferred-work.md)
- [_bmad-output/initiative-bootc-volume-populator/sprint-status.yaml](../../../../../_bmad-output/initiative-bootc-volume-populator/sprint-status.yaml)
- [_bmad-output/initiative-bootc-volume-populator/tickets/epic-prove-population-path/tickets/story-measure-and-enforce-the-candidate-storage-envelope-plan.md](../../../../../_bmad-output/initiative-bootc-volume-populator/tickets/epic-prove-population-path/tickets/story-measure-and-enforce-the-candidate-storage-envelope-plan.md)
- [_bmad-output/initiative-bootc-volume-populator/tickets/epic-prove-population-path/tickets/story-measure-and-enforce-the-candidate-storage-envelope.md](../../../../../_bmad-output/initiative-bootc-volume-populator/tickets/epic-prove-population-path/tickets/story-measure-and-enforce-the-candidate-storage-envelope.md)
- [_bmad-output/initiative-bootc-volume-populator/walkthrough-story15-storage/walkthrough-story15-storage-log.md](../../../../../_bmad-output/initiative-bootc-volume-populator/walkthrough-story15-storage/walkthrough-story15-storage-log.md)
- [_bmad-output/initiative-bootc-volume-populator/walkthrough-story15-storage/walkthrough-story15-storage.md](../../../../../_bmad-output/initiative-bootc-volume-populator/walkthrough-story15-storage/walkthrough-story15-storage.md)
- [charts/bootc-volume-populator/templates/controller.yaml](../../../../../charts/bootc-volume-populator/templates/controller.yaml)
- [charts/bootc-volume-populator/values.schema.json](../../../../../charts/bootc-volume-populator/values.schema.json)
- [charts/bootc-volume-populator/values.yaml](../../../../../charts/bootc-volume-populator/values.yaml)
- [cmd/controller/main.go](../../../../../cmd/controller/main.go)
- [cmd/controller/main_test.go](../../../../../cmd/controller/main_test.go)
- [cmd/verifier/main.go](../../../../../cmd/verifier/main.go)
- [cmd/verifier/main_test.go](../../../../../cmd/verifier/main_test.go)
- [docs/story-1.5-baseline-evidence.json](../../../../../docs/story-1.5-baseline-evidence.json)
- [docs/story-1.5-evidence.md](../../../../../docs/story-1.5-evidence.md)
- [docs/story-1.5-final-evidence.json](../../../../../docs/story-1.5-final-evidence.json)
- [docs/story-1.5-implementation-evidence.json](../../../../../docs/story-1.5-implementation-evidence.json)
- [docs/story-1.5-prerequisite-evidence.json](../../../../../docs/story-1.5-prerequisite-evidence.json)
- [docs/story-1.5-sizing-correction-evidence.json](../../../../../docs/story-1.5-sizing-correction-evidence.json)
- [internal/protocol/vm.go](../../../../../internal/protocol/vm.go)
- [internal/protocol/vm_test.go](../../../../../internal/protocol/vm_test.go)
- [internal/provider/provider.go](../../../../../internal/provider/provider.go)
- [internal/provider/recovery.go](../../../../../internal/provider/recovery.go)
- [internal/provider/storage.go](../../../../../internal/provider/storage.go)
- [internal/provider/storage_test.go](../../../../../internal/provider/storage_test.go)
- [internal/provider/vm.go](../../../../../internal/provider/vm.go)
- [internal/provider/vm_test.go](../../../../../internal/provider/vm_test.go)
- [internal/source/reference.go](../../../../../internal/source/reference.go)
- [internal/source/reference_test.go](../../../../../internal/source/reference_test.go)
- [internal/state/store.go](../../../../../internal/state/store.go)
- [internal/state/vm.go](../../../../../internal/state/vm.go)
- [internal/state/vm_test.go](../../../../../internal/state/vm_test.go)
- [internal/storage/profile.go](../../../../../internal/storage/profile.go)
- [internal/storage/profile_test.go](../../../../../internal/storage/profile_test.go)
- [internal/verify/disk.go](../../../../../internal/verify/disk.go)
- [internal/verify/disk_test.go](../../../../../internal/verify/disk_test.go)
- [internal/worker/payload-legacy/convert.py](../../../../../internal/worker/payload-legacy/convert.py)
- [internal/worker/payload-legacy/disk_guard.py](../../../../../internal/worker/payload-legacy/disk_guard.py)
- [internal/worker/payload-legacy/supervisor.py](../../../../../internal/worker/payload-legacy/supervisor.py)
- [internal/worker/payload-legacy/verify_disk.py](../../../../../internal/worker/payload-legacy/verify_disk.py)
- [internal/worker/payload-storage-v1/convert.py](../../../../../internal/worker/payload-storage-v1/convert.py)
- [internal/worker/payload-storage-v1/disk_guard.py](../../../../../internal/worker/payload-storage-v1/disk_guard.py)
- [internal/worker/payload-storage-v1/measure.py](../../../../../internal/worker/payload-storage-v1/measure.py)
- [internal/worker/payload-storage-v1/sizing.py](../../../../../internal/worker/payload-storage-v1/sizing.py)
- [internal/worker/payload-storage-v1/supervisor.py](../../../../../internal/worker/payload-storage-v1/supervisor.py)
- [internal/worker/payload-storage-v1/verify_disk.py](../../../../../internal/worker/payload-storage-v1/verify_disk.py)
- [internal/worker/payload/convert.py](../../../../../internal/worker/payload/convert.py)
- [internal/worker/payload/disk_guard.py](../../../../../internal/worker/payload/disk_guard.py)
- [internal/worker/payload/measure.py](../../../../../internal/worker/payload/measure.py)
- [internal/worker/payload/sizing.py](../../../../../internal/worker/payload/sizing.py)
- [internal/worker/payload/supervisor.py](../../../../../internal/worker/payload/supervisor.py)
- [internal/worker/payload/verify_disk.py](../../../../../internal/worker/payload/verify_disk.py)
- [internal/worker/vm.go](../../../../../internal/worker/vm.go)
- [internal/worker/vm_test.go](../../../../../internal/worker/vm_test.go)
- [test/helm/render.sh](../../../../../test/helm/render.sh)
- [test/images/bootc-sizing/Containerfile](../../../../../test/images/bootc-sizing/Containerfile)
- [test/images/bootc-sizing/config.json](../../../../../test/images/bootc-sizing/config.json)
- [test/prototype/story15/README.md](../../../../../test/prototype/story15/README.md)
- [test/prototype/story15/adopt.py](../../../../../test/prototype/story15/adopt.py)
- [test/prototype/story15/audit.py](../../../../../test/prototype/story15/audit.py)
- [test/prototype/story15/boot.py](../../../../../test/prototype/story15/boot.py)
- [test/prototype/story15/guest-measure.py](../../../../../test/prototype/story15/guest-measure.py)
- [test/prototype/story15/guest-plan.py](../../../../../test/prototype/story15/guest-plan.py)
- [test/prototype/story15/legacy.py](../../../../../test/prototype/story15/legacy.py)
- [test/prototype/story15/matrix.py](../../../../../test/prototype/story15/matrix.py)
- [test/prototype/story15/observe.py](../../../../../test/prototype/story15/observe.py)
- [test/prototype/story15/probe.py](../../../../../test/prototype/story15/probe.py)
- [test/prototype/story15/read.py](../../../../../test/prototype/story15/read.py)
- [test/prototype/test_dynamic_convert.py](../../../../../test/prototype/test_dynamic_convert.py)
- [test/prototype/test_storage_sizing.py](../../../../../test/prototype/test_storage_sizing.py)
- [test/prototype/test_story15_matrix.py](../../../../../test/prototype/test_story15_matrix.py)
- [test/prototype/test_story15_probes.py](../../../../../test/prototype/test_story15_probes.py)
- [test/prototype/test_vm_v2_payload.py](../../../../../test/prototype/test_vm_v2_payload.py)

### Decisions and deviations

The user rejected the initial exact measured-profile interpretation during walkthrough Block 3 and authorized the correction recorded in the plan amendment. A successful 10Gi/20Gi/40Gi experiment does not establish a minimum or maximum. New attempts therefore use dynamically generated raw size; the old constants remain only for defaults/historical compatibility where applicable.

Controller-side OCI manifest retrieval cannot establish authoritative raw disk size: the pinned builder needs local source contents/configuration. Planning remains in the isolated VM before conversion; no tenant image execution was added to the controller and no pre-VM capacity proof is claimed. Requested capacity and actual usable destination capacity are both enforced. No universal filesystem-overhead subtraction is used.

The live custom source derives from the existing anonymously public Fedora test image and adds only public root-size configuration. Publication was initially rejected by automatic review, then permitted after exact-base/public-content verification. No credentials or user output disks were published. Tooling/appliance/resource limits and etl7 namespaces remain the recorded baseline; Filesystem output uses ontap-nas and Block output/scratch use ontap-san.

### Validation

Local and regression verification passed. On 2026-11-11, all four positive cases and both negative cases completed, accepted settings were restored, and the final 18-request state audit passed. The Filesystem/WFFC case was repeated with a fresh request to replace evidence lost during the earlier API outage; its original successful output remains preserved.

- Full `make test` passed: 125 Python tests and Go race tests. The next formatting gate found import grouping in two test files; goimports corrected only imports, and formatting/vet/lint/generation/build/Helm render checks then passed.
- `make test-api test-integration test-credentials helm-test` passed. After the final chart-only correction, render assertions and a fresh complete `make helm-test` also passed.
- The first dynamic matrix observer exited after an API read timeout; the request itself succeeded. Observation resumed with exact retained identities and preserved the first failure log. A bounded read-only retry fix passed 15 focused tests; mutations remain unretried.
- The real planning-only etl7 probe generated 14,487,126,016 raw bytes for the customized source; it is distinct from conversion/handoff evidence.
- All 12 retained completed legacy/storage-v1 records preserved request/input/attempt/budget/result and original PVC/PV identities. The legacy check and dynamic in-flight controller replacement with admission disabled passed; accepted defaults were restored.
- Fully completed new target matrix rows currently recorded: 4 of 4. Each completed row includes independent persisted verification, original-claim handoff, sampled resources and external consumer boot/cessation. The correction ledger is authoritative for current rows and negative-case outcomes.

Exact commands, exits, image pins, paths and limitations are in the correction ledger; simulated kind evidence remains distinct from real etl7 conversion. No target pass is inferred from source code or fixture tests.

### Review and dispositions

Blind-hunter, edge-case-hunter, verification-gap and intent-alignment lenses reviewed the correction. Every finding and parent follow-up is classified in the plan. Fixes include full-width GPT backup addressing, dynamic failure diagnostics, formatter dry-run, positive pre-build rejection markers, conversion ordering, rendered userdata, independent backing-capacity tests, adoption flags, chart fixture-mode conditional and stale wording. Parent inspected the corrections. The initial fixed-profile intent rejection is superseded by the user's explicit sizing clarification.

### Remaining risks and deferred work

The deferred ledger records generic subprocess ENOSPC diagnosis, a possible fast-verifier evidence capture race, and optional startup scratch-class lookup requiring restart after transient failure. All remain fail-closed; none establishes broader support. Signed-integer/sector representation, physical capacity, configured scratch, pinned builder compatibility, resources and execution deadlines remain real constraints, not a hardcoded image-size policy ceiling. Resource samples are lower bounds on peaks and do not promise performance or universal minima. General retries/reopening, arbitrary storage topology and release support remain deferred.

### Completion notes

All seven walkthrough blocks were explicitly accepted on 2026-11-11; the user completed the walkthrough and authorized committing everything. Story 1.5 is built with all required execution checks passed. The later commit authorization supersedes the earlier no-agent-commit restriction. Delivery includes the separate Story 1.13 design and successful focused appliance-pull probe, without treating those as a completed production refactor. The ticket-board-derived sprint mirror is synchronized. Historical evidence retains the original uncommitted baseline and interrupted observations.
