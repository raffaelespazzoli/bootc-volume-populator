---
title: 'Prove converter feasibility under the allowed security profile'
type: feature
ticket: 2
created: '2026-11-07'
status: built
baseline_revision: '7d8125be669e2b793423ff7acfc0de880114673b'
route: full
route_source: auto
risk: high
review: quick
review_source: pinned
lenses_ran: [quick]
review_loop_iteration: 0
context:
  - /home/rspazzol/git/bootc-volume-populator/_bmad/custom/bmad-build.toml
  - /home/rspazzol/git/bootc-volume-populator/_bmad-output/initiative-bootc-volume-populator/architecture-bootc-volume-populator/architecture-bootc-volume-populator.md
  - /home/rspazzol/git/bootc-volume-populator/_bmad-output/initiative-bootc-volume-populator/architecture-bootc-volume-populator/technical-design-bootc-volume-populator.md
  - /home/rspazzol/git/bootc-volume-populator/_bmad-output/initiative-bootc-volume-populator/architecture-bootc-volume-populator/shared-contracts-v1.md
---

<frozen-after-approval reason="human-owned intent — do not modify unless human renegotiates">

## Intent

**Problem:** Real converter feasibility under the allowed security profile is unproven. Story 1.1 verifies simulated bytes only.

**Approach:** Build and run an isolated, digest-pinned unified Image Builder worker experiment on administrator-selected OpenShift/Virtualization 4.22. Measure its invocation, source staging, persistent raw output, verification and reset contract for Story 1.4.

## Boundaries & Constraints

**Always:** Record actual platform z-streams, architecture, digests, admitted security profile, mounts/devices, commands and outcomes. Use separate request-owned scratch/output PVCs, bounded waits, no worker API token, and sanitized diagnostics before cleanup. Individually justify and obtain approval for any root/capability/broader-permission exception. Keep failed or unavailable checks unpassed.

**Never:** Privileged containers, host namespaces, hostPath, host block devices, nested builder pods, private source images, VM lifecycle or controller adapter implementation. Forbidden requirements fail the gate and reopen AD-6. Never substitute kind evidence for target conversion or claim release support.

**User-renegotiated exception (2026-11-08):** the isolated conversion worker may now be a disposable Fedora KubeVirt VM. Root and privileged builder containers are permitted inside that guest only. This supersedes the worker-VM-lifecycle prohibition above for the experiment; it does not authorize privileged Kubernetes containers, node policy changes, production controller integration, or lifecycle management of the converted target guest.

## Selected Environment

Use explicit context `etl7`; create `bootc-volume-upload` for controller/worker storage and `bootc-volume-upload-test` for tenant tests. Build a reusable amd64 bootc test image from a saved Containerfile. Publish every built image exclusively to `quay.io/raffaelespazzoli/<image-name>`; never push to the cluster registry. User makes new repositories public; wait for anonymous digest pulls before execution. Existing registry login is available; do not expose credentials.

Use `ontap-san`. Proposed initial experiment: separate Filesystem/RWO scratch 40Gi and output 20Gi PVCs; worker requests 2 CPU/8Gi memory, limits 4 CPU/16Gi. These are measured candidates, not support claims. Do not delete pre-existing storage.

</frozen-after-approval>

## Code Map

- `internal/worker/pod.go`: reuse separate volumes, Never restart and token-free security conventions; fixed fixture UID is not target-platform proof.
- `internal/fixture/output.go`: durability pattern only; deterministic fixture verification cannot validate a real disk.
- `test/integration/common.sh`, `docs/kind-fixture.md`: existing bounded diagnostics/lifecycle conventions; hardcoded kind context stays separate.
- Preserve API, provider/library and chart defaults.

## Tasks & Acceptance

**Execution:**
- [ ] `test/images/bootc/Containerfile` and `hack/prototype/Containerfile` — save reproducible test-source and converter-worker builds with pinned bases; publish `quay.io/raffaelespazzoli/bootc-volume-upload-test` and `quay.io/raffaelespazzoli/bootc-volume-upload-worker`, record digests and verify anonymous access after user visibility change.
- [ ] `hack/prototype/converter-preflight.sh` — validate explicit target/context, versions, public source, digest pins and isolated storage selections; fail closed.
- [ ] `hack/prototype/converter-worker.yaml` and `hack/prototype/run-converter.sh` — establish actual worker-local Image Builder invocation and output mapping; render inspectable manifests, capture admitted profile and bounded outcomes.
- [ ] `hack/prototype/verify-output.sh` — independently inspect persisted raw output after worker exit/remount; discover safe request-owned reset after interruption.
- [ ] `test/prototype/converter-harness.sh` — exercise missing inputs, unsafe profiles, timeout, partial output and ownership/reset guards without claiming target proof.
- [ ] `docs/converter-feasibility.md` — record reproducible invocation, permission justifications, measured output/reset contract and limitations, with sanitized evidence.
- [ ] Story Agent Record, this plan and initiative `sprint-status.yaml` — synchronize evidence and board-derived state after review/final verification.

**Acceptance Criteria:**
- Given selected target/storage/images, when the real worker runs, then recorded raw output survives worker exit and independent remount verification.
- Given the submitted and admitted pod, when security evidence is reviewed, then all mounts/devices/permissions are recorded and no forbidden access is used.
- Given interrupted conversion, when the isolated reset/retry procedure runs, then partial output cannot be accepted and no concurrent writer exists.
- Given unavailable/failed target or security evidence, when results are reported, then feasibility remains unpassed and dependent conversion work is blocked.

## Target Discovery

Read-only `kubectl --context etl7` checks: OpenShift 4.22.8; HyperConverged operator 4.22.9; amd64 nodes. `ontap-san`: Trident CSI, XFS, Immediate binding, Delete reclaim policy, expansion allowed. Both requested namespaces are absent (NotFound); creation is part of the approved experiment. Actual conversion/security checks remain unpassed.

## Implementation Notes

- 2026-11-07: User approved and continued. Explicit user authorization permits Quay image builds/pushes and etl7 experiment operations despite generic workflow no-remote-ops wording. No Git commits or Git pushes. Pause for user repository visibility changes and individually reviewed security exceptions.


## Plan Change Log

