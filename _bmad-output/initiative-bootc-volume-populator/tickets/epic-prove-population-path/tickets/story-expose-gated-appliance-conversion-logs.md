---
id: 16
type: story
title: "Expose gated appliance conversion logs"
parent: epic-prove-population-path
covers: [R9, R12]
after: [15]
hitl: false
risk: medium
---

# Expose gated appliance conversion logs

## Description

After Story 1.15, add an installation-scoped logLevel (Helm/controller → frozen per attempt on the worker/guest config). Default keeps today's safe serial allowlist and adds the missing builder-load stage. logLevel=debug disables the launcher diagnosticWriter filter and redirects guest conversion subprocess stderr (and non-captured build output) to the serial console that already reaches the appliance Pod stdout, accepting possible credential or registry leakage in that mode. Never expose logLevel on BootcImage or other user request fields. Document the debug risk and how to collect oc logs from the worker Pod.

## Requirements

Verify: Unit tests prove default filtering still drops arbitrary serial lines while emitting stages including builder-load, and debug passes through representative builder/planner text. A kind or etl7 conversion with default logLevel shows builder-load in worker logs without raw image-builder stderr; the same path with debug shows planner/builder failure detail in the appliance container log. Confirm logLevel cannot be set from BootcImage and that credentials are not required to appear in default-mode logs.

## References

- parent — _bmad-output/initiative-bootc-volume-populator/tickets/epic-prove-population-path/epic-prove-population-path.md

## Notes

- Decision: 2026-12-08 — **CUT / partial keep.** Keep installation-scoped `logLevel` and BootcImage non-exposure. Appliance serial/guest diagnostic plumbing is historical under full container-worker adopt; living debug/default filtering rebinds to operator-namespace worker Pod logs in adopt/integration follow-ups.

## Agent Record

### Identity and baseline

Auto (Composer) via `/bmad-build story 1.16`. Canonical baseline Git revision: `932e891a71eece57ff3243ba3fdd9e9fe0eda360` (clean-start gate). HEAD remains that revision; all implementation is uncommitted. Implementation subagent [Implement story 1.16](9cc6ae92-a9a0-4287-ad04-e08c8d2458f7) (Grok after GPT-5.4 weekly limit). No commits or pushes.

### Implementation summary

Added installation-scoped Helm `logLevel` (`info` default / `debug`) through controller → frozen `ApplianceInvocation` → guest Config schemaVersion 4. Default allowlist includes `builder-load`; debug disables serial filter and tees planner/build stderr to appliance Pod stdout. Documented debug credential leak risk and worker Pod log collection in `docs/diagnostics.md`. BootcImage remains `image` + optional `pullSecretRef` only.

### Changed, added and deleted files

Modified: `internal/appliance/{config,diagnostics,guest,launcher,process}.go` (+ tests); `internal/state/appliance.go` (+ `appliance_test.go`); `internal/worker/appliance.go`; `internal/command/controller.go`; `internal/provider/appliance_test.go`; `charts/bootc-volume-populator/{values.yaml,values.schema.json,templates/controller.yaml}`; `test/helm/render.sh`; `test/prototype/story113/probe.py`; `docs/diagnostics.md`; plan + sprint-status. Added: `api/v1alpha1/bootcimage_types_test.go`, `internal/command/loglevel_test.go`. Deleted: none.

### Decisions and deviations

Guest Config bumps to schemaVersion 4 requiring `logLevel` with no missing→info fallback (user 1.C). Live proof on etl7 (user 2.A), not kind fixture. Appliance disk reused prior accepted qcow2 with new guest/launcher binaries (not a fresh `cloud-release.py` package). Kind retries needed `BOOTC_FIXTURE_WAIT_SECONDS=600` under fixture backlog. After reboot, refreshed kind registry IP before final kind suites. Info etl7 conversion not waited to handoff; log ACs met mid-convert.

### Baseline and final verification

Baseline: local + kind on `bootc-story115-baseline` exit 0 — `/tmp/bootc-story116-baseline-20261202T195839Z/`.

Final: local exit 0 (`/tmp/bootc-story116-final-resume-local.log`); kind exit 0 with waits 600 (`/tmp/bootc-story116-final-resume2-*/cluster.log`); etl7 info/debug evidence `/tmp/bootc-story116-etl7/`; diff `/tmp/bootc-story116-impl-final.diff`.

### Review findings and dispositions

Quick lens [Quick review Story 1.16](19dd9eb3-b78d-45c5-9d3c-e32014991cc5): (1) false — debug unbound serial matches Intent unfiltered passthrough; (2) false — credential leak in debug is the approved story exception, documented; (3) medium→patch — `validateAppliance` now requires `info`|`debug`. No deferred review findings. No intent_gap/bad_plan loopback.

### Risks, blockers and deferred work

None blocking. Debug mode emits kernel/boot text by design. Kind remains fixture-simulated for conversion serial text; etl7 carries the live builder-load/debug proof. Host reboot required registry-IP refresh for kind fixture recovery.

### Completion notes

Plan status `built`. Uncommitted; awaiting user review and commit. Sprint mirror updated for story 1.16 `built`.
