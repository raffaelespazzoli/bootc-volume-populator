---
id: 2
type: story
title: "Prove converter feasibility under the allowed security profile"
parent: epic-prove-population-path
covers: [R4, R5, R7, R12]
after: [1]
hitl: true
risk: high
---

# Prove converter feasibility under the allowed security profile

## Description

Using story 1 deployment conventions, build a digest-pinned unified Image Builder worker experiment on administrator-supplied OpenShift/Virtualization 4.22 access, public bootc image and candidate scratch/output PVCs. Discover actual invocation, raw output mapping, verification and safe reset requirements, recording z-streams and all mounts/devices/permissions. This bounded isolated experiment precedes controller adapter integration in story 4 and supplies its measured contract. Human security review must approve any root or added-capability exception individually; forbidden privilege or host access fails the gate and reopens AD-6. No private image is used before story 3.

## Requirements

Verify: Run the documented target-cluster experiment with bounded waits and sanitized diagnostics: real conversion writes persistent verifiable raw output under the reviewed allowed profile. Record actual invocation, worker digest and permissions. A failed or unavailable target/security check remains unpassed and blocks dependent converter work; kind success cannot substitute.

## References

- parent — _bmad-output/initiative-bootc-volume-populator/tickets/epic-prove-population-path/epic-prove-population-path.md

## Agent Record

### Identity and baseline
Codex (GPT-6), with implementation and quick-review subagents. Starting and current canonical revision: `7d8125be669e2b793423ff7acfc0de880114673b`.

### Implementation summary
Saved reusable pinned source and worker Containerfiles, restricted converter harness, disk-integrity verifier, fresh-claim retry guards, twelve prototype safety tests and sanitized runtime evidence. Published both user-approved Quay images; user made both repositories public. Anonymous manifest inspection and cache-reusing digest pulls passed. No Git commits or Git pushes.

### Changed/added/deleted files
Added all files below except sprint-status.yaml, which was updated. No deletions.

- `_bmad-output/initiative-bootc-volume-populator/tickets/epic-prove-population-path/tickets/story-prove-converter-feasibility-under-the-allowed-security-profi-plan.md`
- `_bmad-output/initiative-bootc-volume-populator/tickets/epic-prove-population-path/tickets/story-prove-converter-feasibility-under-the-allowed-security-profi.md`
- `docs/converter-feasibility-evidence.json`
- `docs/converter-feasibility.md`
- `hack/prototype/containers.conf`
- `hack/prototype/Containerfile`
- `hack/prototype/converter-entrypoint.sh`
- `hack/prototype/converter-preflight.sh`
- `hack/prototype/converter-worker.yaml`
- `hack/prototype/harness.py`
- `hack/prototype/requirements.txt`
- `hack/prototype/run-converter.sh`
- `hack/prototype/verify-disk.py`
- `hack/prototype/verify-output.sh`
- `test/images/bootc/Containerfile`
- `test/prototype/converter-harness.sh`
- `test/prototype/test_harness.py`
- `_bmad-output/initiative-bootc-volume-populator/sprint-status.yaml`

### Decisions and deviations
User approved context etl7, namespaces bootc-volume-upload and bootc-volume-upload-test, ontap-san, reusable test image and Quay-only publication. Plan approved. Dedicated worker build context fixes initial .dockerignore exclusion without ignore changes. Pinned Image Builder 87.0.0/osbuild 194 checked from actual binary. No architecture change. User-approved UID0-only diagnostic applied with dedicated narrow SCC-use grant; all other security restrictions retained. Scope remains an isolated experiment, not controller integration.

### Verification
Baseline clean-start and all applicable suites passed. Implementation and post-review code/build/unit/Helm-render groups passed. Prototype suite: 12/12 after runtime-path fix. Implementation cluster group exited 2 after kind integration and Helm lifecycle population timeouts; post-review complete cluster rerun also exited 2 (integration and Helm timeouts). Exact commands/order and preserved diagnostic paths are in the plan.

