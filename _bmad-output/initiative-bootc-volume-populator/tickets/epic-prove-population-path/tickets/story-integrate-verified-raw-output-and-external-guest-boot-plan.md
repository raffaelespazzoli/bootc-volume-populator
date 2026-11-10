---
title: Integrate verified raw output and external guest boot
type: feature
ticket: 4
created: '2026-11-09'
status: built
baseline_revision: '943224f100edd72899354cbfc97c664ac7a2942e'
route: full
route_source: auto
risk: high
review: thorough
review_source: pinned
lenses_ran: [blind-hunter, edge-case-hunter, verification-gap, intent-alignment]
review_loop_iteration: 1
context:
  - /home/rspazzol/git/bootc-volume-populator/_bmad/custom/bmad-build.toml
  - /home/rspazzol/git/bootc-volume-populator/AGENTS.md
  - /home/rspazzol/git/bootc-volume-populator/_bmad-output/initiative-bootc-volume-populator/architecture-bootc-volume-populator/vm-worker-architecture.md
  - /home/rspazzol/git/bootc-volume-populator/_bmad-output/initiative-bootc-volume-populator/architecture-bootc-volume-populator/shared-contracts-v1.md
---

<frozen-after-approval reason="human-owned intent — approved 2026-11-09">

## Intent

Deliver independently verified raw output through provider/library handoff to the original PVC and demonstrate external consumer boot. AD-18 requires a Fedora bootc-derived worker appliance; the earlier Fedora Cloud experiment does not validate it.

## Boundaries & Constraints

Preserve the two-field API, authorized explicit/default/anonymous selection, frozen source digest, request/attempt identities, one writer, trusted completion and expected PV/claim UID. Retain compatible v1 Pod records and the simulated fixture lane. Workers receive no controller token. Never expose credentials in cloud-init, images, logs or output; never copy defaults. Keep privileged conversion inside the isolated guest. Preserve library ownership, completed disks and manual recovery limitations.

Do not implement general retry/reopening, the wider storage matrix, consumer VM lifecycle or Story 1.12's replacement test platform. No commits or pushes. Only the scoped Quay publication and etl7 acceptance operations approved for this story are authorized remote mutations.

## Approved Decisions (2026-11-09)

- Start with Block/RWO on etl7/ontap-san: 40Gi scratch, 20Gi output and the demonstrated 10Gi artifact candidate. Keep the Filesystem fixture lane and explicitly track real Filesystem support in Story 1.5; do not imply it was dropped or proven. Current target binding is Immediate.
- Use a bounded result slot separate from conversion storage on scratch. The supervisor records attempt identity, source digest, actual converter exit, output length/checksum and flushes before shutdown. After verified VM/VMI/launcher cessation, a token-free read-only verifier validates the slot and persisted output and reports through its Pod termination result. Persist trusted VM/verifier/PVC/PV evidence before handoff. Client-PVC annotations are controller-written projections, never completion authority. Prototype nonroot Block access before integration; no silent security exceptions.
- Deliver selected credentials read-only through Secret virtiofs. Explicit selection uses an authorized request-owned filtered copy; defaults mount directly without copying and may rotate. The user declined additional key restrictions: all keys of the selected default Secret may be exposed to its worker, but no unrelated Secret. Pass the auth file into guest Podman and the inner builder; never put credential values into cloud-init, images, logs, result or output.
- Use a private Quay test-source repository; keep it private. Select a compatible bootc candidate from existing prototype evidence and publish its test source privately as needed. Authenticate using existing authorized local/cluster credentials without displaying them; unavailable access is a real blocker. AD-18's reusable worker appliance remains public on Quay for anonymous digest pulls. Consumer boot validation is separate from registry authentication; use the candidate's architecture/boot settings and record the demonstrated result.
- User approved all proposals and continuation. Preserve full-route implementation, thorough automated review, human-paced walkthrough and final verification; no commits or pushes to Git.

</frozen-after-approval>

## Code Map

