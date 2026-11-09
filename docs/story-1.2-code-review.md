# Story 1.2 code review — 2026-11-08

Initial review: four independent lenses completed with 14 patch findings (13 medium, one low); no decision-needed, deferred or rejected findings. The findings below describe the pre-fix code. See remediation results at the end.

## Scope and evidence limits

- Bounded real VM conversion and fresh-storage retry align with Story 1.2; production VM adapter, bootc-built appliance pipeline, consumer OS boot and broader integration remain separate scope.
- Captured etl7 evidence includes quay.io/akalenyu/virt-launcher:test-symlink-v2 and kubevirt-controller SCC; this is proof on that recorded platform configuration, not an untouched stock installation. No causal effect of the custom launcher was established.
- No tests or live experiments were rerun by this inspection-only review. Prior passing results remain evidence; review findings are additional open action items.

## Actionable findings

### F1 — Ambiguous VM creation escapes recovery (medium)

An API create can succeed while the client times out. Creation is outside observation try/finally, so the harness can leave a running VM without recorded UID or halt/capture evidence. The guest runtime bound limits duration, but does not recover host ownership.

Locations: hack/prototype/vm/experiment.py:286.
Sources: blind-hunter; raw findings: R1.

### F2 — Runtime VMI/launcher constraints are not checked (medium)

VM template constraints are checked; instantiated VMI and launcher specs are only saved. Runtime admission can differ from the reviewed profile without the harness rejecting the run. Validate the approved runtime constraints, preserving explicitly permitted KubeVirt platform behavior rather than applying Pod-worker restrictions indiscriminately.

Locations: hack/prototype/vm/experiment.py:325.
Sources: blind-hunter; raw findings: R2.

### F3 — Success precedes launcher termination (medium)

Succeeded VMI and guest result suffice for result.json, even if launcher remains Running. render-verifier.py:41-43 then rejects the saved success evidence until a live refresh. Wait for the owned launcher terminal state before final success capture.

Locations: hack/prototype/vm/experiment.py:351.
Sources: blind-hunter; raw findings: R3.

### F4 — VM platform discovery does not enforce preflight (medium)

ClusterVersion and StorageClass are saved but their compatibility values are not checked, and Virtualization version is not validated. The etl7 context name alone cannot enforce the selected 4.22/ontap-san experiment prerequisites.

Locations: hack/prototype/vm/experiment.py:272.
Sources: blind-hunter; raw findings: R4.

### F5 — Serial tail overwrites bootstrap evidence (medium)

console.log is overwritten with the newest 1 MiB, discarding early package inventory/commands in a sufficiently verbose build. console_delta prints progress but does not retain a complete local evidence stream. Preserve incremental bounded chunks or durable bootstrap inventory and record gaps.

Locations: hack/prototype/vm/experiment.py:340.
Sources: blind-hunter; raw findings: R5.

### F6 — Diagnostic capture stops at first failed API read (medium)

capture() unconditionally runs in finally and stops on its first error, so later resources are never attempted. A halt error also replaces the top-level error. Python retains chained exception context, so the original exception is not wholly erased; independent best-effort capture and explicit failure records are still missing.

Locations: hack/prototype/vm/experiment.py:363.
Sources: blind-hunter; raw findings: R6.

### F7 — Writer-side verifier only checks backup GPT signature (medium)

A backup header/table with the EFI PART signature but corrupt CRC or inconsistent contents passes inspect(); hashing the same artifact does not establish valid GPT redundancy. The separate VM reader has stronger checks, but writer and legacy Pod remount paths do not.

Locations: hack/prototype/verify-disk.py:56.
Sources: blind-hunter; raw findings: R7.

### F8 — Overlapping GPT partitions are accepted (medium)

Partition ranges are individually within usable bounds but never compared with each other. CRC-valid overlapping layouts pass both structural probes and can be reported as verified. Add interval overlap checks; this remains integrity validation, not a bootability claim.

Locations: hack/prototype/vm/guest-verify.py:86.
Sources: blind-hunter; raw findings: R8.

### F9 — Missing-namespace creation path is unreachable (medium)

Initial namespace GET precedes the run-mode creation branch at 323-327. A fresh namespace fails before that branch can create it. Establish the namespace first for run mode, then read its allocated MCS. The approved working namespace is fetched before the later missing-namespace creation path, preventing clean-environment use. Same verified root cause as R9.

Locations: hack/prototype/harness.py:304, hack/prototype/harness.py:303.
Sources: blind-hunter+edge-case-hunter; raw findings: R9, R11.

### F10 — Registry allowlist dot is a regex wildcard (medium)

The quay.io regex leaves the dot unescaped in both VM and Pod harness validators (harness.py:42). Non-approved strings such as quayxio pass the intended registry allowlist; downstream resolution may fail or resolve elsewhere. Escape the literal hostname dot; do not characterize this as a proven exploitation of a different registry.

