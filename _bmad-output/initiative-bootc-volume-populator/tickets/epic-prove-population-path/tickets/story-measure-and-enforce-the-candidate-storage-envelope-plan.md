---
title: Measure and enforce the candidate storage envelope
type: feature
ticket: 5
created: '2026-11-10'
status: built
baseline_revision: '98de389ce2fcde12c076152771af2ea03d0d075f'
route: full
route_source: auto
risk: high
review: thorough
review_source: pinned
lenses_ran: [blind-hunter, edge-case-hunter, verification-gap, intent-alignment]
review_loop_iteration: 0
context:
  - /home/rspazzol/git/bootc-volume-populator/_bmad/custom/bmad-build.toml
  - /home/rspazzol/git/bootc-volume-populator/AGENTS.md
  - /home/rspazzol/git/bootc-volume-populator/docs/story-1.5-baseline-evidence.json
  - /home/rspazzol/git/bootc-volume-populator/_bmad-output/initiative-bootc-volume-populator/architecture-bootc-volume-populator/vm-contracts-v2.md
---

Current sizing authority: the **User-authorized sizing correction — 2026-11-10** amendment below supersedes the original fixed-profile interpretation. Earlier verification is historical; current verification is tracked in [the correction ledger](../../../../../docs/story-1.5-sizing-correction-evidence.json).

<frozen-after-approval reason="human-owned intent; approved 2026-11-10">

## Intent

Enforce a measured storage envelope; prove real Filesystem output and two-volume WaitForFirstConsumer (WFFC) placement.

## Boundaries & Constraints

User selected etl7: ontap-san for Block and ontap-nas for Filesystem; retain Story 1.4's image pins/resource limits. Start with 20Gi output, 40Gi Block scratch, previously observed 10Gi artifact, four guest CPUs, 8Gi guest memory and the existing deadline. Keep candidate claims limited to actual evidence.

Proposed scope: Block/RWO and Filesystem/RWO output, retaining Block scratch; isolated WFFC derivatives of each output class, with ontap-san Block scratch and no shared-class changes; existing namespaces/credentials and Quay-only controller/verifier publication. No user-disk publication or platform-security changes.

Preserve the two-field API, library-owned prime/handoff, one writer, immutable attempts, credential semantics, restricted verifier, retained failed storage and completed output. Preserve v1 fixtures and legacy v2 records; no retries/reopening expansion, Filesystem-scratch claim, arbitrary storage support or release-support claim.

No commits/pushes. Clean start and passing baseline precede development; final suites/records precede built. Require independent review and human-paced walkthrough.

## Fail-fast sizing

Never infer raw size from registry compressed bytes. Validate the pinned builder's manifest-only planning path with the resolved source digest and identical build configuration; derive logical raw disk bytes before conversion. Bootc planning may require pulling/unpacking inside the isolated guest, so it is not a registry-only check. Known measured profiles can reject requests before VM launch; unknown sizing fails closed. Check Block device capacity or Filesystem usable disk-file capacity plus measured overhead, and separately enforce measured scratch bounds. Freeze the sizing inputs/result; mismatch or runtime ENOSPC never permits handoff. No controller-side image execution.

## I/O & Edge-Case Matrix

| Scenario | Expected behavior |
| --- | --- |
| Measured candidate | Verify persistent raw bytes, then hand off to the expected original PVC/PV UID. |
| Unsupported image/profile, mode, class or capacity | Safe diagnostic rejection before conversion; no false readiness or compressed-size inference. |
| WFFC or incompatible placement | Preserve selected-node relationships; schedule both volumes without waiting prematurely for scratch binding; reject contradictions. |
| Changed invocation, stale identity, unsafe file or partial output | Fail closed; preserve trusted state and completed disks. |

</frozen-after-approval>

## Code Map

- `internal/provider/{provider,recovery,vm}.go`: duplicated storage admission, fixed scratch rendering, adoption and verifier validation.
- `internal/state/vm.go`, `cmd/controller/main.go`: fixed class/capacities; freeze candidate policy rather than reading mutable defaults during adoption.
- `internal/worker/vm.go`, `internal/worker/payload/convert.py`, `cmd/verifier/main.go`: disk guards and Block-only verifier. Reuse `internal/verify/disk.go` GPT/checksum checks.