Actual etl7 restricted-v2 run failed: Podman cannot clone/re-exec, container exit 125, before staging/conversion. Both PVCs bound; failed pod and PVCs retained. Verify guard rejected the failed worker; reset-check passed read-only with no reset/deletion. Source local nonroot bootc lint failed Permission denied. No successful conversion, independent remount, interrupted-conversion recovery or boot proof. Exact target commands/times/profiles/UIDs and published digests are in docs/converter-feasibility-evidence.json and docs/converter-feasibility.md.

### Review findings and dispositions
Quick review: effective container runAsNonRoot override gap fixed and regression tested. Unmet conversion/remount/interruption criteria remain explicit execution blockers. Stale progress records corrected here and synchronized from the fresh board. Full triage in plan; no skipped finding.

### Risks, blockers and deferred work
Rootless Podman startup is blocked under the allowed profile. VPN restored. Approved UID0-only diagnostic ran twice; first hit /run/libpod read-only path, then after scratch-path remediation still failed clone/re-exec. Root alone is insufficient under the retained restrictions. No further exception applied. Required cluster checks have failed; cause is unconfirmed (delayed requests later advanced). No real output/reset contract may be adopted by Story 1.4. Post-review cluster checks failed; diagnostics retained separately as listed in the plan. Every additional security exception requires review; forbidden requirements reopen AD-6.

### Completion notes
Blocked/incomplete; no built or done claim. Changes are uncommitted; awaiting user review and commit. Board/plan is authoritative; sprint-status.yaml is a generated mirror. Existing experiment resources are retained without cleanup.

### Approved root-only continuation, 2026-11-07
User approved exactly the prepared UID0-only diagnostic and its narrow SCC-use grant. Execution stopped on the first read-only existence GET: API hostname could not resolve, reproduced on host. No cluster mutation, admission test or root worker execution occurred. Docs/converter-feasibility.md and docs/converter-feasibility-evidence.json contain exact commands/times/exits and scope. Plan/status mirror updated to blocked on infrastructure; earlier test failures remain. JSON/YAML and diff checks pass; no code or image changes, so no unrelated suite rerun. Approval persists for the same proposal after connectivity returns. No commits or Git pushes.

### VPN-restored diagnostic results
Two approved root-only runs executed with verified admission, first failing runtime-directory setup and second clone/re-exec after minimal scratch-path correction. Both before source staging/conversion. New worker digest and exact evidence are in the feasibility docs and plan. All three failed pods and six claims retained, plus narrow approved SCC/SA/RBAC. Normal harness still rejects root. Local full code/build/unit/Helm-render checks pass; 12 prototype tests pass; earlier final cluster-suite failures remain unpassed. Blocked pending a separately reviewed next security/architecture decision; all changes uncommitted.

Incremental configuration review completed by a bounded independent reviewer: no findings. Evidence JSON/YAML validation, fresh board/mirror comparison and final diff check passed. Current HEAD remains the canonical baseline; all changes uncommitted.

### Image-volume verification — 2026-11-08
Live etl7 image-volume probe succeeded under restricted-v2 without Podman; Image Builder 87.0.0 has no supported directory-source input in CLI/pinned resolver. Added docs/image-volume-probe-evidence.json; updated feasibility documentation and plan. One completed probe pod retained, no PVC/RBAC/SCC changes. This proves mounting only, not conversion; story remains blocked. JSON/diff checks pass; no commits.


### Rootless/Fedora continuation — 2026-11-08

User authorized adoption of the proven nested-Podman profile and Fedora bootc example.
Refactored prototype Containerfile, containers.conf, entrypoint, worker manifest,
harness, source Containerfile and tests. Added sanitized rootless smoke/refactor evidence;
updated feasibility docs and plan. Historical experiment records are preserved. No
production controller adapter or chart security change was made before conversion proof.