## Review Triage Log

Quick review, 2026-11-07: high=1, medium=2, low=0, false=0, maybe-false=0.

| Finding | Verdict | Disposition and evidence |
|---|---|---|
| Container nonroot override | medium | Patch: security validator now rejects container runAsNonRoot:false; targeted regression included, 11 tests passed. Worker image unchanged. |
| No successful conversion/remount/interruption evidence | high | Unmet execution gate, not a code claim to waive or repair by editing acceptance criteria. Recorded target failed at Podman clone before staging. Remains blocked pending individually approved next diagnostic; custom failed-gate policy governs. |
| Stale progress records | medium | Corrected Agent Record and synchronized generated mirror from fresh ticket board; blocked reasons preserved. |


## Verification

All commands ran at `/home/rspazzol/git/bootc-volume-populator` on 2026-11-07: clean-start, baseline suites, then planning. Starting revision is baseline_revision.

- `git status --porcelain=v1 --untracked-files=all`: exit 0, empty output.
- `GOPATH=/tmp/bootc-go GOMODCACHE=/tmp/bootc-gomod GOCACHE=/tmp/bootc-gocache timeout 300 make fmt-check vet lint generate-check build test helm-check`: exit 0; formatting, vet/lint, generation, build, race-enabled unit tests and Helm render/lint passed.
- `timeout 900 make --keep-going test-api test-integration helm-test`: exit 0; API validation, kind handoff/persistence/denial and Helm upgrade/uninstall/retention/reinstall passed. Used existing isolated `/tmp/bootc-fixture-tracer` kubeconfig/values and immutable key; no target-platform claim.

After implementation and last review fix, rerun both complete command groups plus the introduced harness and real target experiment. Post-review suites finished after the security-validator fix: code/build/unit/Helm-render exit 0, cluster group exit 2. Target gate failed as recorded below. A failed, missing or skipped required suite prevents built status.

Project policy: no agent Git commits or Git pushes; Quay image publication is explicitly authorized; preserve clean-start, baseline, development/review, final verification, then record/status gates. All delegated work inherits this policy. Leave changes uncommitted for user review.

### Implementation and target verification, 2026-11-07

All commands ran at the repository root unless specified. In execution order: implementation code/build/unit/Helm-render command group above exited 0; prototype suite reached 10/10; `timeout 900 make --keep-going test-api test-integration helm-test` exited 2 after integration and Helm population waits timed out. Those failures are retained at `/tmp/bootc-story12-integration-e2899583e8a9-diagnostics` and `/tmp/bootc-story12-helm-51dbaf2e93e8-diagnostics`. Exact start/end timestamps for these implementation suites were not recorded. The first failed claim later advanced without intervention; queue-delay cause remains unconfirmed.

Both Containerfiles built and published successfully; user made both Quay repositories public. Exact digests/build commands and anonymous cache-reusing pull limitations are recorded in `../../../../../docs/converter-feasibility.md`.

Target run `1183b264-374a-429f-ba9c-e3777696e774` ran 13:24:22–13:26:06 UTC: harness exit 1, worker exit 125. restricted-v2 admitted the intended profile; Podman failed `cannot clone: Operation not permitted` before staging/conversion. No raw output or remount/interruption proof. Exact commands, times, identities and admitted profile: `../../../../../docs/converter-feasibility-evidence.json`. Verify guard exited 1; read-only reset-check exited 0 without deleting or resetting storage. Both PVCs and failed pod retained. No security exception applied.

Post-review targeted test: `./test/prototype/converter-harness.sh`, exit 0, 11 tests. Post-review code/build/unit/Helm-render command group exited 0; complete cluster group exited 2 (integration and Helm population timeouts). Root-only follow-up proposal is inspectable at `/tmp/bootc-story12-root-only-proposal/README.md`, not applied; individual approval requested.

### Final checkpoint verification

After the last code fix, `GOPATH=/tmp/bootc-go GOMODCACHE=/tmp/bootc-gomod GOCACHE=/tmp/bootc-gocache timeout 300 make fmt-check vet lint generate-check build test helm-check` exited 0. Then `timeout 900 make --keep-going test-api test-integration helm-test` exited 2: API checks passed, integration timed out for fixture-4cf491400cf8-output, Helm lifecycle timed out for fixture-07affae76541-output. Preserved diagnostics: `/tmp/bootc-story12-postreview-integration-4cf491400cf8-diagnostics` and `/tmp/bootc-story12-postreview-helm-07affae76541-diagnostics`. No test resources deleted; no timeout extension or baseline-failure fix. Required final gates FAILED; story remains blocked.

Quick-review patch rechecked against actual code. Prototype suite: 11 passed. Final diff includes all untracked files at `/tmp/story12-review-3n35m2d8.diff`. No Git commits or Git pushes; current HEAD equals baseline. No root exception applied. Root-only proposal awaits the user's individual decision.

### Approved root-only diagnostic continuation

2026-11-07: User explicitly approved the concrete `/tmp/bootc-story12-root-only-proposal/README.md` proposal. This authorizes only UID0 with a dedicated SCC and namespace-scoped use binding for one fresh SA, retaining dropALL, RuntimeDefault, no privilege escalation, read-only rootfs, no token or host access, and fresh 40Gi/20Gi ontap-san claims. No other security exception is authorized. Execute as continuation of this approved experiment; prior failed kind/Helm gates remain unresolved. Root proposal execution is in progress; no success claim.

### Root-only continuation result

2026-11-07, 15:28:26.179823–15:28:26.618676 UTC: `python3 /tmp/bootc-story12-root-only-run.py` exited 1 on first read-only existence GET because etl7 API DNS resolution failed. Host-side `kubectl --context etl7 --request-timeout=15s get namespace bootc-volume-upload -o name` also exited 1; resolver `getent hosts` exited 2. No SCC, RBAC, SA, PVC or Pod created; admission and execution not reached. This is not a converter/root-profile result. Exact evidence is in docs/converter-feasibility-evidence.json and `/tmp/bootc-converter-root-ad7a2cf6-evidence`. Root-only approval remains valid for this proposal; no additional exception approved. Restore connectivity, then recheck absence/admission before execution.