- `internal/provider/{provider,recovery,observer,credentials}.go`: callbacks, admission, ownership, credential copies and final binding. Current storage is Filesystem/RWO/exactly 1Gi; scratch is also 1Gi.
- `internal/state/record.go`, `internal/protocol/outcome.go`, `internal/worker/pod.go`: strict v1 persisted state, bounded termination outcomes and immutable worker matching. VM identity cannot silently replace Pod identity.
- `hack/prototype/vm/`: bounded guest supervisor, disk guards, GPT validation/readback and poweroff. Existing serial results are diagnostic evidence, not the production protocol.
- `docs/vm-worker-feasibility.md`: etl7 Block feasibility; excludes private conversion, bootc appliance, provider handoff and consumer boot.

## Tasks & Acceptance

- [x] Architecture spine, technical design, `shared-contracts-v1.md` and new `vm-contracts-v2.md`: record approved storage, credential and VM/verifier identity/result contracts before separate producers/consumers are implemented.
- [x] New `build/worker-appliance/Containerfile` and `hack/worker-appliance/` pipeline: pin tooling, build bootc OS, convert/package/publish Quay containerDisk, record digest/checksum lineage and prove anonymous pull plus conversion boot.
- [x] `internal/state/record.go`, `internal/protocol/` and tests: version VM invocation, payload pairing, VM/VMI/launcher/verifier identities and retained output evidence; retain v1 upgrade compatibility.
- [x] New `internal/worker/vm.go`, verifier executable under `cmd/`, and `internal/worker/payload/` guest payload: implement approved credential transport, bounded conversion/result and independent read-only verification.
- [x] `internal/provider/` and tests: dispatch VM attempts, recover exact owned resources, stop writers before verification/cleanup, persist verified evidence before handoff and preserve failed primes.
- [x] `cmd/controller/main.go`, `internal/provider/rbac.go`, chart values/schema/templates and generated RBAC: scoped VM observation/lifecycle, pinned configuration and least privilege.
- [x] `test/integration/`, `test/helm/`, `Makefile` and new `test/prototype/story14/`: unit/golden contract cases, existing fixture regressions, target private conversion/handoff/boot, corruption/partial/mismatched-exit rejection, durability and reinstall adoption. Harness, historical target cases and fresh final-current-artifact live success are proven; exact pins and evidence boundaries are recorded.
- [x] `docs/story-1.4-evidence.md`, story Agent Record and sprint mirror: reproducible evidence, limitations, thorough review dispositions and human walkthrough.

Acceptance:
- Given authorized private input and an approved target profile, when conversion finishes, then independent verification and original-PVC/PV UID binding precede success, and an externally launched representative guest boots from that PVC.
- Given corrupted/partial bytes, mismatched identities, unsupported results or nonzero conversion exit, when completion is evaluated, then handoff/readiness is denied with a safe reason.
- Given restart, rescheduling or reinstall, when resources are adopted, then identities and accepted inputs remain fixed, only one writer exists, retained verified bytes survive and existing v1 success is preserved.
- Given unrelated credentials or tenant mutations, when access is attempted, then it is denied; credential rotation follows the approved semantics without leakage or budget reset.

## Implementation Notes

2026-11-09: User resolved the open questions and explicitly approved all proposals. Continuing the same clean-start/baseline-verified build run; existing changes are this run's planning artifacts. HEAD remains the recorded baseline. Implementation begins now.

Implementation checkpoint: explicit private-source conversion, independent restricted verification, original-PVC/PV UID handoff and external amd64 BIOS boot passed on etl7, including retained invocation across restart/reinstall and a compatible controller upgrade. Default-source and isolated negative target cases have passed at their recorded pins; formal review starts now and the human walkthrough remains pending. Detailed evidence is in `docs/story-1.4-evidence.md` and `docs/story-1.4-target-gates.json`.