Both revised images built/published to existing public Quay repositories. Source is
Fedora44; worker remains ImageBuilder87.0.0/osbuild194, now UID1000 with mapping helpers.
Digests, commands and actual output are in docs/rootless-refactor-evidence.json.
Quick review's resumed-admission gap was fixed and covered by regression;17 prototype
tests passed. Final local code/build/unit/Helm-render checks passed; API/kind passed;
Helm lifecycle still failed by PVC timeout. Detailed commands/results are in the plan.

The target run stopped before mutations because etl7 credentials were rejected. User
login refresh requested; conversion/remount/interruption remain unproven. Broader
ImageBuilder setup requirements remain a risk, not bypassed. No further privilege
exception was added. Plan/status mirror remain blocked on actual gates. HEAD unchanged;
uncommitted; awaiting user review and commit.


### Login-restored validation outcome — 2026-11-08

Login refresh resolved the access blocker. The rootless worker was admitted on etl7,
both ontap-san claims bound/mounted, and Podman completed the anonymous Fedora44 pull.
The worker then failed ImageBuilder setup because chcon to system_u:object_r:root_t:s0
on /scratch/cache/osbuild was denied. Exit1/stage converting; no raw output accepted.
Verify correctly rejected the failed worker; reset-check passed without deleting any
storage. Resources and logs retained; exact result in docs/rootless-refactor-evidence.json
loginRestoredRun. No security escalation or code workaround was attempted.

Plan now blocked on the demonstrated ImageBuilder setup denial and existing Helm test
timeout, rather than login. Rootless staging is proven for the tested profile/node/PVCs;
conversion/remount/interruption gates remain unpassed. Documentation/evidence-only
continuation: parsing/diff checks passed; earlier code tests remain applicable.
Uncommitted; awaiting user review and commit.

### VM-worker strategy experiment — 2026-11-08

User authorized a disposable Fedora worker VM. Live etl7 conversion succeeded with pinned public Quay inputs; 10Gi raw output was copied to a fresh ontap-san Block PVC, flushed, and checksum-verified. A fresh offline read-only verifier confirmed GPT structures and the identical SHA256 after converter shutdown. Both guests powered off and their VMI/launcher completed. Guest stdout/stderr is available from virt-launcher's `guest-console-log` container. See `docs/vm-worker-feasibility.md` and `docs/vm-worker-evidence.json`.

The original SELinux failure is bypassed through guest isolation without node policy changes. This experiment does not yet adopt Block output in the production controller or prove interruption recovery/target OS boot; prior Helm lifecycle timeout remains unpassed. Final focused tests: 35 passed. No commits or pushes.

### Adopted worker appliance variation — 2026-11-08

User selected the VM worker for future implementation with a prebuilt Fedora bootc worker OS: build bootc OCI image, convert to bootable VM disk, publish as Quay containerDisk, launch workers from its pinned digest and supply existing code through cloud-init. This is recorded in architecture AD-18 and `architecture-bootc-volume-populator/vm-worker-architecture.md`. The demonstrated Fedora Cloud VM remains prototype evidence; the new appliance build/publish/boot and cloud-init compatibility are pending. No image build, publication or controller refactor was performed by this documentation change.

### Interruption/retry acceptance passed — 2026-11-08

Deliberately interrupted a real output copy after64MiB fsync; confirmed owned running worker before UID-bound halt and all old writers stopped. A separate read-only VM matched the persisted prefix and rejected incomplete GPT. A new VM with fresh claims then completed10GiB conversion, write/readback and shutdown; another read-only VM verified its GPT/SHA256 after exit. This passes the interruption/retry criterion for fresh-storage retry, not in-place reset or production recovery.

Readable/evidence records: `docs/vm-interruption-retry.md`, `docs/vm-interruption-evidence.json`. Final44 focused tests and syntax/compilation/whitespace checks passed; quick-review guard fix verified. Remaining story gate: unresolved Helm lifecycle validation. Minikube/KVM2 reference assessed in `docs/vm-test-environment.md`, not deployed; prior kind failure remains unpassed. No commits or pushes; baseline unchanged.

### Agent Record — observer repair and final gate completion, 2026-11-08