Only documentation/evidence and status records changed in this continuation. JSON/YAML parsing and `git diff --check` passed; no implementation change warranted repeating the previously recorded suites. Prior final integration/Helm failures remain unresolved. HEAD unchanged; uncommitted; awaiting user review and commit.

### VPN-restored retry

User reported VPN restored and requested retry on 2026-11-07. Read-only etl7 namespace GET now exits 0. Retrying the unchanged approved root-only proposal, preserving earlier evidence and requiring fresh admission validation. Prior final-suite failures remain unresolved.

### Root-only attempts after VPN restoration

Connectivity GET passed. First approved UID0 attempt ran 2026-11-07 15:48:33.452487–15:49:32.568481 UTC, container exit 125 / runner exit 1: Podman could not create /run/libpod on read-only rootfs. This preceded cloning and did not establish cloning success. Actual server admission matched the approved dedicated SCC/profile; fresh claims and pod retained.

Minimal reproducible configuration fix: new `hack/prototype/containers.conf`, copied by worker Containerfile and selected by entrypoint; engine.tmp_dir=/scratch/run/libpod, image_copy_tmp_dir=/tmp (existing scratch mount). No added mounts, capabilities or security relaxation. Worker rebuilt/pushed to Quay with digest sha256:e5620a2a9d4388b9391119acc0c8a7c4fe81288ae705dd40f68fca024c147444; anonymous inspection and cache-reusing pull passed.

Second approved UID0 attempt ran 15:53:36.787754–15:54:25.041029 UTC, fresh pod converter-root-runtime-9a40fb31 and fresh claims, reusing SCC/SA/RBAC only after UID/spec checks. Runtime-directory failure resolved; Podman still failed cannot clone / cannot re-exec, container exit125 and runner exit1. No source staging/conversion, raw disk, remount or interrupted-conversion proof. Exact denied syscall and sufficient permission set remain unknown. No additional exception attempted.

Evidence directories: `/tmp/bootc-converter-root-ad7a2cf6-evidence-20261107T154833Z` and `/tmp/bootc-converter-root-runtime-evidence-20261107T155336Z`; sanitized exact commands/times/UIDs/profiles/logs in docs/converter-feasibility-evidence.json. Three failed pods, six PVCs, and the approved dedicated SCC/SA/RBAC retained. No deletion or Git commit/push.

Verification after runtime fix: `./test/prototype/converter-harness.sh` exit0 (12 tests); bash syntax/JSON/diff checks pass. Parent ran `GOPATH=/tmp/bootc-go GOMODCACHE=/tmp/bootc-gomod GOCACHE=/tmp/bootc-gocache timeout 300 make fmt-check vet lint generate-check build test helm-check`, exit0. Existing final kind/API/Helm deployment evidence remains the prior exit2; those suites were not repeated during the blocked security experiment. Final required gates remain unpassed; no built claim. Incremental quick-review result follows.

Incremental runtime-path review: initial reviewer did not complete inspection; a replacement bounded independent reviewer inspected containers.conf, Containerfile, entrypoint and tests, with no demonstrated findings. Parent also inspected path/config wiring. No review fixes pending for this increment; feasibility and earlier cluster-test gates remain blocked.

### Image-volume follow-up verification — 2026-11-08

User requested verification of etl7 image-volume support and Image Builder directory input. Live nonroot restricted-v2 probe `bootc-volume-upload-test/image-volume-probe-4056fa07` succeeded exit0, read bootc source files via read-only image volume, with no Podman or conversion. Current v87.0.0 runtime CLI help and pinned bootc resolver source show container-reference input and Podman run/mount, with no supported directory-source path. Full outcome in docs/image-volume-probe-evidence.json and feasibility docs. One completed probe pod retained; no extra PVC/SCC/RBAC or security exception. Conversion remains blocked, architecture unchanged. Documentation/evidence-only edits: JSON validation and diff-check passed; no application test rerun warranted. No commits or Git pushes.


### Authorized rootless/Fedora refactor — 2026-11-08

User explicitly requested refactoring the project to the demonstrated rootless nested
Podman approach and replacing the CentOS bootc example with Fedora bootc. This
supersedes the prototype restricted-v2 starting profile, not the forbidden host-access
boundaries or actual-conversion acceptance gates. Preserve historic evidence unchanged.
Rootless smoke proof: docs/rootless-podman-probe-evidence.json; UID1000, hostUsers:false,
SETUID/SETGID only after dropALL, mapping-helper allowPrivilegeEscalation:true,
container_engine_t with namespace MCS, procMount Unmasked, seccomp Unconfined,
readonly root, no token, no privileged/SYS_ADMIN/host devices/host paths. User approved
that profile and now its adoption. No further security broadening is authorized.

Implement in the prototype path; preserve simulated production-controller/chart
contracts until real conversion gates pass. Update active examples that name the
CentOS example to Fedora while retaining historic logs/digests as historic evidence.
Choose Fedora44 bootc from quay.io/fedora/fedora-bootc:44, verify upstream and resolve
an amd64 digest before pinning. Keep published test/worker repositories unchanged so
existing public visibility applies. No Git commits or Git pushes.

Required changes: rootless-capable Image Builder worker with configured UID1000 user,
subordinate IDs contained in the pod 65536-ID mapping, functioning newuidmap/newgidmap
helpers, writable scratch temp paths including /var/tmp, VFS and nested runtime settings.
Keep pinned Image Builder base unless a demonstrated blocker requires an explicit
recorded decision. Investigate CLI root requirements; if needed, execute build within
Podman's user namespace, never grant host-root privileges or extra outer capabilities.
Save repeatable build and run instructions. Use fresh 40Gi/20Gi ontap-san PVCs.

Harness must create narrowly scoped per-run SCC/SA/Role/RoleBinding for the exact
approved profile, require hostUsers:false, validate submitted AND effective admitted
security (including container overrides and SELinux), derive namespace MCS without
changing namespace policy, and account for extra resources in inventory/ownership
checks. Fail closed for broader permissions. Verification-only pods should remain
least-privileged rather than inherit converter exceptions unnecessarily. Add meaningful
regression tests for rejection of profile tampering, admission overrides and inventory
changes. Preserve failed evidence and storage, never claim a failed conversion succeeds.