Parent staged and read the 5106-line unified diff (tracked and untracked files) at `/tmp/story14-parent-implementation-qb2ucvfp.diff`. Subsequent production disk-guard test changes were read separately. After implementation handoff, refreshed to `/tmp/story14-review-wo3xiest.diff` (5824 lines) and read all intervening changes via `/tmp/story14-parent-read-delta.diff`. No explicit I/O matrix exists in the frozen block. Final applicable post-review checks remain required, including real success against the corrected verifier pin. Early corrections are implementation-stage findings, not completed review lenses.

## Plan Change Log

### Review loop 1 — recovery and bounded execution

Triggering groups: B1/B2/E1 (create-save resource gaps), B3/E2 (startup deadline), B4 (partial identity durability), B6 (recovery diagnosis), B9 (dependency closure). These require coordinated implementation changes rather than trivial patches. Frozen user decisions remain unchanged.

Amendments: recover existing credential copy, scratch, payload Secret and verifier by deterministic names plus exact ownership/spec/invocation validation before any VM cleanup; persist recovered UIDs and deny same-name replacements. Keep an active verifier from being skipped or permitting scratch cleanup. Use existing persisted VM create intent and immutable deadline to bound pre-supervisor startup; a timeout fails this attempt and stops only the exact owned VM, never authorizes a new writer. Save independently validated VMI/launcher identities before later fallible observations without synthesizing positive cessation. Surface StateRecoveryRequired for actual ownership/security contradictions without persisting transient read failures as request failure. Align startup pins with the state contract. Lock or exactly validate transitive appliance package versions. Add G1/G2 coverage and targeted failure-injection tests for the amended paths.

KEEP: preserve the approved v2 wire format and exact-key parsing, full GPT/readback verification, private explicit/default credential semantics, bootc appliance lineage, strict nonroot launch/verifier security checks, original-PVC expected PV/claim-UID handoff, v1 fixture compatibility, all existing tests and truthful target evidence. Preserve fail-closed manual recovery when positive cessation cannot be established; no absence-only cleanup, retry policy expansion or real Filesystem expansion. Do not change the frozen block. Do not commit/push.

Re-derivation source: the pre-loop implementation is safely archived at `/tmp/story14-loop1-source.tar` with an exact file manifest at `/tmp/story14-loop1-source-files.json`. The parent reverted only this run's source/test/build changes to the recorded baseline, retaining plans, architecture and evidence. Restore the KEEP material from that archive as the starting point, then derive the amended recovery/deadline/locking behavior and tests. The archive is a preservation aid, not evidence that the amended implementation passes. All target operations remain within the already-approved scope. Run full applicable local/integration/credential/Helm gates after implementation; publish final controller/verifier pins and complete a fresh real private-source conversion, verification, original-PVC handoff and external boot against the final pins. Record exact commands/exits and all evidence boundaries. Existing live resources and historical evidence must survive.


## Review Triage Log

