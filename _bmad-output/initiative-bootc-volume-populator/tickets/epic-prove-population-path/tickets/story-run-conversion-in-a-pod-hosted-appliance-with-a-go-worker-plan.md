---
title: Run conversion in a Pod-hosted appliance with a Go worker
type: refactor
ticket: 13
created: '2026-11-11'
status: in-review
baseline_revision: '89663ee35c6fd81521526a1c23c629a8311630af'
route: full
route_source: auto
risk: high
review: thorough
review_source: pinned
lenses_ran: [blind-hunter, edge-case-hunter, verification-gap, intent-alignment]
review_loop_iteration: 0
context:
  - /home/rspazzol/git/bootc-volume-populator/docs/story-1.13-baseline-evidence.json
  - /home/rspazzol/git/bootc-volume-populator/_bmad/custom/bmad-build.toml
  - /home/rspazzol/git/bootc-volume-populator/AGENTS.md
  - /home/rspazzol/git/bootc-volume-populator/_bmad-output/initiative-bootc-volume-populator/tickets/epic-prove-population-path/tickets/story-run-conversion-in-a-pod-hosted-appliance-with-a-go-worker.md
  - /home/rspazzol/git/bootc-volume-populator/_bmad-output/initiative-bootc-volume-populator/architecture-bootc-volume-populator/vm-contracts-v2.md
---

<frozen-after-approval reason="human-owned intent — do not modify unless human renegotiates">

## Intent

Replace new VM/VMI conversion attempts with a packaged Pod-hosted QEMU appliance. Package project-owned runtime logic in Go; prove etl7 conversion/isolation while preserving earlier attempts.

## Boundaries & Constraints

Preserve the two-field API, library-owned prime/PV handoff, trusted state, single writer, credential authorization/rotation, dynamic sizing, completed output and retained failed storage. Keep legacy payloads solely for old attempts. No consumer VM lifecycle in product code, generalized retries/cleanup, runtime package installation or user-disk publication. Publish reusable tooling to Quay.

Use the minimum demonstrated profile; scoped elevation is authorized. Record narrower failures and exact SCC/UID/capabilities/seccomp/SELinux/devices. No worker API token or unrelated access; infrastructure remains external.

No commits or pushes. Clean start and passing baseline precede development; all final suites, thorough review and complete records precede built. 

## I/O & Edge-Case Matrix

| Input/state | Outcome |
| --- | --- |
| Valid request | Verify, hand off, bind expected UID. |
| Invalid size/auth/result | Safe failure; no handoff. |
| Lost/replaced writer | Recovery; no inferred cessation or relaunch. |
| Retained record | Adopt frozen semantics. |

</frozen-after-approval>

## Code Map

- `internal/provider/{provider,vm,vm_recovery,recovery,observer,storage,credentials}.go`: admission, ownership/CAS, cessation and handoff.
- `internal/state/{record,vm}.go`, `internal/protocol/vm.go`: closed schemas and durable results; distinguish new record/result versions from existing VM result v3; preserve legacy decoding with cross-runtime rejection fixtures.
- `internal/worker/{pod,vm}.go`, `cmd/verifier/main.go`, `internal/verify/disk.go`: render/match and independent readback.
- `internal/worker/payload/*.py`, `build/worker-appliance/`, `hack/worker-appliance/`, `hack/prototype/appliance-pull/`: port behavior; preserve pinned provenance. Pull-only evidence is insufficient.

## Tasks & Acceptance

- [x] `test/prototype/story113/`, `docs/story-1.13-evidence.md`: prove fresh-Pod conversion, Block/Filesystem mapping, private credentials, readback/shutdown and minimum profile; retain bounded diagnostics and identities before cleanup.
- [x] Initiative `architecture-bootc-volume-populator/{architecture-bootc-volume-populator,technical-design-bootc-volume-populator,vm-worker-architecture,appliance-contracts-v3}.md`: adopt measured boundary and explicit request/Pod/guest/result/cessation version before integration; document legacy dispatch.
- [x] `cmd/{appliance-launcher,appliance-worker}/`, `internal/appliance/`: implement deadlines, cancellation and QEMU/helper process-group reaping; safe disks, identical-config manifest/build orchestration, fsync/readback, bounded results and measurements. Test guest/launcher failures separately.
- [x] `build/worker-appliance/`, `hack/worker-appliance/`, new `build/appliance/`: package guest binary/unit and outer launcher with pinned upstream dependencies, disposable OS overlay and reproducible provenance. Configuration is data only.
- [x] `internal/{state,protocol,worker,provider,storage}/`, `cmd/{controller,verifier}/`: integrate immutable new-runtime admission/rendering, UID-safe recovery, positive cessation, independent verification and durable handoff. Preserve all old schema/payload pairings.
- [x] `charts/bootc-volume-populator/`, `config/rbac/`: add typed mode/pins/profile/resources and dedicated worker identity; preserve legacy VM RBAC during coexistence; regenerate owned artifacts.
- [x] `test/{prototype/story113,integration,helm}/`, `Makefile`: cover storage matrix, varied raw sizes, both credential formats, default rotation before/during use, runtime exhaustion, isolation, interruptions around flush/result, controller restart and mixed-runtime upgrade/uninstall/reinstall.
- [x] Story Agent Record, plan, initiative `sprint-status.yaml`, `docs/story-1.13-evidence.md`: record changed files, decisions, tests, reviews and limitations; validate mirror against fresh board output.

