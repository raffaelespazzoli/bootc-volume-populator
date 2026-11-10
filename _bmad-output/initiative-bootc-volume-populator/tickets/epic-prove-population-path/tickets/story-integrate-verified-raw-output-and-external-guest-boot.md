---
id: 4
type: story
title: "Integrate verified raw output and external guest boot"
parent: epic-prove-population-path
covers: [R2, R3, R4, R5, R6, R7, R8, R9]
after: [3]
hitl: true
risk: high
---

# Integrate verified raw output and external guest boot

## Description

Implement the real worker output adapter from story 2 and authorized inputs from story 3 in the existing provider path. Use accepted digest, two PVCs and bounded v1 termination results, verify raw output with the experimentally established method and retain trusted completion through library handoff. Include corrupted/partial/exit-result mismatch checks and durability after worker exit/rescheduling. A human uses the existing external VM workflow to boot a representative guest from the populated PVC; the product creates or manages no VM. Record guest architecture/boot mode and exact output contract for later stories.

## Requirements

Verify: Run the documented target conversion-to-original-PVC demo with a private bootc image, verify expected PV and claim UID and persistent disk, then boot the representative guest externally. Corrupt/partial output, nonzero exit or inconsistent result never yields readiness. Retain reproducible sanitized evidence and the adapter contract.

## References

- parent — _bmad-output/initiative-bootc-volume-populator/tickets/epic-prove-population-path/epic-prove-population-path.md

## Agent Record

### Identity and baseline

Codex (GPT-6), with a context-free implementation subagent and earlier read-only investigation subagent. Canonical starting revision: `943224f100edd72899354cbfc97c664ac7a2942e`. The clean-start and baseline gates passed in this same build run before implementation. User separately authorized baseline diagnosis/repair and subsequently approved all implementation proposals. No Git commit or push is authorized. Date: 2026-11-09.

### Implementation summary

Implemented the versioned VM adapter and bounded scratch result, selected Secret virtiofs authentication, independent restricted Block verifier, trusted result persistence and library-owned PVC handoff. Added a bootc-derived worker-appliance manufacturing pipeline, pinned Quay artifacts, target acceptance harness and regression tests. Existing v1 fixture behavior remains available. AD-18 supersedes the requirement's older blanket VM exclusion only for disposable conversion workers; consumer lifecycle remains external test infrastructure.

The explicit-credential private-source target run has passed actual conversion, independent verification, original-PVC/PV UID handoff, temporary cleanup and external amd64 BIOS boot to multi-user. Restart, uninstall/reinstall and a compatible controller upgrade preserved its invocation. The default-credential real conversion and all isolated negative cases also passed. Corrected-parser negative cases use the new verifier pin; earlier real success/boot evidence retains its earlier verifier pin. All four formal review lenses reported; their findings were independently triaged. Review loop 1 and its follow-up patches are implemented and focused tests passed. All four lenses ran twice; the second pass was triaged and patched without another plan loop. Fresh final corrected-artifact conversion/verification/handoff/cleanup/boot/shutdown passed on 2026-11-10; all eight human walkthrough blocks are accepted.

### Changed, added and deleted files

Current implementation snapshot (no deleted files):

- `_bmad-output/initiative-bootc-volume-populator/walkthrough-story14-final/walkthrough-story14-final.md`
- `_bmad-output/initiative-bootc-volume-populator/walkthrough-story14-final/walkthrough-story14-final-log.md`