Parent executes builds/publication and live experiment after implementation; implementer
handles code and targeted tests only. Parent records outcomes in docs/story/status and
runs final review and appropriate gates. Existing kind/Helm failures stay recorded until
actually retested or resolved; changing prototype does not silently waive them.

Refactor implementation checkpoint: prototype suite16/16 exit0; bash syntax, Python compile and diff-check exit0. Independent quick review follows. Parent builds/live conversion pending.


### Rootless refactor quick-review triage — 2026-11-08

| Finding | Verdict | Disposition and evidence |
| --- | --- | --- |
| Direct Image Builder UID1000 invocation has unproven setup requirements | high | Unmet experiment gate; no workaround or success claim. Parent verified v87 EnsureEnvironment relabel/mount setup. Actual live result to be recorded; preserve permitted profile and reopen AD-6 if forbidden requirements block it. |
| Resumed verify/reset lacks admitted converter validation | medium | Patch requested: revalidate recorded actual converter invocation/security before accepting output or reset. Metadata/UID-only owned() was insufficient on resumed paths. Regression required. |
| Conversion/remount/interruption criteria absent | high | Carried unmet execution gate. Rootless Alpine smoke is not converter/PVC proof. Story remains unpassed until actual evidence, regardless of unit tests. |


### Rootless/Fedora refactor checkpoint — 2026-11-08

Implemented approved profile in prototype only; production fixture/controller/chart
contracts unchanged pending conversion proof. Source changed to Fedora44 digest-pinned
base; worker remains pinned ImageBuilder87.0.0 with existing mapping helpers enabled,
UID1000 and subordinate IDs. Per-run converter and stricter verifier SCC/RBAC and
admission/inventory guards are reproducible. Review resume-admission patch completed;
17 targeted tests passed after patch. Parent inspected the patch and regression.

Published source digest2e897a67e6abe2d5084e864968d174e535e487b5baa0c028795949aaa9aa8606
and worker digest08ef57275250a6840757a8bacdf9b81ac7419db2816f1618297e5535517147be
under existing public Quay repositories. Both builds/pushes exit0. Anonymous inspections
and cached digest pulls exit0; no uncached-layer access claim. Exact evidence and logs:
../../../../../docs/rootless-refactor-evidence.json.

After the review patch: ./test/prototype/converter-harness.sh exit0 (17 tests), full
fmt-check/vet/lint/generate-check/build/test/helm-check group exit0. Complete
`timeout 900 make --keep-going test-api test-integration helm-test` exited2: API and
kind integration passed, Helm timed out on fixture-e84892a1c577-output. Diagnostics:
/tmp/bootc-rootless-refactor/helm-failure-diagnostics. Previous integration failures
are superseded by this pass; Helm remains unresolved. No unrelated cleanup/fix attempted.

Fresh target run6b369a00-3b10-4b6d-8131-04896e336343 stopped during render at the initial
read-only namespace lookup, 12:40:39–12:40:42UTC: etl7 rejected credentials. Independent
oc GET confirmed the authentication error. No target mutation occurred. User asked to
refresh local login; no credentials requested in chat. Live execution remains pending.
This failure proves nothing about the new converter/PVC profile. Keep story blocked,
not built; no raw/remount/interruption acceptance claim. HEAD equals canonical baseline;
uncommitted; awaiting user review and commit.

### Login-restored rootless conversion retry — 2026-11-08

User confirmed etl7/Quay login refreshed. Namespace GET passed. Fresh run453e6a52-00f8-48c5-ac1c-f2eb2fd33e92 passed preflight and admission; both ontap-san claims bound and worker running as approved. Rootless Podman initialized and began Fedora image staging. Outcome pending; no conversion success claim. Original authentication failure evidence preserved at /tmp/bootc-rootless-refactor/auth-failed-attempt and in repository evidence.


### Login-restored run completed — 2026-11-08

Run453e6a52-00f8-48c5-ac1c-f2eb2fd33e92 passed preflight, approved-profile admission,
rootless Podman initialization and anonymous Fedora44 staging to ontap-san scratch.
Worker converter-453e6a52 ran12:44:43–12:56:52UTC and exited1 at ImageBuilder setup:
`chcon system_u:object_r:root_t:s0 /scratch/cache/osbuild` returned Permission denied.
Termination result stage=converting, category=ConversionFailed. Harness run exit1;
verify exit1 correctly refused failed output; read-only reset-check exit0 confirmed
failed writer stopped and fresh-claim retry requirement. No raw disk accepted, no
verifier pod launched, no intentional interruption/recovery proof. No additional
permission or upstream-check bypass was applied.

This replaces authentication as the active blocker. Actual rootless staging/PVC mounts
passed; ImageBuilder conversion feasibility remains blocked under the approved profile.
Resources retained: one failed worker, two claims, separate converter/verifier SCC/SA/
Role/RoleBinding sets. Evidence: docs/rootless-refactor-evidence.json loginRestoredRun,
and /tmp/bootc-rootless-refactor/target-453e6a52-00f8-48c5-ac1c-f2eb2fd33e92.

This continuation changed only records/evidence. JSON/YAML validation and diff-check
passed; no code changed or additional unit/cluster suites warranted. Previous17 prototype
and local/API/kind passes remain; Helm lifecycle timeout remains unpassed. Status/mirror
synchronized from fresh ticket board. HEAD unchanged; uncommitted; awaiting user review
and commit. No built/done claim.


### Authorized resource/logging adjustment — 2026-11-08

User requested removal of worker CPU limit and more verbose Podman/ImageBuilder
progress, plus investigation of the SELinux denial. Keep CPU request2 and memory
request8Gi/limit16Gi. Remove only converter CPU limit. Enable pinned supported flags:
Podman --log-level=debug pull; ImageBuilder --verbose build --progress verbose.
Add timestamped stage boundaries so progress is recognizable in oc logs. Keep this
public-source-only prototype free of credentials and shell tracing. Increase bounded
captured log allowance to1MiB/all available lines to retain useful debug diagnostics;
never unbounded capture. Do not add TTY or any security exception.