| Finding | Verdict | Route | Evidence / disposition |
| --- | --- | --- | --- |
| B1: unrecorded credential/payload/scratch cleanup | high | bad_plan | VM dispatch bypasses recoverResources; cleanupVM skips nil identities even after a successful create and failed state save. Abandonment can retain credentials indefinitely. Recover deterministic candidates with full ownership/spec validation before cleanup. |
| B2: unrecorded verifier cleanup | high | bad_plan | Verifier creation precedes UID save; cleanupVM deletes only v.Verifier and can proceed to scratch deletion without discovering the created reader. Recover and persist the exact verifier identity before cleanup. |
| B3: startup hang has no controller deadline | medium | bad_plan | Only guest supervisor.py consumes DeadlineSeconds; completeVM never checks elapsed time. A VM that never reaches the supervisor remains Converting. Bound this existing attempt using durable create time, then fail and use identity-checked stop/cleanup; no retry expansion. |
| B4: early stop loses observable identities | medium | bad_plan | observeVM saves VMI only after launcher validation; cleanup can halt after an observation error and lose an otherwise valid observed VMI identity. Persist independently validated identities before later fallible discovery. Missing positive cessation still requires manual recovery, as explicitly approved; do not infer safety from absence. |
| B5: missing launcher prevents automatic completion | false | reject | This is the approved manual-recovery boundary: frozen intent explicitly preserves manual recovery limitations and vm-contracts-v2 requires positive cessation. A missing launcher before evidence cannot authorize handoff. The controller already persists cessation before verifier creation. Automatic absence-based recovery would weaken the approved contract. |
| B6: recovery errors leave stale projection | medium | bad_plan | Complete returns ErrRecovery while observeRequest projects the old Converting record. Project a bounded StateRecoveryRequired diagnosis for validated identity/security contradictions, preserving trusted state and distinguishing transient API errors. Ensure ordinary observer projection cannot erase the diagnosis while the contradiction persists. |
| B7: namespace scans starve shared API limiter | maybe-false | defer (medium, unverified) | Namespace-wide scans are real, but claimed starvation is not established by code alone; the shared limiter and bounded polling exist. Measure API latency/lease renewal under concurrent attempts and retained resources. Writer exclusion must still inspect unrelated claim users, so a label-only replacement is unsafe. |
| B8: startup accepts non-Quay VM pins | medium | patch | CLI digest regex accepts other registries while state.validateVM rejects them. Align VM startup validation with the accepted Quay invocation contract and test rejection before work starts. |
| B9: mutable transitive appliance dependencies | medium | bad_plan | Containerfile pins only cloud-init; dnf resolves transitive dependencies from mutable repositories and records their versions only afterward. Pin the resolved package closure or validate against a committed exact manifest, failing closed on drift, and retain build lineage. |
| B10: adoption helper can pass without progress | false | reject | adoption.py explicitly reports retention only and says subsequent population success is a separate gate. docs/story-1.4-evidence.md records subsequent real verifier/handoff/boot progress across reinstall/upgrade; helper success alone is not claimed as full adoption evidence. |
| E1: create/save gaps orphan resources | high | bad_plan | Independently confirmed same failure windows as B1 and B2: VM cleanup has no recovery pass for temporary resources. Group with B1/B2 after this separate verdict. |
| E2: pre-supervisor hang is unbounded | medium | bad_plan | Independently confirmed same missing controller elapsed-time check as B3. Guest subprocess timeout cannot cover guest startup failure. Group with B3. |
| G1: missing VM storage admission coverage | medium | patch | Trust preverified gap evidence: VM provider tests seed running state, and existing wrong-class v1 test exits earlier. Add fresh-v2 Populate cases for mode/access/size/binding, valid control, and no worker/scratch creation on unsupported policy. |
| G2: missing unrelated extra-writer coverage | high | patch | Trust preverified gap evidence: tests cover the recorded launcher but not additional nonterminal Pods/VMIs on either claim. Add each case plus unrelated-claim controls, asserting no cessation/result/verifier authorization. |
| IA1: final corrected verifier lacks real success | medium | reject plan-edit; required final gate | Real success used d8b while corrected 480a has negative evidence. The final success gate is already explicitly pending and must execute against final artifacts after fixes; no completion claim is authorized until it passes. |
| IA2: boot validation lives in external consumer test | false | reject | Approved intent places the product boundary at the populated PVC and asks for external consumer boot. Independent byte verification plus separate consumer boot is exactly that division. |
| IA3: target profile is narrow | false | reject | The frozen user-approved decisions explicitly select Block/RWO etl7/ontap-san and defer real Filesystem to Story 1.5. Custom launcher and BIOS evidence remain labeled, not generalized to stock platform support. |
| IA4: product success does not manage consumer lifecycle | false | reject | Frozen intent excludes consumer VM lifecycle; external test-owned boot is the accepted demonstration. |
| IA5: different test lanes prove different properties | false | reject | Local mocks, kind simulation and real target evidence are explicitly separated in the records; none is claimed to establish the entire sequence alone. |


### Review loop 1 findings