- `.dockerignore`
- `.gitignore`
- `Dockerfile`
- `Dockerfile.verifier`
- `Makefile`
- `_bmad-output/initiative-bootc-volume-populator/architecture-bootc-volume-populator/architecture-bootc-volume-populator.md`
- `_bmad-output/initiative-bootc-volume-populator/architecture-bootc-volume-populator/shared-contracts-v1.md`
- `_bmad-output/initiative-bootc-volume-populator/architecture-bootc-volume-populator/technical-design-bootc-volume-populator.md`
- `_bmad-output/initiative-bootc-volume-populator/architecture-bootc-volume-populator/vm-contracts-v2.md`
- `_bmad-output/initiative-bootc-volume-populator/architecture-bootc-volume-populator/vm-worker-architecture.md`
- `_bmad-output/initiative-bootc-volume-populator/deferred-work.md`
- `_bmad-output/initiative-bootc-volume-populator/sprint-status.yaml`
- `_bmad-output/initiative-bootc-volume-populator/tickets/epic-prove-population-path/tickets/story-integrate-verified-raw-output-and-external-guest-boot-plan.md`
- `_bmad-output/initiative-bootc-volume-populator/tickets/epic-prove-population-path/tickets/story-integrate-verified-raw-output-and-external-guest-boot.md`
- `_bmad-output/initiative-bootc-volume-populator/tickets/epic-prove-population-path/tickets/tickets.toml`
- `build/worker-appliance/Containerfile`
- `build/worker-appliance/Containerfile.containerdisk`
- `build/worker-appliance/packages.lock`
- `charts/bootc-volume-populator/templates/controller.yaml`
- `charts/bootc-volume-populator/templates/rbac.yaml`
- `charts/bootc-volume-populator/values.schema.json`
- `charts/bootc-volume-populator/values.yaml`
- `cmd/controller/main.go`
- `cmd/controller/main_test.go`
- `cmd/verifier/main.go`
- `cmd/verifier/main_test.go`
- `config/rbac/role.yaml`
- `docs/story-1.4-baseline-evidence.json`
- `docs/story-1.4-evidence.md`
- `docs/story-1.4-final-verification.json`
- `docs/story-1.4-review-loop1-verification.json`
- `docs/story-1.4-target-gates.json`
- `hack/worker-appliance/README.md`
- `hack/worker-appliance/bootstrap.py`
- `hack/worker-appliance/export.py`
- `hack/worker-appliance/package.py`
- `internal/protocol/vm.go`
- `internal/protocol/vm_test.go`
- `internal/provider/observer.go`
- `internal/provider/provider.go`
- `internal/provider/rbac.go`
- `internal/provider/recovery.go`
- `internal/provider/vm.go`
- `internal/provider/vm_admission_test.go`
- `internal/provider/vm_recovery.go`
- `internal/provider/vm_recovery_test.go`
- `internal/provider/vm_test.go`
- `internal/source/bearer.go`
- `internal/source/bearer_test.go`
- `internal/source/reference.go`
- `internal/state/record.go`
- `internal/state/record_test.go`
- `internal/state/store.go`
- `internal/state/vm.go`
- `internal/state/vm_test.go`
- `internal/verify/disk.go`
- `internal/verify/disk_test.go`
- `internal/worker/payload/convert.py`
- `internal/worker/payload/disk_guard.py`
- `internal/worker/payload/supervisor.py`
- `internal/worker/payload/verify_disk.py`
- `internal/worker/vm.go`
- `internal/worker/vm_test.go`
- `test/prototype/story14/README.md`
- `test/prototype/story14/adoption.py`
- `test/prototype/story14/block-read-probe.json`
- `test/prototype/story14/build_negative.py`
- `test/prototype/story14/consumer.py`
- `test/prototype/story14/faults/convert.py`
- `test/prototype/story14/negative.py`
- `test/prototype/story14/observe.py`
- `test/prototype/story14/preflight/main.go`
- `test/prototype/story14/prepare.py`
- `test/prototype/story14/request.py`
- `test/prototype/story14/run.sh`
- `test/prototype/test_story14_review_guards.py`
- `test/prototype/test_vm_harness.py`
- `test/prototype/test_vm_v2_observe.py`
- `test/prototype/test_vm_v2_payload.py`

### Decisions and deviations

Approved Block/RWO first: ontap-san Immediate, 40Gi scratch, 20Gi output, 10Gi artifact; real Filesystem remains explicit Story 1.5 work. Client-PVC annotations project controller state and never prove completion. Explicit credentials use authorized filtered copies; mutable defaults mount directly with all their keys allowed by the user. The source stays private on Quay; the reusable worker appliance is public. Root/privileged conversion is confined to the isolated guest.

Baseline SIGBUS reproduced with the original Go cache and disappeared with a fresh cache/cache-verifying rebuild; the cache-corruption origin is unproven. During implementation, retained-request API throughput required a shared bounded client limiter. The first integrated attempt failed on immutable `/scratch`; a credential-free probe established EROFS and the payload moved to `/var/lib/bootc-scratch`. That failed attempt was retained and recovered through verification/cleanup. Early inspection also tightened ambiguous-create handling to prevent replacement writers and bounded VM reconciliation polling through the library's supported queue configuration. These changes do not grant another conversion attempt or implement general retries.

### Verification