Acceptance:
- Given a fresh attempt, when the appliance boots, then packaged Go runs project logic without injected Python or dependency installation; provenance matches frozen pins.
- Given each supported mode/binding case, when conversion completes, then capacity bounds, independent GPT/hash verification, exact handoff and external boot/shutdown pass.
- Given concurrent requests and tenant mutations, when access is attempted, then unrelated disks, Secrets and elevated identity remain inaccessible.
- Given retained mixed-runtime records, when restarted/upgraded/reinstalled, then frozen semantics and completed disk identities survive without writer restart.

## Implementation Notes

Continuation after host sleep, 2026-11-12: the user explicitly requested continuing these authorized changes. HEAD remains the baseline. Final packaging is `/tmp/story113-packaged-final-3/lineage.json`; final-1 and final-2 are obsolete and their failures remain recorded. The final-3 full target matrix, four credential rotations, six failure probes, minimum-profile/isolation checks, full local gates and kind/API/credentials/Helm lifecycle gates passed. Fresh mixed-runtime mode-change/uninstall/reinstall adoption passed; both adopted requests also completed independent verification, exact handoff and external consumer boot/shutdown. Final Helm restore passed. This historical implementation checkpoint preceded the completed thorough review and final verification recorded below. See `docs/story-1.13-evidence.md` and `/tmp/story113-implementation-handoff.md`.

Root full-diff audit read all 9,082 lines, including untracked files. Matrix audit: valid request is covered by `TestApplianceCompletionAndFrozenDispatch` and all four real matrix rows; invalid size/auth/result by the capacity-admission, credential suites, cross-runtime/readback tests and target negatives/rotations; lost/replaced writer by `TestApplianceRejectsUnsafeCompletion` and `TestApplianceCreateResponseRecoveryDoesNotRelaunch`; retained record by frozen-state/legacy dispatch tests plus live adoption and both runtimes' subsequent verified handoff/consumer boot. `make test` runs unfiltered `go test -race -count=1 ./...`; these packages passed, and the covering tests have no skip/filter conditions. Complete test log: `/tmp/story113-commit-fix-final-local-gates.log`.

User approved the plan and continued implementation on 2026-11-11. Baseline gates passed in this continuing run; planning edits are expected.

## Plan Change Log

## Review Triage Log