| Finding | Verdict | Route | Evidence / disposition |
| --- | --- | --- | --- |
| L1-B1: verifier scheduling unbounded | medium | patch | expireVM skips WritersStoppedAt; the existing persisted cessation timestamp and desired verifier 900-second limit can directly bound creation/scheduling without new state/API. Reuse that bound and existing failure handling. |
| L1-B2: abandoned unscheduled verifier blocks cleanup | medium | patch | deletePod requires terminal phase even for a never-scheduled verifier. After exact verifier/spec validation, a Pending Pod with no node can be UID/resourceVersion-conditionally deleted; wait for deletion before storage cleanup. This does not permit absence-only cleanup of a running writer or force deletion. |
| L1-B3: missing create-time anchor accepted | medium | patch | validateVM allows Worker with empty CreateRequestedAt, disabling the new deadline. Require the existing anchor for downstream VM identities; removal from an otherwise valid v2 record must fail decoding. All recorded real v2 workers already have it. |
| L1-B4: launcher execution shape not fully compared | false | reject | Launcher execution belongs to the trusted KubeVirt installation in the protected controller namespace. Tenants cannot mutate these Pods or trusted records; replacing launcher execution under the same UID requires violating that established trust boundary. The provider validates requested VM execution plus admitted isolation, not an independent authorization layer against the administrator/KubeVirt itself. No reachable untrusted mutation path was demonstrated. Custom launcher limitations remain explicit. |
| L1-B5: verifier deadline mutation accepted | medium | patch | verifierMatches omits the already-requested ActiveDeadlineSeconds field. Add exact comparison and a rejection test; no new surface or state. |
| L1-B6: rejected VM create retained as ambiguous | medium | reject under approved manual-recovery constraint | Definitive create rejection currently leaves persisted create intent and resources for manual recovery. This is real, safe retention; the frozen intent explicitly preserves manual recovery limitations. Distinguishing durable no-create outcomes for automatic cancellation is not required for this scoped path; do not clear immutable create intent or authorize replacement writers. Preserve the limitation in final records. |
| L1-B7: export streaming can hang | medium | patch | Blocking gzip reads occur before child.wait timeout. Add a fixed wall-clock watchdog around the existing stream and always terminate/reap the child; exercise a stalled subprocess. |
| L1-B8: consumer stop not awaited | medium | patch | finally submits Halted but command returns without confirming shutdown. Add bounded UID-checked Stopped/current-generation plus recorded VMI/launcher terminal/removal observation and save that evidence. This remains external test-owned lifecycle. |
| L1-B9: evidence path validated after mutation | medium | patch | run.sh invokes Helm/request creation before observe.py creates directories. Check values readability and fresh/writable evidence root first, before remote mutations. |
| L1-B10: diagnostics mask population error | low | patch | final controller-log subprocess timeout is outside diagnostic exception handling. Catch it and save a bounded diagnostic failure note while preserving the original exception. |
| L1-E1: verifier scheduling unbounded | medium | patch | Independently confirmed same skip after WritersStoppedAt as L1-B1; group only after this verdict. |
| L1-E2: stalled export stream | medium | patch | Independently confirmed same blocking read before wait timeout as L1-B7. |
| L1-G1: verifier admission mutation coverage | high | patch | Preverified gap trusted: existing tests always use valid read-only verifier shape. Add table-driven Complete refusal for writable PVC, changed image/command/args and broadened/root security, plus valid admitted nonroot control and no saved result on rejection. |
| L1-IA1: final artifact acceptance pending | medium | reject plan-edit; execute final gate | Carried IA1: final suites and real final-pin conversion/handoff/boot are explicitly pending and will be run before completion. Historical evidence is not relabeled. |
| L1-IA2: byte verification vs external boot | false | reject | Carried IA2: this is the approved product/test boundary. |
| L1-IA3: Cloud manufacturing vs bootc execution | false | reject | Separate accepted bootc OS/containerDisk lineage and actual converter use exist; Cloud is manufacturing infrastructure only. |
| L1-IA4: broader profile not demonstrated | false | reject | Carried IA3: user explicitly selected Block/RWO etl7 profile and deferred real Filesystem; no broad platform claim. |
| L1-IA5: separate test surfaces | false | reject | Carried IA5: records separate mock, simulated, synthetic and real evidence. |

## Verification