Exact baseline commands, working directory, ordering and exits are in `docs/story-1.4-baseline-evidence.json`; all baseline static/unit/API/kind credential/integration/Helm lifecycle gates passed after authorized repair. Implementation-stage commands and prior failures are retained in `docs/story-1.4-evidence.md`; target identities, hashes, pins and exits are in `docs/story-1.4-target-gates.json`. Full local checks and the kind API/integration/credential/Helm lifecycle suite have passed during implementation. They are pre-review evidence and do not replace final post-review suites.

Explicit target evidence is under `/tmp/story14-private-explicit-02`: trusted 10Gi output SHA256 `dc43e8e42fac8bfff712710f08c4ac07e73f95e06055b87589bb176e0418df08`, request UID `976ac6c3-6d5b-493a-a46b-1962c77a5b51`, PV UID `5b062ffb-39f7-44fa-a486-c762d6a2504c`; external boot references those same PVC/PV UIDs. Default/negative target gates passed with their exact recorded image boundaries. Final post-review static/unit/prototype/Helm-render checks passed: 96 Python tests and the complete Go race suite. The complete post-review API/integration/credential/Helm lifecycle command also passed, including all 12 credential cases and upgrade/uninstall retention/reinstall. Exact final commands, logs and target-readiness failures are in `docs/story-1.4-final-verification.json`; the real final-pin target gate subsequently passed on 2026-11-10; all eight human walkthrough blocks are accepted.

### Review findings and dispositions

Parent early inspection identified GPT-test masking by hash mismatch, failed-result length handling, result-slot/GPT separation, durable stop/create intent, missing Quay Bearer exchange, restricted-v2 admission defaults, ambiguous-create replacement risk, completion-poll latency and direct production disk-guard coverage. Corrections and focused checks are recorded in implementation evidence. The parent has read the unified diff including untracked files. All four formal review lenses ran (blind hunter, edge cases, verification gaps and intent alignment). Every finding has a verdict and evidence in the plan Review Triage Log. Review loop 1 addresses lost create/save resource identities, verifier cleanup ordering, bounded startup, partial identity persistence, recovery diagnostics and package dependency drift, with missing admission/extra-writer tests. The namespace-scan performance concern remains unverified. The missing-launcher manual-recovery behavior, retention-only helper scope and narrow target profile are consistent with approved constraints. The second review pass added verifier scheduling bounds, safe unscheduled-reader cancellation, required create timestamps, verifier admission-mutation coverage and bounded acceptance/export helpers. Focused regressions passed. Rejected findings and the preserved manual-recovery scope are recorded individually in the plan. All eight human-paced walkthrough blocks were explicitly accepted; no additional implementation changes were requested.

### Risks, blockers and deferred work

Connectivity was restored on 2026-11-10; final etl7 acceptance passed and all eight human walkthrough blocks are accepted. All complete local static/unit/API/kind credential/integration/Helm lifecycle suites passed after the last automated-review fix. The reviewed final controller is published at digest `sha256:71db7ed79fcb22356e789d4c66dfa5ac6ed365724084e53126842a466fd0d212` and anonymously accessible, and is now installed on etl7 as Helm revision 10 for the fresh `story14-private-final-01` acceptance run. Target evidence applies to existing etl7 OpenShift 4.22.8/ontap-san with its custom virt-launcher image, not an untouched stock installation. Real Filesystem, WaitForFirstConsumer/wider topology and capacity support, general retries/reopening and failed-prime automation remain deferred to their owning stories. Completed disks and failed library primes are preserved. Definitive VM create rejection currently retains create intent for manual recovery; the implementation does not guess that no writer existed. A namespace-scan performance concern is unverified and recorded in the deferred-work ledger.

### Completion notes

Implementation, automated review, all eight human walkthrough blocks and final verification are complete. Plan status is **built**; the story is not marked done and the epic is not closed. Evidence and the derived sprint-status mirror are synchronized. HEAD remains `943224f100edd72899354cbfc97c664ac7a2942e`. All changes are **uncommitted; awaiting user review and commit**. No Git commit or push occurred; only the user-approved scoped Quay artifact publication was performed.

### Subsequent commit authorization

After completion of the build and all eight walkthrough blocks, the user explicitly requested “please go ahead and commit” on 2026-11-10. This authorizes committing the reviewed Story 1.4 changes and supersedes the earlier no-agent-commit restriction for this delivery. The final tested source snapshot was rechecked and matched; no push was requested. Earlier uncommitted/no-commit audit statements describe the completed build checkpoint before this authorization.