- Agent: Codex with implementation and independent quick-review agents. Baseline/current HEAD: 7d8125be669e2b793423ff7acfc0de880114673b.
- Implementation: event-driven request observation replaces whole-store polling/global locking. Unchanged library owns provisioning/handoff. Production VM adapter remains outside this repair.
- Changed implementation files: cmd/controller/main.go; internal/provider/observer.go, provider.go, recovery.go, rbac.go; charts/bootc-volume-populator/templates/rbac.yaml; generated config/rbac/role.yaml; go.mod and go.sum. Added internal/provider/locks.go, observer_test.go and observer_watch_test.go. No implementation files deleted.
- Records added/updated in this continuation: initiative plan-event-driven-observer.md; docs/observer-helm-regression.md; docs/observer-helm-evidence.json; docs/vm-test-environment.md (resolved fixture timeout); this story/plan and generated sprint-status.yaml. Earlier prototype changes preserved.
- Decisions/deviations: user authorized dirty-tree continuation and repair of baseline failure. Pin controller-runtime v0.23.0 compatible with client-go v0.35.0; add only protected-namespace ConfigMap watch permission. Use a fresh task Go cache after reproducible shared-cache linker SIGBUS. Publish controller only to Quay, anonymously verified; retain existing fixture worker/source.
- Verification: all final local/race/render, API, integration and actual Helm lifecycle commands exited zero after review fix; exact commands and logs in plan and structured evidence. Baseline Helm timeout now superseded by passing unchanged-deadline tests with old records retained.
- Review: one medium regression (projection error preventing terminal cleanup) fixed with independent cleanup plus joined errors; regression passed and follow-up inspection found no introduced bug.
- Remaining limitations: fixture validation is simulated, separate from prior real etl7 VM conversion/interruption proof; VM appliance pipeline, production adapter and broader VM integration suite remain future work. No remaining Story 1.2 verification blocker.
- Completion: built for user review; uncommitted; awaiting user review and commit. No Git commits or pushes.

### Agent Record — review findings addressed, 2026-11-08
- Agent: Codex with focused implementation agents and independent fix review. Baseline/current revision: 7d8125be669e2b793423ff7acfc0de880114673b. User authorized all 14 review fixes and continuation with existing changes.
- Fixed: ambiguous VM create recovery, admitted runtime checks, launcher completion, platform preflight, durable bounded serial evidence, independent diagnostics, complete/bounded GPT validation, overlap rejection, namespace bootstrap, literal registry allowlists, discoverable/CI-run VM tests, same-request concurrency regression, and stale Helm status prose.
- Changed: hack/prototype/harness.py, verify-disk.py, vm/experiment.py, vm/guest-verify.py, vm/README.md; Makefile; .github/workflows/ci.yml; README.md; test/prototype/test_harness.py; docs/vm-worker-feasibility.md, vm-interruption-retry.md, story-1.2-code-review.md; this story/plan and sprint-status.yaml. Added internal/provider/serialization_test.go and test/prototype/test_review_harness.py, test_gpt_verification.py, test_vm_review.py; renamed vm-harness.py, vm-verifier.py, vm-partial.py to test_vm_harness.py, test_vm_verifier.py, test_vm_partial.py with import updates. Added docs/story-1.2-review-fixes-evidence.json. No other deletions.
- Verification: final complete local/static/generation/build/Go race/65 Python/Helm-render command EXIT 0; actual API/integration/Helm lifecycle command EXIT 0 after source fixes. Exact commands and logs in plan/evidence. Two independent fix inspections found no actionable remaining issues. All F1–F14 checked off.
- Limits: VM failure paths are offline-tested and runtime policy is replayed against recorded target admission; no new live etl7 conversion or GitHub-hosted CI run. Target evidence remains scoped to the recorded platform including its custom launcher. No new permissions granted or images built; existing controller digest reused.
- Completion: no remaining review findings or test blockers. Built for user review; uncommitted; awaiting user review and commit. No Git commits or pushes.
