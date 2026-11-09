# Story 1.2 review — 2026-11-09

Four independent lenses completed. Four medium patch findings were identified and subsequently resolved; no high-severity defect or new intent divergence was identified. Previous 14 fixes remain in place. This review did not run tests or modify code/cluster resources.

## F1 — Pod create timeout can leave ownership unrecorded

Location: `hack/prototype/harness.py:350`. Source: blind-hunter.

The retained Pod harness records inventory only after create returns. If creation succeeds but its response is lost, verify/reset-check rejects the incomplete inventory and the running worker requires manual investigation. The VM path has invocation-token recovery, but this executable Pod path does not. Its active deadline bounds execution; no unbounded writer or wrong-PVC write is established.

Suggested fix: Recover an ambiguous Pod create using invocation-specific ownership proof; preserve the recovered UID/evidence and reject foreign or preexisting objects.

## F2 — Pod diagnostics stop at the first API failure

Location: `hack/prototype/harness.py:226`. Source: blind-hunter.

The observation finally block fetches Pod, then events, then logs sequentially. Failure of the first GET or events prevents independent later captures even if those endpoints remain available. A new exception becomes the CLI failure; Python still retains the chained original traceback, so this is not total erasure of the original error.

Suggested fix: Collect Pod/events/logs independently, retain primary failure and record partial diagnostic failures, as the VM harness now does.

## F3 — Protective MBR check accepts an empty partition table

Location: `hack/prototype/verify-disk.py:22; hack/prototype/vm/guest-verify.py:58`. Source: blind-hunter.

Both verifiers check only the 0x55aa boot-sector signature before parsing GPT. A valid GPT with a zeroed MBR partition table passes despite lacking the protective 0xEE entry. GPT-only tools may still read it, but the promised protective-MBR integrity property is unverified and legacy tools can treat the disk as unallocated.

Suggested fix: Validate the protective MBR partition entry and artifact-sized coverage (including the standard size saturation rule), and add malformed-MBR fixtures for both verifiers.

## F4 — Guest supervisor failure paths lack executable tests

Location: `test/prototype/test_vm_harness.py:67; hack/prototype/vm/guest-supervisor.sh:7`. Source: verification-gap.

Tests inspect supervisor/unit strings and parse handcrafted result JSON, but do not execute the supervisor for converter nonzero exit, timeout, or missing success file. A set -e regression would skip the structured failure result while current tests pass. This is a coverage gap, not a demonstrated current failure of the supervisor.

Suggested fix: Add isolated offline subprocess tests with stubbed converter/timeout/shutdown operations; assert exactly one structured failure record, expected exitCode, zero bytes and no success digest.

## Scope and evidence

The adopted bounded VM feasibility scope is aligned. Fedora bootc appliance publication, production VM adapter, consumer OS boot and broader minikube/KubeVirt/Rook-Ceph integration remain separate work. Interruption evidence is specifically interrupted output copying followed by fresh-storage retry. Prior local tests and live simulated Helm lifecycle passed; that evidence is not a new live conversion run after guard remediation.

The first two findings concern the retained Pod experiment harness; equivalent VM paths were fixed in the preceding review. The supervisor item is a missing executable regression, not proof its current output is wrong. Historical blocked Agent Record entries are superseded by later dated completion records; they are not treated as new blockers.

No findings rejected. Detailed raw-to-final traceability is in `/tmp/story12-rereview-xl7uhwb7/triage.json`.

## Resolution — 2026-11-09

All F1–F4 fixed and regression-tested. F1 uses fresh create tokens and recovery GETs to retain UID ownership after ambiguous responses. F2 collects each diagnostic independently and preserves primary errors. F3 validates protective MBR type/start/coverage and rejects empty or hybrid tables. F4 executes the supervisor for converter failure, real timeout, missing success evidence and success, with harmless shutdown stubs.

All 78 prototype tests, Go race suite and local checks passed. Live kind API/integration and Helm upgrade/uninstall retention/reinstall adoption passed. No new live etl7 conversion run. Full commands, logs and limitations: [follow-up evidence](story-1.2-review-followup-fixes-evidence.json). Changes remain uncommitted.