| Finding | Verdict | Route | Evidence |
| --- | --- | --- | --- |
| B1 | false | reject | A persisted create intent followed by absence is ambiguous, not positive proof of no writer. appliance-contracts-v3 explicitly preserves missing/ambiguous writers for recovery; fixture/VM recovery already uses this conservative boundary. Generalized abandonment cleanup is excluded by frozen intent. |
| B2 | false | reject | Never-started writer retention is explicitly specified at appliance-contracts-v3 lines144-151. No unsafe handoff or second writer occurs. Adding a new nonexecution/cessation authority would change the retained-failure/manual-recovery boundary excluded by intent. |
| B3 | medium | reject: excluded cleanup expansion | Running verifier cancellation is absent; terminal/deadline readers are eventually cleaned while ambiguous scheduled readers remain retained. Generalized abandonment cleanup is expressly excluded by frozen intent; preserve this limitation for Story1.7 rather than introducing new cessation semantics. |
| B4 | medium | patch | Standalone finalization computes source identity at resume time; unlike its normal build-go caller it lacks the original compilation fingerprint. Persist the existing initial hash before compilation and require an exact match on finalization. |
| B5 | medium | patch | Standalone finalization can combine local evidence from different runs because it checks launcher but not bootstrap/run/disk linkage. Cross-check the already recorded run ID, source, bytes, disk hash and containerDisk before publication. |
| B6 | medium | reject: excluded cleanup expansion | Exceptional publication exits intentionally retain exact resources when execution is uncertain, as README and command diagnostics specify. Successful publication deletes only UID-matched own credentials. A generalized resume/cancellation command would add a new cleanup surface excluded by intent; exceptional runs require identity-checked manual recovery. |
| B7 | maybe-false | defer: medium unverified | File fsync without directory fsync is observable, but loss of the entry on the supported ontap-nas target is not established. NFS CREATE is synchronous metadata persistence (RFC1813 sections3.3.7 and4.7); local filesystem crash semantics alone do not prove this target defect. Settle with actual mount protocol/server persistence guarantees and a target crash durability test. |
| B8 | false | reject | Subprocess ENOSPC becomes generic ConversionFailed, but the contract requires safe failure/no handoff, not exact cause classification for all subprocesses. The measured scratch exhaustion test requires actual full scratch and independent rejection and passed. Direct host ENOSPC and prebuild capacity retain their narrower classification. |
| B9 | medium | patch | Build tooling inherits GOOS/GOARCH despite fixed amd64 Linux appliance. Set explicit GOOS=linux GOARCH=amd64 and verify binary build metadata before image packaging; current measured artifacts were already built on that target. |
| B10 | low | patch | State comment already identifies outer-envelope limits, but chart users lack that explanation. Document fixed guest2vCPU/8GiB versus outer-resource overrides; no resource/config behavior change. |
| E1 | false | reject | Same ambiguous creation window as B1. Missing Pod does not establish positive nonexecution; existing runtime policy preserves recovery state and forbids absence-only cleanup. |
| E2 | false | reject | Same deliberately retained never-scheduled writer boundary as B2; appliance-contracts-v3 explicitly states retention. New generalized cleanup semantics are excluded by intent. |
| V1 | medium | patch | Pre-verified gap: appliance stop-intent save failure has no test, although production code returns before Pod DELETE. Add the running-writer persistence-failure regression with finalizer/scratch/credential retention assertions. |
| V2 | medium | patch | Pre-verified gap: retained schema1/2/3 preflight resolver selection after switching admission mode lacks coverage. Add distinct resolver-policy cases without changing production dispatch. |
| I1 | false | reject | Selectable migration is explicitly supported by the approved typed mode task and preserved fixture/VM baselines. Request says replace new conversion runtime, not prohibit an administrator explicitly selecting legacy test admission. Default fixture remains simulated and is not reported as appliance conversion. |
| I2 | false | reject | Story explicitly limits Go scope to project-owned production launcher/guest; upstream utilities and build/test Python are excluded from wholesale rewrite. |
| I3 | false | reject | Evidence intentionally claims measured restricted profile and scoped isolation only, not proof against all VM escapes or universal platform support. Product/test boundaries match the frozen minimum demonstrated profile. |
| I4 | false | reject | Preservation means adopting frozen old attempts, explicitly not migration/reinterpretation. Both old/new active attempts and retained failed/completed records passed actual adoption/handoff/boot. |
| I5 | low | patch | Underlying /tmp observations were inspected in this run and final commands exited0; narrative alone is not independent proof. Retain a compact durable final acceptance index and correct stale architecture checkpoint wording, while preserving historical failed checkpoints. |

Review closure: all four lenses reported; 19 observations were individually triaged above. B4/B5/B9/B10/V1/V2/I5 were patched and focused checks passed. No intent-gap or bad-plan loopback was required. B7 was appended to the deferred-work ledger as medium/unverified. Production runtime Go is unchanged by review fixes; final post-review local/API/kind/credentials/Helm suites passed; target verification resumed after the user restored lab VPN connectivity.

## Design Notes

Use direct QEMU, disposable OS overlay, data-only config, rotation-preserving read-only credentials and a versioned scratch result slot. Prototype virtiofs before adoption. Discover actual filesystem capacity. Exact terminal writer identity plus exclusion of competing volume users precedes verification; logs are never authority.

## Verification

After the last review fix rerun `make test`, `make fmt-check vet lint generate-check build helm-check`, rebuilt fixture images, `make test-api test-integration test-credentials helm-test`, retained-runtime acceptance and new `make test-story113`. Record cwd/commands/exits and sanitized diagnostics. Failed/skipped gates block built. Audit HEAD against baseline; leave changes uncommitted.

Baseline: clean HEAD above; all gates passed before planning edits. `make test` (129 Python tests, Go race tests), static/generation/build/Helm checks, rebuilt fixtures, API/integration/credentials/Helm lifecycle, `make test-story15` (four real positives, two negatives), and standalone `make test-story14` exited 0. Exact commands, environment, cwd, timestamps, initial setup failures and corrected runs are in `docs/story-1.13-baseline-evidence.json`. This proves the existing VM path only.

## Post-review connectivity checkpoint