## Tasks & Acceptance

- [x] `test/prototype/story15/`, `docs/story-1.5-evidence.md`: probe Filesystem mapping, capacity and restricted read access; measure duration, CPU, memory and scratch high-water use. Record sampling limits/headroom; stop for security/resource incompatibility.
- [x] `architecture-bootc-volume-populator/{vm-contracts-v2,architecture-bootc-volume-populator,technical-design-bootc-volume-populator}.md` under the initiative: define profile/placement and file/device contracts before consumers; version persisted semantics, retaining legacy decoding and the closed v2 outcome wire format.
- [x] New `internal/storage/profile.go`, `internal/state/vm.go`, `internal/provider/{provider,recovery,vm}.go`: centralize measured admission and manifest sizing validation; freeze sizes/mode/source/profile/placement; propagate selected-node constraints and validate scratch/prime topology without replacing scheduler/library ownership.
- [x] `internal/worker/vm.go`, `internal/worker/payload/{convert,supervisor}.py`, `cmd/verifier/main.go`: consume accepted geometry; verify read-only Filesystem files without symlink substitution; collect bounded sanitized measurements outside completion authority.
- [x] `cmd/controller/main.go`, `charts/bootc-volume-populator/{values.yaml,values.schema.json,templates/deployment.yaml}`: expose typed administrator candidate configuration with safe defaults and consistent validation.
- [x] Provider/state/worker/verifier unit tests, `test/prototype/`, `test/integration/`, `test/helm/`, `Makefile`: test matrix edges, compatibility, WFFC topology, safe negative sizing and target durability/handoff/boot. Add Story 1.5 commands.
- [x] `docs/story-1.5-evidence.md`, story Agent Record and initiative `sprint-status.yaml`: publish measured candidate limitations, exact pins, commands/exits, review dispositions and remaining unsupported cases.

Acceptance:
- Given each claimed candidate, when real conversion runs, then measurements, independent verification, original-claim handoff and external boot/readback pass at recorded pins.
- Given WFFC, when the original consumer selects placement, then prime, scratch and worker placement agree and population completes without a scratch-binding deadlock.
- Given undersized output/scratch or unavailable sizing, when checked, then reject before expensive conversion, record required/available capacity safely, and never hand off. Verify planned size against real output for each candidate.
- Given legacy records or changed configuration, when adoption occurs, then accepted inputs, identities, budgets and completed bytes remain unchanged.

## Implementation Notes

Historical fixed-profile implementation and its final verification gates passed (before the user-authorized sizing correction). Plan remains in-review until the user completes the required walkthrough; no commits were created.

2026-11-10: User approved the revised ontap-nas/manifest-sizing approach. Continuing the same baseline-verified run; existing planning changes belong to this run. Implementation begins; no commits or pushes.

## Plan Change Log

2026-11-10: User selected ontap-nas for real Filesystem tests and required fail-fast sizing; added manifest-planning validation and separate output/scratch checks. Plan remains draft.

## Review Triage Log

Initial independent review, 2026-11-10. Four lenses ran at inherited model capability; the fourth started after a slot freed. Each finding was classified before grouping.