Parent verified node AVC for prior run: denied { relabelto }, source
container_engine_t:s0:c9,c37, target root_t:s0, tclass dir, comm chcon. This confirms
missing SELinux policy permission, not an identified missing Linux capability. No
policy/SCC change authorized by a question asking what permission is needed.
Implement the small manifest/entrypoint/log-capture changes and focused tests/checks;
parent builds/publishes worker and records result. No full conversion rerun solely to
reproduce unchanged security failure. Preserve all previous evidence and failure gates.

### User-authorized VM-worker strategy experiment — 2026-11-08

User explicitly changed strategy: the conversion worker is a Fedora VM, cloud-init
starts conversion and powers off when done; investigate guest stdout through the
virt-launcher pod. This renegotiates the earlier no-worker-VM-lifecycle prototype
boundary for this isolated experiment only. Converted target-guest lifecycle and
production controller adaptation remain excluded. Do not alter existing node SELinux
policy or cluster-wide feature gates. Existing no-privileged-Kubernetes-worker/hostPath/
host-device boundaries remain; conversion runs as root inside the disposable guest.
A privileged Podman builder container INSIDE that guest is within this new VM isolation
boundary, not a privileged Kubernetes workload or access to cluster-node devices.

Live logging smoke already passed: hack/prototype/vm/serial-probe.yaml, Fedora44
quay.io/containerdisks/fedora@sha256:1217dcc8c58dbc3ca08e0323929b86f609506121adb01d0fd892232f2c0544f6.
Cloud-init redirected stdout/stderr to /dev/ttyS0; logSerialConsole:true streams to
virt-launcher guest-console-log container; runStrategy:Once stopped guest without restart.
Evidence /tmp/bootc-vm-serial-probe. Preserve this manifest and evidence.

Implement a separate inspectable VM conversion experiment under hack/prototype/vm,
not replacement of the existing pod harness. Explicit etl7, bootc-volume-upload working
namespace. Fedora44 guest containerDisk pinned as above. Existing Fedora bootc source
and published progress worker image digests in /tmp/bootc-rootless-refactor/source.digest
and /tmp/bootc-worker-progress.digest. Publish any newly built images only to user's Quay;
no new image required for this experiment. Need Podman in the Fedora guest; parent is
resolving a concrete package version. Do not silently use mutable unversioned packages;
record all guest package versions and source metadata in serial output.

Use fresh request-owned ontap-san RWO Block PVCs: scratch40Gi, output20Gi. StorageProfile
advertises Block. This is explicitly a candidate Block-output experiment, not a claim
that the original Filesystem-output contract works unchanged. Virtiofs PVC output would
require EnableVirtioFsStorageVolumes, absent on etl7; do not enable it. Attach virtual
disks with distinct validated serial IDs; format ONLY the fresh scratch disk inside
guest. Guard against missing/ambiguous disks and guest root disk aliases. Mount scratch
and place Podman storage, cache and raw intermediate artifact there. Output disk remains
unformatted until a valid complete raw artifact fits and is copied onto it. Never write
to any existing claim or node disk. This uses guest-visible PVC virtual disks only.

Cloud-init writes a script, starts it bounded by timeout, redirects both output streams
to /dev/ttyS0, and powers off on both success/failure while preserving an explicit result
(run ID/source digest/exit status/output bytes/SHA256). runStrategy:Once, no Kubernetes
CPU limit; reasonable 4 guest vCPUs/8Gi guest memory, memory limit16Gi. No credentials,
API token, guest login password, SSH service, host namespace or node policy change.
Guest network masquerade for public downloads. Rootful Podman pulls source into guest
scratch storage, then runs the existing pinned worker IMAGE with --user0 and explicit
/usr/bin/image-builder entrypoint (do not execute old rootless-only worker entrypoint).
Builder privileged INSIDE guest, label separation disabled inside guest only; source
store/cache/output bind mounts are guest paths. Use supported verbose flags. Verify
raw file with the existing verifier before copy, copy to output with fsync, compare
read-back SHA256 for exact artifact bytes, sync, then report result and power off.
The VM's Succeeded phase alone is not conversion success. Keep raw binary off serial.

Harness renders exact VM/PVC/cloud-init manifests, validates context/digest pins, uses
create-only unique names, records UIDs/admission/logs/events, streams guest-console-log,
bounds observation and stops only its owned VMI/VM on timeout. Retain all PVCs and evidence.
Capture actual console container and phases after shutdown; fail closed on missing or
failed result. Document guest privilege versus node isolation and Block-output design.
Add focused safety tests for disk guards, false success, pin/context validation, and
rendered constraints; run only relevant tests. Parent performs live attempt, review,
final evidence/story/status. No commits/pushes or cluster mutation by implementer.

### VM-worker quick review — 2026-11-08

- medium / patch: the captured Fedora console prefix includes OSC escapes; CSI-only normalization could reject the result marker. Add OSC normalization and a regression from the observed prefix.
- medium / patch: once the bounded console tail slides, prefix-only streaming stops reporting progress. Add overlap-aware deltas with a bounded-tail fallback and regression coverage.
- acknowledged gate: live conversion, independent persisted-output verification and interruption evidence are not yet established. Same-guest readback is not independent post-exit validation; keep these unpassed until directly demonstrated.

VM harness validation: eight focused tests and the existing 19 prototype tests passed; shell syntax and whitespace checks passed. Server dry-run identified the 2048-byte inline cloud-init limit; immutable per-run Secret packaging passed admission and was used for the live run.

VM review patches applied: OSC-prefixed result and bounded-tail rollover regressions pass (10 VM tests total). First conversion run reported bootstrap exit2 because DNF5 rejects repolist -v; flag removed. Second run powered off during metadata fetching without a result record, after serial-getty reset the console. No conversion/output success claimed. Investigating guest supervision before another fresh run.

Guest-supervision refinement: cloud-init masks serial-getty before launching a dedicated systemd service; the service inherits an append descriptor to ttyS0 without acquiring a controlling terminal, runs TERM=dumb, enforces a runtime bound, and powers off in ExecStopPost if the supervisor exits unexpectedly. Remove redundant unconditional cloud-init power_state. This follows observed premature shutdown but does not claim a confirmed getty root cause. Eleven focused VM tests pass.

### VM experiment final result — 2026-11-08