Locations: hack/prototype/vm/experiment.py:27.
Sources: edge-case-hunter; raw findings: R12.

### F11 — GPT table allocation is not bounded (medium)

entry_size has alignment/minimum checks but no upper bound; count*entry_size is read in one allocation. A checksum-valid large table inside disk bounds can exhaust memory. Cap shape/read size as the independent VM verifier already does.

Locations: hack/prototype/verify-disk.py:40.
Sources: edge-case-hunter; raw findings: R13.

### F12 — VM safety suites are omitted from normal discovery (medium)

Discovery matches test_*.py; vm-harness.py, vm-verifier.py and vm-partial.py are excluded. Existing individual runs prove the recorded execution, but a future safety regression can pass this runner and CI. CI file is .github/workflows/ci.yml (reviewer said .yaml); inspection confirms it runs only the Go checks. Integrate the VM suites into normal automated offline checks.

Locations: test/prototype/converter-harness.sh:4.
Sources: verification-gap; raw findings: R14.

### F13 — Callback/observer same-request serialization lacks regression (medium)

Lock primitive tests use literal same; unrelated progress test does not overlap a real callback with same-request reconciliation. Different key derivations could diverge without tests failing. Add deterministic channel-controlled callback/observer overlap coverage. This is a test gap, not a demonstrated current locking bug.

Locations: internal/provider/observer_test.go:163.
Sources: verification-gap; raw findings: R15.

### F14 — Current reports contradict passing Helm evidence (low)

Current-status prose still calls the Helm lifecycle unresolved despite observer-helm-evidence.json and final story record reporting a pass. Update the current summary and retain old failures as explicitly historical. This report also says Helm verification remains outstanding. Together with vm-worker-feasibility.md:50 it conflicts with the final passing evidence; same stale-status root cause as R10.

Locations: docs/vm-worker-feasibility.md:50, docs/vm-interruption-retry.md:24.
Sources: blind-hunter+intent-alignment; raw findings: R10, R16.

## Traceability

Every raw finding R1–R16 is retained in the temporary triage record `/tmp/story12-review-mcp1t087/triage.json`; R9/R11 and R10/R16 share root causes and are grouped above. The report preserves all actionable outcomes. No reviewers found a current observer lock-key mismatch; F13 requests a missing regression test.

## Remediation — 2026-11-08

All 14 fixes are implemented and independently inspected without further actionable findings. Final local checks pass, including 65 offline Python tests and the Go race suite. Live lifecycle results are recorded in [review-fix evidence](story-1.2-review-fixes-evidence.json).

| Findings | Resolution | Regression coverage |
| --- | --- | --- |
| F1 | Per-invocation create token, refusal to adopt existing/foreign objects, recovery of a lost create response and UID-bound halt under outer exception handling. | `test_vm_review.py`: lost response recovery, collision rejection and preserved original error. |
| F2 | Validate actual VMI/launcher constraints against the recorded non-root KubeVirt profile, preserving only documented platform exceptions. | Recorded successful objects accepted; injected mounts, tokens, privileges, capabilities, ownership and CPU-limit changes rejected. |
| F3 | Require the recorded launcher to reach Succeeded before final result publication. | Delayed launcher termination cannot publish success early. |
| F4 | Enforce completed OpenShift/Virtualization 4.22, amd64 and Trident checks before resource creation. | Unsupported version, incomplete rollout, wrong provisioner and missing platform evidence rejected. |
| F5 | Append incremental console history, record missing-overlap gaps and stop at a bounded archive size. | Rollover retains bootstrap inventory and identifies gaps; overflow cannot silently truncate evidence. |
| F6 | Capture each resource independently and record diagnostic/halt errors without replacing the operational exception. | Partial capture and failed halt retain primary failure. |
| F7, F8, F11 | Both standalone verifiers validate both GPT copies, compare table identity/content, reject overlapping ranges and cap each table read at 16 MiB. | Seven malformed-artifact regressions run against both verifiers, including pre-read allocation rejection. |
| F9 | Run-mode target preflight precedes namespace creation; MCS is read afterward with bounded allocation wait. Other modes remain read-only. | Fresh/existing namespaces and missing MCS allocation. |
| F10 | Escape the literal dot in both Quay hostname allowlists. | Alternate hostname strings rejected in both harnesses. |
| F12 | Rename VM tests to discoverable `test_vm_*.py`, fix imports/docs, run prototype suite from `make test`, install pinned PyYAML in CI. | Unified runner discovers and passes all 65 tests. |
| F13 | Channel-controlled real callback and same-request observer test, with interception outside the fake-client mutex. | Observer cannot reach the API until callback releases their shared request lock; unrelated progress coverage retained. |
| F14 | Update current VM conversion/interruption summaries to link passing Helm evidence. | Independent documentation inspection. |

New VM failure paths were tested offline, including replay of recorded successful admission. No new live etl7 conversion or GitHub-hosted CI run is claimed. Prior real conversion/interruption evidence remains unchanged. All work is uncommitted.