| ID | Verdict | Evidence and route |
| --- | --- | --- |
| B1 startup scratch lookup | high | Enabled candidate startup calls log.Fatal on a failed/mismatched scratch-class read before either reconciler starts, blocking unrelated legacy recovery/cleanup. Patch the optional candidate lookup so it cannot terminate recovery; retain fail-closed new admission. |
| B2 subprocess ENOSPC category | medium | CalledProcessError still maps to ConversionFailed, while Python errno 28 has the new capacity category. Subprocess stderr suppression and generic failure are pre-existing; both paths reject handoff. Defer the pre-existing diagnostic limitation rather than add a credential-sensitive parser here. |
| B3 FIFO verifier open | low | O_RDONLY can block on a FIFO before f.Stat; the verifier deadline bounds it but unsafe file rejection is delayed. Patch with a direct nonblocking-open correction and FIFO test. |
| B4 oversized Block PV | medium | measuredPV accepts larger advertised Block capacity although the guest requires exact frozen capacity. Patch the comparison for Block and test the rejection; this does not broaden supported geometry. |
| B5 failed negative run leaves defaults | medium | An exception after negative configuration skips restoration at the tail of matrix.py, leaving the shared test release disabled/undersized. Patch bounded restoration in finally and retain both original failure and restoration outcome. |
| B6 evidence polling race | maybe-false | Capture requires seeing the verifier before cleanup; no minimum runtime is enforced. All measured 10Gi cases retained it, and no missed-capture failure was demonstrated. Defer as unverified medium; a fast completion/cleanup trace or controlled lifecycle test would settle reachability at the supported profile. |
| B7 orphan Secret audit | medium | audit_rejection checks persisted Secret references but only lists live VM/Pod/PVC objects. Patch a scoped metadata-only Secret absence check so an unrecorded copy/payload cannot evade the negative audit. |
| B8 retained audit identity | medium | audit.py checks node fields without comparing retained object identities to trusted attempt identities. Patch namespace/name/UID comparisons and substitution tests. |
| B9 storage read error tests | medium | Existing transient tests cover other reads; new checkMeasuredStorage original/prime/class/scratch/PV reads lack direct fault-injection tests. Patch tests proving no state/budget/resource mutations and successful recovery after read errors. |
| B10 architecture evidence wording | low | New architecture paragraphs still describe integrated evidence as outstanding without distinguishing the now-passed initial matrix from final verification. Patch the factual wording and retain the pending final gate. |
| E1 restoration after negative error | medium | Same verified failure path as B5; group with B5 and patch once. |
| E2 terminal consumer versus removal audit | medium | Story 1.4 stop_and_wait validly returns for UID-checked stopped/terminal objects; new audit requires removal booleans. Patch the audit to recognize validated exact-identity terminal cessation as well as removal, with tests. |
| V1 bound PV topology tests | medium | Pre-verified gap: changed node-affinity/mount-options checks lack prime/scratch negative tests. Patch table-driven tests requiring ErrRecovery for both bound PVs. |
| V2 guest failure-category tests | medium | Pre-verified gap: supervisor tests omit storageVersion and bypass bounded failure metadata. Patch slot-based tests for allowed, malformed, unknown and oversized metadata and exact persisted categories. |
| I1 both volumes delayed binding | false | The user-approved revised scope explicitly retains ontap-san Immediate Block scratch and WFFC output derivatives. Two-volume coordinated placement is implemented and observed; both-WFFC support was not authorized or claimed. |
| I2 general sizing range | false | The approved revision explicitly limits admission to measured candidates and fails unknown sizing closed; exact candidate sizing is the intended first result, not arbitrary-image minima. |
| I3 general topology | false | The approved plan and evidence limit claims to observed classes/placement and reject unmeasured topology. One observed node does not contradict the bounded acceptance claim. |
| I4 initial versus final acceptance | false | Pending final-harness/post-review verification is explicitly required and not claimed complete. This is the current workflow stage, not a missing implementation promise. |

Surviving patch groups: B1, B3, B4, B5/E1, B7, B8, B9, B10, E2, V1, V2. No intent-gap or bad-plan loopback is needed: these are direct corrections or tests within the approved behavior and add no public surface. B2 and B6 are deferred with their evidence limits.


Review patch disposition: all eleven patch groups were implemented and parent-inspected. Targeted controller/verifier/provider, matrix/audit and supervisor slot tests passed. Complete final verification passed and is recorded in [the final evidence ledger](../../../../../docs/story-1.5-final-evidence.json). Human walkthrough remains pending; no user acceptance is claimed.

## Design Notes

Validate manifest-only sizing with pinned tools: https://osbuild.org/docs/developer-guide/projects/image-builder/usage/. Probe Filesystem `disk.img` overhead/access: https://kubevirt.io/user-guide/storage/disks_and_volumes/.

## Verification

Baseline commands/exits/recovery and passing target acceptance: `docs/story-1.5-baseline-evidence.json`.

After the last review fix rerun complete `make test`, `make test-api test-integration test-credentials helm-test`, static/generation/build/render checks and new target matrix against final pins. Use writable caches and `GOFLAGS=-p=1` as recorded. Collect sanitized diagnostics before cleanup. Any failed, skipped or unavailable required check blocks completion. No baseline-only exemption establishes final success.