Successful conversion run `3567a01d-2884-4611-a4e2-93161328641d`: Fedora44 source and worker pulled from pinned public Quay refs, both SELinux relabels/mount setup passed inside guest, Image Builder wrote a 10Gi raw artifact, GPT verifier passed, output copy/fsync/readback matched SHA256 `fcf10b7d305f4122b6140aa862eec59179678c17f87b3995eb0f3772a26ca02d`, structured result exit0 and terminal VMI/launcher Succeeded.

Independent read-only verifier `49c5acec-56b3-46c3-86b1-148ee7dd9efc` passed both GPT tables/header checks and exact-length SHA256 on output PVC UID `aced1509-f1cd-4c65-8716-dd46f3e37c35`; terminal VMI/launcher Succeeded. This proves persistence after converter exit, not target OS boot or interruption/reset.

Detailed readable design/results: `docs/vm-worker-feasibility.md`; durable machine-readable evidence: `docs/vm-worker-evidence.json`. Harness/scripts: `hack/prototype/vm/`. Final focused validation: 19 existing + 11 VM + 5 verifier tests passed; bash syntax, Python compilation and whitespace checks passed. Follow-up review found no further concrete defects. Live admission identified a readOnly/readonly spelling mismatch before verifier creation; corrected and dry-run verified. Reusable verifier explicitly restricts bootOrder to utility root; live verification booted that Fedora Cloud root via default ordering.

Story remains blocked on remaining interruption/reset gate and unresolved previous Helm timeout; Block-output controller contract and production adapter are not silently adopted. No node policy changes, new SCCs, new image builds, commits or pushes. VM objects and claims retained.

### Adopted worker appliance variation — 2026-11-08

User selected the VM worker for future implementation with a prebuilt Fedora bootc worker OS: build bootc OCI image, convert to bootable VM disk, publish as Quay containerDisk, launch workers from its pinned digest and supply existing code through cloud-init. This is recorded in architecture AD-18 and `architecture-bootc-volume-populator/vm-worker-architecture.md`. The demonstrated Fedora Cloud VM remains prototype evidence; the new appliance build/publish/boot and cloud-init compatibility are pending. No image build, publication or controller refactor was performed by this documentation change.

### User-authorized interruption/retry gate — 2026-11-08

Run on etl7 with fresh ontap-san40Gi scratch/20Gi output and existing pinned Fedora Cloud/Quay images; preserve all previously successful claims. Add an explicit test-only fault hook after actual raw conversion/verification: copy and fsync first64MiB to output, emit an identity-bound fault-ready record, pause under the existing deadline. Halt only the matching VM UID. Prove old VMI/launcher cessation and no active namespace users before retry. Require failed/missing conversion result to be rejected; independently inspect partial output read-only where practical. Retry uses a new attempt and fresh claims, with successful full output/readback and shutdown; no in-place partial-output reuse. No production controller/protocol claim.

Separately inspect dr-orchestrator's minikube/KVM2/CRI-O/KubeVirt setup for a VM-capable test lane. Do not run its multisite setup or change existing clusters. Existing kind simulated Helm timeout remains unpassed; VM support alone does not explain it.

### Interruption/retry final verification — 2026-11-08

PASS: deliberate partial-copy halt `d5dd9939` after64MiB fsync/prefix readback; independent parent captured owned Running VMI/launcher before halt, preceding halt completion in recorded timestamps. Old writers ceased, namespace-wide oldclaim users absent, no successful conversion result accepted. Partial read-only diagnostic `3e16d2ea` matched prefix and rejected missing backup GPT. Retry `ef1a7c38` launched only after fresh eligibility checks, all VM/Secret/PVC names and UIDs differed, full10GiB conversion/GPT/fsync/readback succeeded and guest powered off. Independent read-only verifier `a102cb1b` matched GPT/hash after retry exit; both retry and verifier VMI/launcher Succeeded.

Acceptance criterion for interrupted conversion is now passed for discard-and-retry with fresh claims. No in-place prime reset or production controller retry is claimed. Live fault process predated the review guard patch; the separate parent observer executed the same fresh-running validation before halt and archived it. Reusable harness now performs that check internally.

Quick-review finding: medium/patch — a marker from an already-terminal worker could count as deliberate halt. Fixed with fresh UID/owner/Running and no-result checks before halt; regression added. Follow-up review of this fix and partial diagnostic found no further concrete bugs. Final focused checks:16 VM +5 verifier +4 partial +19 existing prototype tests =44 passed; shell syntax, Python compilation and whitespace passed. No Go/controller/Helm changes were made in this continuation, and the user selected work on gate1; old Helm failure is not waived or reported passed.

Evidence: `docs/vm-interruption-retry.md`, `docs/vm-interruption-evidence.json`; reusable commands in `hack/prototype/vm/README.md`. Read-only dr-orchestrator assessment: `docs/vm-test-environment.md`; KVM2/CRI-O/KubeVirt is the proposed VM test lane, needing pinned components/CSI Block handoff coverage and larger local disk/memory budget. No minikube deployment or other-project edits. HEAD remains `7d8125be669e2b793423ff7acfc0de880114673b`; no commits/pushes.

### Helm blocker resolved — 2026-11-08
User explicitly authorized continuing with existing uncommitted changes and refactoring the polling observer. The companion plan `../../../plan-event-driven-observer.md` records implementation, review and full final gates.

Replaced global polling with pinned controller-runtime v0.23.0 watches, indexed event mapping and per-request locks; retained library provisioning/handoff ownership and protected request validation. Added scoped ConfigMap watch RBAC and tests for mapping, startup/reconnect, retries, locking and independent cleanup.

Final ordered commands from repository root: `GOPATH=/tmp/bootc-go GOMODCACHE=/tmp/bootc-gomod GOCACHE=/tmp/bootc-observer-gocache timeout 600 make fmt-check vet lint generate-check build test helm-check` EXIT 0; `timeout 120 make test-api` EXIT 0; `timeout 900 make test-integration helm-test` EXIT 0. Logs: /tmp/bootc-observer-refactor/final-local.log, final-api.log, final-cluster.log. All ran after the final review fix. Prior focused 44 prototype tests remain applicable because prototype behavior was unchanged.