`/tmp/story113-post-review-gates.json` records complete local/API/kind/credentials/actual Helm lifecycle passes after review fixes. The first fixture rebuild was sandbox-blocked before build and its authorized host-access retry passed. The fresh target command in `/tmp/story113-post-review-target.json` exited 2 after etl7 API reads timed out during Block WFFC observation. Block Immediate and Filesystem Immediate had already passed all conversion/handoff/consumer/placement checks. Preserve `/tmp/story113-post-review-matrix` and all cluster resources; do not blindly rerun its create-only matrix against the same names. Final-3's earlier complete matrix, rotations, failures and coexistence are still valid measured evidence for unchanged runtime binaries, but do not erase this failed post-review gate.

Connectivity checks: public Quay resolves; rht-labs-vpn/tun0 remain activated and DNS routes present. Both direct queries to 10.9.48.31 and10.9.48.32 time out. Host and sandbox etl7 lookups both fail, so the sandbox is not the cause. User was asked to restore/reconnect lab VPN. Once reachable, inspect exact retained PVC/request/worker identities before resuming unfinished rows; never infer writer cessation from disappearance. `/tmp/story113-post-review-coexistence.py` is prepared for the later fresh retained-runtime gate, not yet run.

Connectivity restored after user VPN reconnect: /readyz returned ok; exact retained Block WFFC request/worker identities match. Protected result proves succeeded, verified14,487,126,016 bytes, both recorded exits0, expectedPV and completed cleanup. Worker/verifier objects and final measurement logs were cleaned during host outage. Preserve the completed conversion; finish external consumer and record the diagnostic gap without inventing snapshots. Complete remaining rows and collect any required missing diagnostics in a separate fresh test if necessary; do not rewrite original failed command as passed.

Original Block WFFC recovery completed: consumer `story14-consumer-144af98d` boot and cessation passed, driver exit0. The missing diagnostic snapshot limitation remains explicit in the durable index; supplementary diagnostic coverage and remaining target gates are in progress.

2026-11-13 authentication checkpoint: original Filesystem external boot/cessation recovered exit0. Fresh concurrent FS diagnostic failed closed during builder preparation/pull, before planning, with no handoff; exact dependency cause is not established. Block diagnostic reached build-started. Authentication then expired (`oc whoami` Unauthorized), ending observer session74412 exit1 and preventing replacement FS PVC creation. Preserve existing records/resources; resume exact Block observation after login, then only unfinished acceptance. No failed command is represented as passed.

Authentication restored by user on 2026-11-13: `oc --context etl7 whoami` exited0. Resume exact retained diagnostic Block and unfinished acceptance; prior failures remain recorded.


## Final completion audit

All final gates passed. Post-review local suite: 144 Python tests and Go race/static/generation/build/Helm checks; API/kind/credentials and actual Helm deployment lifecycle passed. Resumed target matrix and fresh mixed-runtime acceptance both exited 0, including two negative cases, all storage/binding modes, exact handoff, consumer boot/cessation and final candidate/leader restoration. Detailed successful and failed command records are in `docs/story-1.13-acceptance-index.json` and `docs/story-1.13-resume-evidence/`; historical raw `/tmp` logs lost on reboot are explicitly identified. No runtime source change or image republication occurred during resumption.

All four review lenses completed; seven fixes, eleven justified rejections and one medium/unverified deferred durability question are recorded above. Agent Record includes complete changed-file inventory, decisions, test evidence and limitations. Built for user review only; no done/epic closure. Git HEAD remains `89663ee35c6fd81521526a1c23c629a8311630af`; uncommitted; awaiting user review and commit. No commits or pushes.


## Walkthrough improvement — optional KubeVirt API inspection

2026-11-14: user requested skipping VM/VMI exclusivity inspection when the corresponding CRDs are absent. The appliance path lists VMIs only; it now uses uncached API discovery, skips confirmed absent VMI resources, retains Pod checks, and fails closed on discovery/list errors or unsupported-only served VMI versions. Legacy VM recovery is unchanged. All 15 regression cases and the full local test/static/generation/build/Helm-render command passed exit 0. Updated image deployment/integration and target acceptance remain outstanding; the plan stays in review. Historical final-3 deployed-controller evidence predates this source improvement; no new deployment or operator-free target acceptance is claimed.


## Explicit commit authorization — 2026-11-14

After the walkthrough improvement and successful local validation, the user explicitly instructed “commit everything.” This authorizes recording the complete current working tree and supersedes the earlier no-agent-commit restriction for this operation. No push was requested. The plan remains in-review: deployment/target validation of the optional KubeVirt-discovery controller change is still outstanding. Historical no-commit and uncommitted statements above describe their earlier checkpoints.