## User-authorized sizing correction — 2026-11-10

This amendment supersedes the fixed candidate image and exact-size admission interpretation above, including triage I2 and B4. The user explicitly requested corrections after rejecting the 10Gi raw / 20Gi output equality policy. Existing baseline gates belong to this same ongoing build; retain all existing work and HEAD. No commits or pushes. Prior final evidence is historical, not verification of this correction. Walkthrough Block 3 remains open.

**Authoritative intent:** accept customized bootc source images without a measured-source allowlist or hardcoded image-size ceiling. Derive required raw bytes from the pinned builder's generated manifest for the resolved source and identical build configuration; pass capacity when required bytes are at most requested PVC bytes and actual usable destination bytes. Larger PVCs are valid. A 12Gi manifest fits a 20Gi PVC; a 10Gi manifest fits a 30Gi PVC. Do not infer minimum output or scratch capacity from one successful experiment. Retain pinned builder/appliance, authorized credentials, supported storage topology and identity protections.

**Controller feasibility finding:** registry OCI metadata and generated osbuild disk manifests are different. The current pinned probe invokes image-builder manifest after source/builder pulls inside the isolated guest. Upstream usage requires local container storage and configuration is read inside the source filesystem (https://osbuild.org/docs/developer-guide/projects/image-builder/usage/ and https://osbuild.org/docs/developer-guide/projects/image-builder/advanced/bootc/sources-of-configuration/). There is no proven registry-only raw-size field. Do not add guessed compressed-size logic, execute tenant images in the controller, or claim pre-VM capacity proof. Keep authoritative planning before conversion in the guest. Controller performs supported mode/class, valid requested capacity, credentials/digest and configuration checks.

**Implementation requirements:**
- Remove exact 20Gi output, 10Gi artifact and measured source restrictions for new attempts; keep 20Gi/40Gi as test/default settings only where appropriate. Allow positive configured scratch capacity, enforcing only justified layout constraints. No generic scratch sufficiency guarantee; report actual exhaustion honestly.
- Derive and freeze manifest raw size per invocation inside the guest before conversion. Compare against requested and discovered usable capacity; do not reuse the one observed 393216-byte filesystem overhead as a universal constant. Preserve strict disk identity and bounded capacity parsing and reject arithmetic overflow; representation limits are not product size policy.
- Carry dynamic size through the bounded supervisor result, independent disk/GPT/hash verifier, provider completion and persisted recovery. Version semantics as necessary; preserve previously persisted v1 storage/legacy v2 attempts and successes with their original payload/validation. Never reinterpret old accepted records. An unknown pre-planning size must never authorize completion. Require produced artifact size to equal this attempt's manifest size, independently validate output, reject stale/wrong identity/results and retain writer cessation/handoff requirements.
- Update chart configuration/help and source admission wiring so a measured source flag cannot silently constrain arbitrary image requests. Preserve existing recovery and disabled-new-admission semantics explicitly.
- Update affected tests/harness/docs and mark old fixed-profile negative results as historical. Include different source digests, raw12Gi/output20Gi, raw10Gi/output30Gi, below/equal/above required boundaries, actual usable capacity smaller than request, >20Gi raw, larger backing PV, invalid/overflow sizes, dynamic scratch layout, manifest/build mismatch, forged/stale result, legacy recovery.
- Regression suites remain required. Target tests should demonstrate varied output request sizes and a non-10Gi manifest where feasible with isolated resources; retain etl7 ontap-nas Filesystem and ontap-san Block/scratch. Any unavailable target evidence remains explicit, never substituted by fixtures. No new image publication or cluster tests during implementation handoff: parent owns final target execution after review to avoid repeated long matrices.

**Implementation handoff scope:** implement correction and focused local tests, update technical contracts and evidence descriptions accurately, report exact commands/results and outstanding verification. Parent owns complete final suites, target execution, independent review and story/board synchronization. Read PRD, architecture and technical-design documents required by AGENTS.md before changes. Do not edit AGENTS.md. Preserve unrelated changes and previous evidence.


## Sizing correction independent review — 2026-11-10

Four fresh-context lenses ran against `/tmp/story15-sizing-review.diff`; all returned before triage. Earlier I2 is superseded by the user's explicit correction, not carried as a rejection.

| ID | Verdict | Evidence and route |
| --- | --- | --- |
| SB1 GPT backup cap | high | Go applies the protective-MBR 32-bit saturation to the 64-bit GPT backup address; valid >2TiB raw output fails. Patch full-width GPT address and bounded sparse-reader regression. |
| SB2 startup lookup retry | medium | A transient startup lookup disables only new admission until restart. This is the previously documented limitation of the optional startup prerequisite; recovery continues. Defer refresh/retry improvement; do not claim automatic reopening. |
| SB3 tiny scratch formatter | medium | GPT layout bound alone does not establish XFS format feasibility. Correct with pinned guest formatter dry-run and safe UnsupportedConfiguration before source processing, not an invented image-dependent minimum. |
| SB4 missing capacity diagnostics | medium | Guest overflow drops planned/available bytes; original-PVC diagnostics cannot show the required request. Complete dynamic bounded failure-size persistence/projection within the accepted sizing contract. |
| SB5 subprocess ENOSPC | medium | Carried B2: generic CalledProcessError remains fail-closed and unchanged; retain explicit documented diagnostic limitation. No credential-sensitive stderr parsing. |
| SB6 prebuild proof | medium | Harness absence of artifact/write stages does not positively distinguish planning failure from build failure. Add explicit planning/capacity-rejected/build-started markers and assert rejection precedes build. |
| SB7 standalone verifier20Gi | low | Historical standalone helper still has a fixed backing-size guard; production uses verify_gpt directly. Explicitly label historical entry point; do not claim dynamic support for it. |
| SB8 convert integration coverage | medium | Direct mocked convert.main flow is absent; add discovery/planning/build/write ordering and artifact-size mismatch tests. |
| SB9 stale guidance | low | UnsupportedConfiguration still advises measured source/capacity; update message to supported storage/tooling and manifest sizing. |
| SB10 stale completion notes | low | Prior final evidence predates correction; qualify prominent historical completion statements and current ledger. Parent record synchronization. |
| SE1 GPT backup cap | high | Same demonstrated full-width GPT defect as SB1; group patch. |
| SE2 failure size evidence | medium | Same demonstrated missing dynamic diagnostic bytes as SB4; group correction. |
| SV1 rendered dynamic config | medium | Pre-verified gap: Python manually supplies requestedBytes; Go rendering tests cover storage v1. Add parsing assertions on actual v2 userdata with nondefault sizes/source. |
| SV2 independent actual capacity | medium | Pre-verified gap: helper tests omit command's actual backing-capacity equality. Test real temporary-file capacity and failure result/exit. |
| SV3 GPT backup cap | high | Same demonstrated defect as SB1; group patch. |
| SI1 conditional pre-VM | false | Registry-only sizing feasibility condition is not met; guest planning is documented and earlier local probe establishes required image processing. No pre-VM capacity proof is claimed. |
| SI2 usable versus requested | false | User accepted the correction explanation including actual usable capacity; preventing writes beyond actual backing capacity is required, not an arbitrary sizing ceiling. |
| SI3 live arbitrary-size evidence | medium | Correctly pending: existing live matrix is historical. Parent must run new customized-source/different-size target evidence before completion. |
| SI4 both-volume WFFC | false | Carried I1: explicit revised scope uses Immediate Block scratch with WFFC output; no both-WFFC claim. |
| SI5 representation/resource bounds | false | No product size-policy ceiling does not promise unlimited physical resources or integers. Keep honest finite-resource/deadline and scratch limitations. |
| SI6 stale user guidance | low | Same SB9 diagnostic contradiction; group patch. |

Correction requirements are settled by user authorization. Preserve working dynamic protocol and legacy payloads; fix listed defects and verification gaps, then repeat final gates after last patch. Failure-size diagnostics require bounded per-attempt evidence, never completion authority, and must survive restart without altering frozen invocation. Keep the existing wire schema closed and validate all new failure fields. Scratch feasibility dry-run must use the pinned formatter in the guest before image pulls; no universal 40Gi or guessed image-based scratch minimum.


Sizing review fixes completed and parent-inspected. Full local unit/race tests passed (125 Python tests); import grouping was corrected and final formatting/static/generation/build/Helm render checks passed. New controller/verifier images are published and digest-verified. The customized public source plans 14,487,126,016 raw bytes in a real etl7 guest. Legacy/storage-v1 retained-record audit passed for 12 successful requests. Dynamic in-flight adoption with new admission disabled passed and defaults were restored. Current live conversion matrix remains running; no final target pass is claimed yet.


Parent follow-up finding SP1 (medium, patch): the chart globally required nonempty fixture.image even though VM-mode source resolution no longer consumes it. Moved only the minimum-length constraint into the fixture-mode conditional, preserving the field/default/type; added successful VM-empty and rejected fixture-empty render cases. Parent inspected the two-file patch; render/lint passed. No Go/Python/payload or published binary changed. The complete API/kind/credential/Helm lifecycle run passed before this chart-only correction; a fresh Helm lifecycle run is required and running afterward.


Parent follow-up finding SP0 (medium, patch): the adoption harness still toggled removed candidate.sourceDigest and searched the removed CLI flag. Updated it to candidate.enabled=false and the matching CLI argument, plus current harness instructions. The real in-flight adoption test then passed with exact request/attempt identities and fresh projection evidence; accepted defaults were restored. All applicable local/API/kind/credential checks and the fresh final Helm lifecycle now pass. Live target matrix completion remains the outstanding execution gate.

- Observer recovery: the original dynamic matrix command exited 2 after a read-only Kubernetes API timeout during Filesystem verification; the request subsequently succeeded. Added three bounded read-only retries (15 focused tests passed); mutation retries remain prohibited. Continuing from exact retained request, class and deployment identities in `/tmp/story15-sizing-resume.py`, preserving the passed Block case and original failure log.

- A second observer interruption exhausted all three read retries during Filesystem/WFFC. Three positive cases had fully passed; the final existing request and placement identities were retained. The API version endpoint also timed out, demonstrating cluster API unavailability beyond the observer. No conversion was repeated and no new resources were created during recovery checks.

- Verification checkpoint: three of four dynamic positive cases fully passed. Three additional bounded `/version` checks all timed out after observer retry exhaustion. Live verification is blocked by etl7 API unavailability; observer stopped, final existing Filesystem/WFFC request retained, both negatives unstarted. Recovery script `/tmp/story15-sizing-resume2.py` checks retained identities; final audit prepared at `/tmp/story15-sizing-final-audit.py`. Story remains in-review; no complete target pass or commit.

- 2026-11-11 investigation checkpoint: etl7 API access restored; exact-UID read confirms retained Filesystem/WFFC request succeeded. Full final-row harness acceptance and negatives remain pending. User requested source-level sizing research and language inventory before discussing controller extraction; no extraction or language rewrite performed.

### Final verification continuation — 2026-11-11

2026-11-11 — Final dynamic-sizing execution verification passed: all four storage/binding cases, both negative cases, restored accepted settings and final state audit. The Filesystem/WFFC case was repeated with a fresh request because the earlier API outage lost measurement/verifier evidence; its original successful output was preserved. The repeat includes independent persisted verification, original PVC/PV handoff, bounded measurements and external consumer boot/shutdown. The final audit checked 12 retained legacy completions plus six matrix requests (18 total), with unchanged HEAD. No production code changed in this verification continuation. Human walkthrough Block 3 remains open; Blocks 4–7 remain unvisited; no commits or pushes.

Commands: `python3 /tmp/story15-sizing-resume3.py` and `python3 /tmp/story15-sizing-final-audit.py`, both exit 0. Accepted defaults restoration passed. Exact identities, measurements, negative outcomes and the audit are retained in `docs/story-1.5-sizing-correction-evidence.json`. The prior local/API/kind/credential/Helm checks remain valid: this continuation changed evidence/documentation only. Status remains `in-review`.

### Walkthrough completion and commit authorization — 2026-11-11

The user explicitly accepted all seven walkthrough blocks, completed the walkthrough and requested “commit everything”. All required verification passed before acceptance. This later direct authorization supersedes the earlier no-agent-commit restriction for this commit. Story implementation is built; the follow-up appliance/Go refactor remains Story 1.13. The commit includes the requested appliance pull probe, its evidence and the follow-up story design.