Helm fresh output verified in 32 seconds under unchanged deadline, with all 22 baseline records retained. Upgrade/uninstall retention/reinstall/adoption and independent reader verification passed. Evidence: docs/observer-helm-regression.md and docs/observer-helm-evidence.json. Quay digest: sha256:85b6f126d4b2cc87c400512e7849fd4c24d632f586632498e6dbc3390e03f79c.

Story feasibility and final verification gates are now passed under adopted AD-18. Status built means ready for user review, not epic closure or production support. Fedora appliance pipeline, production VM adapter, target consumer boot and minikube integration remain their separately recorded scope. HEAD unchanged at 7d8125be669e2b793423ff7acfc0de880114673b. Uncommitted; awaiting user review and commit.

## Code Review

### 2026-11-08

Code review complete: 0 decision-needed, 14 patch, 0 defer, 0 rejected. Four independent lenses completed. Full findings: docs/story-1.2-code-review.md. Prior tests passed; these inspection findings are open action items. Plan status is unchanged by the review workflow.

- [x] [Review][Patch] F1: Ambiguous VM creation escapes recovery (medium) [hack/prototype/vm/experiment.py:286] — An API create can succeed while the client times out. Creation is outside observation try/finally, so the harness can leave a running VM without recorded UID or halt/capture evidence. The guest runtime bound limits duration, but does not recover host ownership.
- [x] [Review][Patch] F2: Runtime VMI/launcher constraints are not checked (medium) [hack/prototype/vm/experiment.py:325] — VM template constraints are checked; instantiated VMI and launcher specs are only saved. Runtime admission can differ from the reviewed profile without the harness rejecting the run. Validate the approved runtime constraints, preserving explicitly permitted KubeVirt platform behavior rather than applying Pod-worker restrictions indiscriminately.
- [x] [Review][Patch] F3: Success precedes launcher termination (medium) [hack/prototype/vm/experiment.py:351] — Succeeded VMI and guest result suffice for result.json, even if launcher remains Running. render-verifier.py:41-43 then rejects the saved success evidence until a live refresh. Wait for the owned launcher terminal state before final success capture.
- [x] [Review][Patch] F4: VM platform discovery does not enforce preflight (medium) [hack/prototype/vm/experiment.py:272] — ClusterVersion and StorageClass are saved but their compatibility values are not checked, and Virtualization version is not validated. The etl7 context name alone cannot enforce the selected 4.22/ontap-san experiment prerequisites.
- [x] [Review][Patch] F5: Serial tail overwrites bootstrap evidence (medium) [hack/prototype/vm/experiment.py:340] — console.log is overwritten with the newest 1 MiB, discarding early package inventory/commands in a sufficiently verbose build. console_delta prints progress but does not retain a complete local evidence stream. Preserve incremental bounded chunks or durable bootstrap inventory and record gaps.
- [x] [Review][Patch] F6: Diagnostic capture stops at first failed API read (medium) [hack/prototype/vm/experiment.py:363] — capture() unconditionally runs in finally and stops on its first error, so later resources are never attempted. A halt error also replaces the top-level error. Python retains chained exception context, so the original exception is not wholly erased; independent best-effort capture and explicit failure records are still missing.
- [x] [Review][Patch] F7: Writer-side verifier only checks backup GPT signature (medium) [hack/prototype/verify-disk.py:56] — A backup header/table with the EFI PART signature but corrupt CRC or inconsistent contents passes inspect(); hashing the same artifact does not establish valid GPT redundancy. The separate VM reader has stronger checks, but writer and legacy Pod remount paths do not.
- [x] [Review][Patch] F8: Overlapping GPT partitions are accepted (medium) [hack/prototype/vm/guest-verify.py:86] — Partition ranges are individually within usable bounds but never compared with each other. CRC-valid overlapping layouts pass both structural probes and can be reported as verified. Add interval overlap checks; this remains integrity validation, not a bootability claim.
- [x] [Review][Patch] F9: Missing-namespace creation path is unreachable (medium) [hack/prototype/harness.py:304; hack/prototype/harness.py:303] — Initial namespace GET precedes the run-mode creation branch at 323-327. A fresh namespace fails before that branch can create it. Establish the namespace first for run mode, then read its allocated MCS. The approved working namespace is fetched before the later missing-namespace creation path, preventing clean-environment use. Same verified root cause as R9.
- [x] [Review][Patch] F10: Registry allowlist dot is a regex wildcard (medium) [hack/prototype/vm/experiment.py:27] — The quay.io regex leaves the dot unescaped in both VM and Pod harness validators (harness.py:42). Non-approved strings such as quayxio pass the intended registry allowlist; downstream resolution may fail or resolve elsewhere. Escape the literal hostname dot; do not characterize this as a proven exploitation of a different registry.
- [x] [Review][Patch] F11: GPT table allocation is not bounded (medium) [hack/prototype/verify-disk.py:40] — entry_size has alignment/minimum checks but no upper bound; count*entry_size is read in one allocation. A checksum-valid large table inside disk bounds can exhaust memory. Cap shape/read size as the independent VM verifier already does.
- [x] [Review][Patch] F12: VM safety suites are omitted from normal discovery (medium) [test/prototype/converter-harness.sh:4] — Discovery matches test_*.py; vm-harness.py, vm-verifier.py and vm-partial.py are excluded. Existing individual runs prove the recorded execution, but a future safety regression can pass this runner and CI. CI file is .github/workflows/ci.yml (reviewer said .yaml); inspection confirms it runs only the Go checks. Integrate the VM suites into normal automated offline checks.
- [x] [Review][Patch] F13: Callback/observer same-request serialization lacks regression (medium) [internal/provider/observer_test.go:163] — Lock primitive tests use literal same; unrelated progress test does not overlap a real callback with same-request reconciliation. Different key derivations could diverge without tests failing. Add deterministic channel-controlled callback/observer overlap coverage. This is a test gap, not a demonstrated current locking bug.
- [x] [Review][Patch] F14: Current reports contradict passing Helm evidence (low) [docs/vm-worker-feasibility.md:50; docs/vm-interruption-retry.md:24] — Current-status prose still calls the Helm lifecycle unresolved despite observer-helm-evidence.json and final story record reporting a pass. Update the current summary and retain old failures as explicitly historical. This report also says Helm verification remains outstanding. Together with vm-worker-feasibility.md:50 it conflicts with the final passing evidence; same stale-status root cause as R10.