All loop-1 patch findings have been implemented and focused tests passed. Parent inspected each follow-up changed production/helper/test surface directly; the rewritten complete diff is `/tmp/story14-review-loop1-final.diff`. The full post-review static/unit/prototype/Helm-render gate passed (96 Python tests and Go race suites). Remaining final gates are recorded in `docs/story-1.4-final-verification.json`. Human-paced walkthrough remains pending; no built claim.

Review loop 1: provider recovery/deadline/diagnostic changes and G1/G2 coverage implemented; focused provider/state/worker/protocol race and controller tests passed. Full appliance package-closure rebuild passed and deliberate manifest mismatch failed as expected. Parent read the complete 1808-line source delta at `/tmp/story14-loop1-delta.diff` plus the new observer diff. Runtime appliance/payload/verifier bytes are unchanged; final controller publication, complete suites and fresh final-pin success remain pending.

Clean-start and all baseline gates passed. Authorized cache recovery resolved SIGBUS without source changes. Exact commands, ordering, exits and logs: `docs/story-1.4-baseline-evidence.json`. Static/unit/prototype/render, credential, API, integration and Helm lifecycle suites passed before this draft; original failures remain recorded.

Required sequence: approve resolved plan; implement; thorough automated review and human-paced walkthrough; rerun complete applicable unit/integration/credential/Helm deployment suites plus new target checks after the last fix; complete records; only then mark built. No commit/push. Missing target conversion, appliance, least-privilege or consumer-boot evidence leaves the story incomplete. Preserve diagnostics before cleanup and distinguish simulation from target evidence.


## Blocked checkpoint outcome

All automated review fixes and complete post-review local static/unit/API/kind integration/credential/Helm lifecycle suites passed. Final evidence is in `docs/story-1.4-final-verification.json`; it explicitly records unavailable real target acceptance. The reviewed controller is published and anonymously verified but not installed on etl7 in the final gate. Repeated target API/DNS failures prevent fresh final-pin conversion/handoff/boot. Human-paced walkthrough remains pending. Records and the generated sprint mirror are synchronized; no built/done claim, Git commit or Git push. Resume the remaining acceptance and walkthrough in this same authorized run once target access is restored; do not discard this run's uncommitted changes.

## Resumed acceptance — 2026-11-10

User requested retry and continuation of this same authorized run. Target readiness now passes; the reviewed source snapshot and HEAD are unchanged. All eight previous requests are terminal with temporary cleanup settled. The final controller is deployed at Helm revision 10 and available. Fresh private request `story14-private-final-01` is converting; anonymous source access remains unauthorized. Final-run command: `BOOTC_STORY14_VALUES=/tmp/story14-target-values-final.json BOOTC_STORY14_REQUEST=story14-private-final-01 BOOTC_STORY14_EVIDENCE=/tmp/story14-private-final-01 timeout 6000 make test-story14`. Outcome remains pending. Human walkthrough is being prepared; no block has been accepted.

## Final acceptance outcome — 2026-11-10

The resumed command exited 0. Final-pin private conversion, independent restricted verification, expected original PVC/PV UID handoff, temporary cleanup, external amd64 BIOS boot and observed consumer shutdown passed. Exact proof is in `docs/story-1.4-target-gates.json` under `finalAcceptance`. Earlier blocked/running checkpoints remain historical above. Human walkthrough is the remaining gate; no block accepted and no Git commit/push.

## Completion audit — 2026-11-10

All eight walkthrough blocks were explicitly accepted, with no implementation changes requested. Reviewed source snapshot still matches all final local suites and final-pin target acceptance, so no behavior-affecting changes require another test run. Unit/race, API, kind integration/credentials, Helm deployment lifecycle and target conversion/verification/handoff/cleanup/boot/shutdown gates passed. Changed-file inventory exactly matches Git, HEAD equals the recorded baseline, and no commit/push occurred. Story Agent Record and final evidence are complete; plan is built and sprint mirror is derived from the fresh board. Acceptance/done and epic closure remain user-owned. All changes remain uncommitted; awaiting user review and commit.