### Rejected
None. Intent audit confirmed the bounded feasibility scope; missing production adapter/appliance implementation is not a defect in this story. Recorded target platform includes a custom virt-launcher image, so no stock-platform support claim is made.

### Review remediation authorized — 2026-11-08
User requested addressing all 14 recorded findings. Existing dirty-tree continuation remains authorized; do not commit or discard prior changes. Work is limited to harness safeguards, GPT verification, test discovery/CI, same-request lock coverage, and current evidence wording. Baseline HEAD remains 7d8125be669e2b793423ff7acfc0de880114673b. Baseline/full gates passed in the preceding observer repair; this turn will repeat affected tests and actual Helm lifecycle after final review. No new privilege exception or production VM integration is included.

### Review remediation complete — 2026-11-08
All F1–F14 resolved; full dispositions and coverage in docs/story-1.2-code-review.md. Independent inspection of both fix groups found no actionable defects. No deferred findings.

Final commands from repository root after final source fixes: `GOPATH=/tmp/bootc-go GOMODCACHE=/tmp/bootc-gomod GOCACHE=/tmp/bootc-observer-gocache timeout 600 make fmt-check vet lint generate-check build test helm-check` EXIT 0 (65 offline Python tests, complete Go race suite and local checks); `timeout 900 make test-api test-integration helm-test` EXIT 0 (API, fresh fixture handoff/persistence/denial, Helm upgrade/uninstall retention/reinstall/adoption). Logs: /tmp/bootc-story12-review-fixes/final-local.log and final-cluster.log. Evidence: docs/story-1.2-review-fixes-evidence.json.

VM create/error/security paths tested offline; recorded successful etl7 runtime objects replay through new guards. No new live conversion or GitHub-hosted workflow run is claimed. No new image was built: controller production code is unchanged by these fixes, and kind used the already-published controller digest. Existing real conversion evidence remains historical and separate.

HEAD unchanged: 7d8125be669e2b793423ff7acfc0de880114673b. Uncommitted; awaiting user review and commit. Story built, not done/accepted; no Git commits or pushes.

### Code review — 2026-11-09

Code review complete: 0 decision-needed, 4 patch, 0 defer, 0 rejected. Four lenses completed; edge-case and intent lenses identified no additional actionable findings. Full report: docs/story-1.2-code-review-2026-11-09.md. Prior 14 fixes retained. Inspection-only review; no rerun of tests or live experiments; plan status unchanged.

- [x] [Review][Patch][2026-11-09 F1] Pod create timeout can leave ownership unrecorded (medium) [hack/prototype/harness.py:350] — The retained Pod harness records inventory only after create returns. If creation succeeds but its response is lost, verify/reset-check rejects the incomplete inventory and the running worker requires manual investigation. The VM path has invocation-token recovery, but this executable Pod path does not. Its active deadline bounds execution; no unbounded writer or wrong-PVC write is established. Fix: Recover an ambiguous Pod create using invocation-specific ownership proof; preserve the recovered UID/evidence and reject foreign or preexisting objects.
- [x] [Review][Patch][2026-11-09 F2] Pod diagnostics stop at the first API failure (medium) [hack/prototype/harness.py:226] — The observation finally block fetches Pod, then events, then logs sequentially. Failure of the first GET or events prevents independent later captures even if those endpoints remain available. A new exception becomes the CLI failure; Python still retains the chained original traceback, so this is not total erasure of the original error. Fix: Collect Pod/events/logs independently, retain primary failure and record partial diagnostic failures, as the VM harness now does.
- [x] [Review][Patch][2026-11-09 F3] Protective MBR check accepts an empty partition table (medium) [hack/prototype/verify-disk.py:22; hack/prototype/vm/guest-verify.py:58] — Both verifiers check only the 0x55aa boot-sector signature before parsing GPT. A valid GPT with a zeroed MBR partition table passes despite lacking the protective 0xEE entry. GPT-only tools may still read it, but the promised protective-MBR integrity property is unverified and legacy tools can treat the disk as unallocated. Fix: Validate the protective MBR partition entry and artifact-sized coverage (including the standard size saturation rule), and add malformed-MBR fixtures for both verifiers.
- [x] [Review][Patch][2026-11-09 F4] Guest supervisor failure paths lack executable tests (medium) [test/prototype/test_vm_harness.py:67; hack/prototype/vm/guest-supervisor.sh:7] — Tests inspect supervisor/unit strings and parse handcrafted result JSON, but do not execute the supervisor for converter nonzero exit, timeout, or missing success file. A set -e regression would skip the structured failure result while current tests pass. This is a coverage gap, not a demonstrated current failure of the supervisor. Fix: Add isolated offline subprocess tests with stubbed converter/timeout/shutdown operations; assert exactly one structured failure record, expected exitCode, zero bytes and no success digest.

Rejected: none. Historical blocked records and explicitly deferred production features are not new scope defects.

### Follow-up review remediation complete — 2026-11-09

All four follow-up findings resolved. F1 records token-proven recovered create UIDs while preserving the primary error; F2 independently captures diagnostics with safe partial-error records; F3 validates protective MBR entries and artifact-sized coverage, including saturation; F4 executes the actual supervisor with real timeout and safe shutdown stubs. Added 13 tests (78 total). Independent inspection found no actionable issues.

Final local command: `GOPATH=/tmp/bootc-go GOMODCACHE=/tmp/bootc-gomod GOCACHE=/tmp/bootc-observer-gocache timeout 600 make fmt-check vet lint generate-check build test helm-check` EXIT 0. Final live command: `timeout 900 make test-api test-integration helm-test` EXIT 0, including fresh fixture handoff/persistence/denial and Helm upgrade/uninstall retention/reinstall adoption. Logs and claim identities: docs/story-1.2-review-followup-fixes-evidence.json.

No new live etl7 conversion or VM boot evidence claimed. No new image built; existing Quay controller image reused. HEAD remains 7d8125be669e2b793423ff7acfc0de880114673b. Changes uncommitted; plan remains built and board remains review, not done/accepted.
