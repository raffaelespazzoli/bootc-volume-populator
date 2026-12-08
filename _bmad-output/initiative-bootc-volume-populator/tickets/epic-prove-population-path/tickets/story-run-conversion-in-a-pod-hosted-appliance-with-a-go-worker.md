---
id: 13
type: story
title: "Run conversion in a Pod-hosted appliance with a Go worker"
parent: epic-prove-population-path
covers: [R2, R3, R4, R5, R6, R7, R8, R9, R11, R12]
after: [5]
hitl: true
risk: high
refined: false
---

# Run conversion in a Pod-hosted appliance with a Go worker

## Description

Replace the VM/VMI-based conversion worker for new attempts with a Pod that launches a packaged VM appliance, and implement the project-owned launcher and guest runtime in Go. Complete feasibility, minimum security-profile discovery, packaging, controller integration and target acceptance within this story. Supply the proven worker identity, result and cessation contract to Story 1.6 retries and Story 1.7 cleanup. Platform owners provide target access and review measured security and external guest-boot evidence.

## Requirements

Verify: Deploy the pinned controller/chart/appliance on etl7 and populate original PVCs using Block ontap-san and Filesystem ontap-nas, including applicable Immediate and WaitForFirstConsumer cases. Demonstrate independent persisted-output verification, exact original-PVC/PV handoff and external consumer boot. Exercise insufficient capacity, private credentials, interrupted guest/QEMU execution, controller restart and retained-record upgrade compatibility. Record the actual minimum working security profile and failures of narrower profiles; run applicable Go, API, kind and Helm checks. Simulation, Pod exit or QEMU shutdown alone does not establish successful conversion.

1. **Feasibility and documented design** (R4, R7, R12)
   Given Story 1.5's completed storage and conversion baseline, when the new appliance is prototyped in this story, a Pod in the protected controller namespace boots a guest that runs the pinned conversion engine and accesses only the intended request volumes and selected credentials. Record the launch/backend, guest boot, networking, KVM provisioning, disk mapping and shutdown mechanisms. Update the adopted worker architecture, security policy and versioned contracts before integrating new attempts. Failed feasibility remains an unpassed story gate; it does not require work or changed acceptance in Story 1.5.

2. **Packaged Go runtime** (R4, R7, R9, R11, R12)
   Given a reproducible image build, when a new attempt starts, the digest-pinned appliance container already contains the Go launcher and the guest image with the Go worker and required conversion dependencies. Project-owned supervision, disk guards, command orchestration, sizing checks, output verification, result writing and measurements execute as Go binaries. Per-request configuration and authorized credentials are delivered as data, not injected executable Python. Pin source/build artifacts and record guest/image provenance. No runtime package installation is needed. Upstream tools retain their implementations; legacy payloads may remain solely for safe adoption of old attempts.

3. **Pod lifecycle and trusted results** (R3, R5, R6, R9)
   Given a new request, when the controller creates a worker, it creates the appliance Pod rather than a KubeVirt VM/VMI for that attempt. Freeze Pod UID, request/attempt identity, source/tooling digests and compatible guest/result contract. The launcher enforces deadlines, propagates cancellation and reaps QEMU and all writer processes. Missing, malformed, stale or contradictory results, Pod replacement, guest failure and launcher failure never authorize completion. Independent readback begins only after writer cessation is proven; retain trusted completion through library handoff.

4. **Storage and sizing behavior preserved** (R3, R4, R5, R12)
   Given the supported storage cases from Story 1.5, when the appliance runs, correct disk serial/identity guards, usable capacity and scheduler placement are enforced for Block and Filesystem mappings. The planned raw size must fit both PVC request and actual usable destination; build output must match that invocation's plan. Do not reintroduce fixed raw/image ceilings, source allowlists or assumed universal filesystem overhead. An undersized request fails before conversion starts, and runtime exhaustion cannot yield success. On success, independent verification and original-PVC/PV UID handoff pass, followed by external consumer boot and shutdown.

5. **Minimum required elevated profile** (R2, R7, R8, R11, R12)
   Given the user's 2026-11-11 authorization in the initiative Notes, when testing establishes the Pod's required permissions, deploy the smallest demonstrated working profile, allowing justified elevation in the controller namespace. Record UID, capabilities, privilege flags, SCC/SELinux/seccomp, mounts, devices, KVM resource access and residual risks, including why narrower tested choices fail. Bind permissions only to the dedicated worker identity; retain least-privilege controller RBAC and no worker Kubernetes API token. Tenant workloads cannot create or mutate these Pods or use the elevated profile. Reject unrelated PVC/Secret access, protect node resources outside the justified device/mount scope, and prove no credential leakage. Elevation itself does not fail this story's gate or require repeating the already-given authorization.

6. **Credentials and request isolation** (R2, R6, R8)
   Given explicit, default or anonymous registry selection, when credentials cross the Pod/guest boundary, preserve authorization before explicit copying, invalid-selection failure without fallback, read-only exposure and the existing per-attempt consumption/rotation behavior. Keep secrets out of images, user output, diagnostics and unprotected result channels. Concurrent requests cannot address each other's disks or credentials; one request has at most one writer.

7. **Upgrade and downstream handoff** (R5, R6, R8, R11)
   Given retained fixture, VM-worker, failed, active and completed records from the earlier runtime, when the controller/chart is upgraded or restarted, a documented and tested compatibility strategy preserves identities, budgets, verified results and completed disks without spawning a second writer. Keep old-attempt support until safe retirement; never silently reinterpret old schemas. Exercise uninstall/reinstall retention and adoption with the existing installation identity. Deliver the lifecycle, result, stop and cleanup contracts consumed by Story 1.6 and 1.7 without taking over their generalized retry/abandonment implementations.

8. **Reproducible acceptance** (R4, R5, R7, R9, R11, R12)
   Given the packaged runtime and chart, when the acceptance commands run, changed Go behavior, API contracts, simulated kind orchestration and Helm lifecycle checks pass, and separate real etl7 conversion/boot/security evidence covers the adopted profile. Retain bounded sanitized diagnostics before cleanup, exact image/version/resource identities and explicit failed/skipped gates. Hand reusable scenarios to the closing Story 1.12 suite; resource measurements describe this runtime rather than inheriting old performance claims.

## Boundaries

- Story 1.5 completes using its current VM/VMI implementation and existing acceptance scope. This story must not retroactively require appliance feasibility for its completion.
- Preserve the two-field BootcImage API, lib-volume-populator's prime/PV handoff ownership, original-PVC reporting, authorized credential semantics, trusted state, single-writer rule, immutable completed output and retained-failed-storage/manual-recovery boundary.
- The product ends at a populated PVC. Consumer VM creation remains an external acceptance activity; virtualization/device-plugin infrastructure is a prerequisite, not installed by the product chart.
- Go scope covers project-owned production launcher and guest application logic. Upstream QEMU, Image Builder, osbuild and bootc are consumed, not rewritten. Port directly affected tests and required image build tooling as needed; a wholesale rewrite of all development/BMAD scripts is not this story's completion gate.
- Controller-side extraction of Image Builder sizing is out of scope. Keep the authoritative pre-conversion sizing behavior from Story 1.5; appliance packaging does not solve image-dependent input discovery.
- No new general storage/topology or platform support claim. Use existing candidates and record differences introduced by the appliance.

## Design captured for implementation

The controller creates a worker Pod containing a Go supervisor and QEMU/KVM. The container image carries a purpose-built guest disk (and kernel/initrd if the chosen boot method needs them), with a Go worker and pinned Image Builder/osbuild/bootc dependencies. Attach request scratch and output PVCs to the Pod and expose them to the guest with validated identities. Give each attempt a disposable OS overlay; do not share writable guest OS state between requests. Deliver per-attempt configuration and selected credentials over an explicitly secured channel. Choose and document a bounded structured guest-result transport; diagnostic serial logs alone cannot authorize completion. After writer cessation, independently verify the persisted output and use the existing library handoff.

The reference projects demonstrate the container-packaged appliance pattern, not a ready-made bootc conversion guest. Pinned Forklift uses a fixed libguestfs appliance with a libvirt session backend at runtime; Soteria uses the direct libguestfs backend. Their exact SCCs and dependencies are not requirements to copy. Prototype a direct QEMU launch first unless a measured need justifies libvirt; select the backend within this story. KVM device-plugin access may retain an infrastructure dependency on KubeVirt even though new workers do not use its VM/VMI API.

Implement in bounded phases within this one requested story: establish the appliance/security proof; port and package the Go runtime with behavior-equivalence tests; integrate the versioned Pod lifecycle and upgrade path; run the storage, isolation and failure acceptance matrix. Publish the architecture/contract changes as part of the story, not as an unproven change to current runtime documentation.

## References

- parent — _bmad-output/initiative-bootc-volume-populator/tickets/epic-prove-population-path/epic-prove-population-path.md, Requirements, acceptance evidence and 2026-11-11 sequencing decision.
- decision — _bmad-output/initiative-bootc-volume-populator/initiative-bootc-volume-populator.md, Notes: 2026-11-11 appliance, Go scope and authorized security-profile exception.
- current architecture to supersede — _bmad-output/initiative-bootc-volume-populator/architecture-bootc-volume-populator/vm-worker-architecture.md, AD-18 worker delivery and security boundary.
- current contract to preserve/migrate — _bmad-output/initiative-bootc-volume-populator/architecture-bootc-volume-populator/vm-contracts-v2.md, worker/result identity, independent verification, recovery and dynamic sizing correction.
- reference implementation — https://github.com/kubev2v/forklift/tree/0e8caf7f218ee6f6585df7247e37ac4bfd4770ae, fixed appliance build, Go conversion wrapper and conversion Pod lifecycle.
- reference implementation — https://github.com/raffaelespazzoli/soteria/tree/8eebd4d23b6367aa18673ce0736f5a25be13df1b, IP rewrite fixed appliance, direct backend, KVM device request and scoped runtime security context.

## Notes

- Decision: 2026-11-11 — User requested one separate refactoring story, including feasibility in the story itself; preserve this integrated outcome rather than adding feasibility work to Story 1.5. Existing IDs remain stable; the build order is 1.5 → 1.13 → 1.6 → 1.7.
- Execution gate: Complete Story 1.5's outstanding acceptance and human walkthrough before the full refactor. The user subsequently authorized the focused image-pull feasibility probe below immediately; this does not mark Story 1.5 or this story complete.
- Open question: Exact guest boot/backend, credential/config transport and result channel are implementation design choices to settle and validate during this story. They are not requests for a separate preliminary story.
- Open question: Determine the minimum actual SCC/seccomp/SELinux/capability/device profile by experiment; the user has already authorized necessary scoped elevation.
- Human steps: Supply or restore etl7 access and any administrator-managed platform prerequisites; review recorded security and external boot evidence. Do not ask again for permission merely because the demonstrated minimum profile is elevated.
- Risk: High — lifecycle or isolation mistakes can corrupt disks, leak credentials or grant false readiness. Beyond the listed matrix, interrupt QEMU between output flush and result publication and verify independently that no handoff or second writer can occur.

- Validation: 2026-11-11 — Independent Ticket/Set/Dependencies review confirmed placement, stable IDs, unchanged Story 1.5 scope and sweep dependencies. Corrected older epic security acceptance rows and closing-suite wording to honor the future appliance decision. Structural board checks and whitespace validation passed; no implementation or target feasibility result is claimed.

- Focused feasibility: 2026-11-11 — User changed the timing and requested a live appliance image-pull test now. On etl7, a Pod directly booted the packaged guest through QEMU/KVM, anonymously pulled the pinned public bootc source into an empty OverlayFS Podman store, verified its digest and ran `/usr/bin/true` from the image. Guest, QEMU and Pod completed successfully. The outer Pod used `restricted-v2`, namespace-assigned nonroot UID, RuntimeDefault seccomp, dropped ALL capabilities and no API token. No VM/VMI or PVC was created. This proves the focused pull/run path, not full conversion, PVC mapping, private credentials or the production Go contract. See `docs/appliance-pull-probe-evidence.json` and `hack/prototype/appliance-pull/README.md`; earlier failed probe attempts and launcher corrections are retained in the evidence.


## Agent Record

### Identity and baseline

Codex; exact model identifier unavailable. Canonical baseline: `89663ee35c6fd81521526a1c23c629a8311630af`. Clean-start and baseline gates passed before this continuing run's changes. No commits or pushes.

### Work summary

Implemented the packaged Go launcher/guest, direct QEMU appliance, versioned request/result contracts, independent verification, frozen-runtime dispatch/recovery, Helm configuration and packaging/acceptance tooling. All four thorough review lenses completed; accepted findings were fixed. Final local/API/kind/credentials/actual Helm lifecycle and real target matrix passed. Fresh mixed-runtime adoption, both verified handoffs and external boot/shutdown passed, followed by exact configuration and appliance-leader restoration.

### Changed files

Exact changed/added inventory (no deleted files):

- `.dockerignore`
- `Makefile`
- `_bmad-output/initiative-bootc-volume-populator/architecture-bootc-volume-populator/appliance-contracts-v3.md`
- `_bmad-output/initiative-bootc-volume-populator/architecture-bootc-volume-populator/architecture-bootc-volume-populator.md`
- `_bmad-output/initiative-bootc-volume-populator/architecture-bootc-volume-populator/technical-design-bootc-volume-populator.md`
- `_bmad-output/initiative-bootc-volume-populator/architecture-bootc-volume-populator/vm-worker-architecture.md`
- `_bmad-output/initiative-bootc-volume-populator/deferred-work.md`
- `_bmad-output/initiative-bootc-volume-populator/sprint-status.yaml`
- `_bmad-output/initiative-bootc-volume-populator/tickets/epic-prove-population-path/tickets/story-run-conversion-in-a-pod-hosted-appliance-with-a-go-worker-plan.md`
- `_bmad-output/initiative-bootc-volume-populator/tickets/epic-prove-population-path/tickets/story-run-conversion-in-a-pod-hosted-appliance-with-a-go-worker.md`
- `_bmad-output/initiative-bootc-volume-populator/walkthrough-story-1-13/walkthrough-story-1-13-log.md`
- `_bmad-output/initiative-bootc-volume-populator/walkthrough-story-1-13/walkthrough-story-1-13.md`
- `build/appliance/Containerfile`
- `build/appliance/Containerfile.composer`
- `build/appliance/Containerfile.guest`
- `build/appliance/Containerfile.packager`
- `build/appliance/Containerfile.verifier`
- `build/appliance/appliance-worker.service`
- `charts/bootc-volume-populator/templates/controller.yaml`
- `charts/bootc-volume-populator/templates/rbac.yaml`
- `charts/bootc-volume-populator/values.schema.json`
- `charts/bootc-volume-populator/values.yaml`
- `cmd/appliance-launcher/main.go`
- `cmd/appliance-worker/main.go`
- `cmd/appliance-worker/main_test.go`
- `cmd/controller/main.go`
- `cmd/verifier/appliance.go`
- `cmd/verifier/main.go`
- `config/rbac/role.yaml`
- `docs/story-1.13-acceptance-index.json`
- `docs/story-1.13-baseline-evidence.json`
- `docs/story-1.13-evidence.md`
- `docs/story-1.13-resume-evidence/README.md`
- `docs/story-1.13-resume-evidence/adopted-appliance-observed.json`
- `docs/story-1.13-resume-evidence/candidate-values.json`
- `docs/story-1.13-resume-evidence/coexistence-commands.json`
- `docs/story-1.13-resume-evidence/coexistence-final-evidence.json`
- `docs/story-1.13-resume-evidence/coexistence-restoration.json`
- `docs/story-1.13-resume-evidence/coexistence-result.json`
- `docs/story-1.13-resume-evidence/coexistence.log`
- `docs/story-1.13-resume-evidence/coexistence.py`
- `docs/story-1.13-resume-evidence/complete-matrix-resumed.log`
- `docs/story-1.13-resume-evidence/complete-matrix.log`
- `docs/story-1.13-resume-evidence/complete-matrix.py`
- `docs/story-1.13-resume-evidence/diag4-all-results.json`
- `docs/story-1.13-resume-evidence/diag4-positive-results.json`
- `docs/story-1.13-resume-evidence/final-observed-values.json`
- `docs/story-1.13-resume-evidence/finalize-evidence.py`
- `docs/story-1.13-resume-evidence/inspect-retained.py`
- `docs/story-1.13-resume-evidence/legacy-consumer-diagnostic.json`
- `docs/story-1.13-resume-evidence/legacy-retained-record.json`
- `docs/story-1.13-resume-evidence/matrix-commands.json`
- `docs/story-1.13-resume-evidence/post-review-immediate-recovery.json`
- `docs/story-1.13-resume-evidence/reboot-inspection.json`
- `docs/story-1.13-resume-evidence/recover-consumers-resumed.log`
- `docs/story-1.13-resume-evidence/recover-consumers.log`
- `docs/story-1.13-resume-evidence/recover-consumers.py`
- `docs/story-1.13-resume-evidence/restoration.json`
- `docs/story-1.13-resume-evidence/restored-candidate-values.json`
- `docs/story-1.13-resume-evidence/resumed-matrix-result.json`
- `docs/story-1.13-resume-evidence/story113-review-diag3-block-wffc/placement-delete-options.json`
- `docs/story-1.13-resume-evidence/story113-review-diag3-block-wffc/placement-stopped.json`
- `docs/story-1.13-resume-evidence/story113-review-diag3-block-wffc/placement.json`
- `docs/story-1.13-resume-evidence/story113-review-diag3-block-wffc/pv.json`
- `docs/story-1.13-resume-evidence/story113-review-diag3-block-wffc/pvc.json`
- `docs/story-1.13-resume-evidence/story113-review-diag3-block-wffc/record.json`
- `docs/story-1.13-resume-evidence/story113-review-diag3-block-wffc/recovery-command.json`
- `docs/story-1.13-resume-evidence/story113-review-diag3-block-wffc/recovery-result.json`
- `docs/story-1.13-resume-evidence/story113-review-diag3-fs-wffc/placement-delete-options.json`
- `docs/story-1.13-resume-evidence/story113-review-diag3-fs-wffc/placement-stopped.json`
- `docs/story-1.13-resume-evidence/story113-review-diag3-fs-wffc/placement.json`
- `docs/story-1.13-resume-evidence/story113-review-diag3-fs-wffc/pv.json`
- `docs/story-1.13-resume-evidence/story113-review-diag3-fs-wffc/pvc.json`
- `docs/story-1.13-resume-evidence/story113-review-diag3-fs-wffc/record.json`
- `docs/story-1.13-resume-evidence/story113-review-diag3-fs-wffc/recovery-command.json`
- `docs/story-1.13-resume-evidence/story113-review-diag3-fs-wffc/recovery-result.json`
- `docs/story-1.13-resume-evidence/watch-adopted.log`
- `docs/story-1.13-resume-evidence/watch-adopted.py`
- `docs/story-1.13-resume-evidence/wrapper-exits.json`
- `hack/worker-appliance/build-go.py`
- `hack/worker-appliance/compose-retained.py`
- `hack/worker-appliance/finalize-composed.py`
- `hack/worker-appliance/oci-compose.py`
- `hack/worker-appliance/oci-pack.py`
- `hack/worker-appliance/package.py`
- `hack/worker-appliance/publish-retained.py`
- `internal/appliance/auth_test.go`
- `internal/appliance/config.go`
- `internal/appliance/config_test.go`
- `internal/appliance/diagnostics.go`
- `internal/appliance/diagnostics_test.go`
- `internal/appliance/disks.go`
- `internal/appliance/disks_test.go`
- `internal/appliance/guest.go`
- `internal/appliance/launcher.go`
- `internal/appliance/measure.go`
- `internal/appliance/measure_test.go`
- `internal/appliance/persistence.go`
- `internal/appliance/persistence_test.go`
- `internal/appliance/planning.go`
- `internal/appliance/planning_test.go`
- `internal/appliance/process.go`
- `internal/appliance/process_test.go`
- `internal/appliance/publication_test.go`
- `internal/appliance/supervision.go`
- `internal/appliance/supervision_test.go`
- `internal/protocol/appliance.go`
- `internal/protocol/appliance_test.go`
- `internal/provider/appliance.go`
- `internal/provider/appliance_discovery_test.go`
- `internal/provider/appliance_recovery.go`
- `internal/provider/appliance_test.go`
- `internal/provider/credentials.go`
- `internal/provider/credentials_test.go`
- `internal/provider/observer.go`
- `internal/provider/provider.go`
- `internal/provider/rbac.go`
- `internal/provider/recovery.go`
- `internal/provider/storage.go`
- `internal/state/appliance.go`
- `internal/state/appliance_test.go`
- `internal/state/record.go`
- `internal/state/store.go`
- `internal/state/vm.go`
- `internal/storage/profile.go`
- `internal/verify/appliance.go`
- `internal/verify/appliance_test.go`
- `internal/worker/appliance.go`
- `test/helm/render.sh`
- `test/prototype/story113/Containerfile`
- `test/prototype/story113/README.md`
- `test/prototype/story113/adopt.py`
- `test/prototype/story113/audit.py`
- `test/prototype/story113/audit_failure.py`
- `test/prototype/story113/boot.py`
- `test/prototype/story113/consumer.py`
- `test/prototype/story113/failure.py`
- `test/prototype/story113/isolation.py`
- `test/prototype/story113/launch-probe.sh`
- `test/prototype/story113/matrix.py`
- `test/prototype/story113/observe.py`
- `test/prototype/story113/probe.py`
- `test/prototype/story113/profile.py`
- `test/prototype/story113/qemu_fdset.py`
- `test/prototype/story113/rotation.py`
- `test/prototype/story113/wait_verify.py`
- `test/prototype/test_appliance_finalization.py`
- `test/prototype/test_appliance_guest_unit.py`
- `test/prototype/test_appliance_oci_compose.py`
- `test/prototype/test_appliance_oci_pack.py`
- `test/prototype/test_appliance_probe_acceptance.py`
- `test/prototype/test_appliance_publication_evidence.py`

### Decisions and deviations

New attempts use schema-3 state and schema-4 appliance results, preserving old VM state/results. The measured outer profile is restricted-v2, nonroot, no added capabilities or API token, with externally supplied KVM. Guest root runs the pinned builder inside the disposable appliance. Default credentials remain live read-only projections. Filesystem output uses an exclusive disk.img with measured capacity and mode 0666 for the tested consumer. Reusable tooling alone was published to Quay. Cluster-side verified packaging replaced a slow host API-stream transfer; failed earlier candidates remain documented. Healthy helper shutdown needed a measured five-second bounded rendezvous. Result publication now distinguishes committed failure from uncommitted error, preventing an uncommitted result from authorizing clean shutdown.

### Verification

Baseline: full unit/static/generation/build, API/kind/credentials, real Helm lifecycle and legacy etl7 suites passed before changes; exact commands/exits are in `docs/story-1.13-baseline-evidence.json`.

After the last review fix, `GOTOOLCHAIN=go1.27.3 GOFLAGS=-p=1 GOPATH=/tmp/bootc-go GOMODCACHE=/tmp/bootc-gomod GOCACHE=/tmp/bootc-gocache timeout 1800 make test fmt-check vet lint generate-check build helm-check` passed exit 0 (144 Python tests and Go race/static/generation/build/Helm render checks). Fixture rebuilding passed with authorized host access after its sandbox prerequisite failure. The same Go environment with `timeout 7200 make test-api test-integration test-credentials helm-test` passed exit 0, including actual Helm lifecycle tests.

Final-3 packaging, four credential rotations, six runtime failures and minimum-profile/isolation probes passed. Runtime binaries remained byte-identical after later packaging-tool/test/documentation changes. The fresh post-review target matrix completed through explicitly recorded continuation after DNS/auth interruptions and reboot: both earlier Immediate rows passed; fresh Block/Filesystem WFFC rows passed unchanged full audits; both negatives passed. `python3 docs/story-1.13-resume-evidence/complete-matrix.py` and `python3 docs/story-1.13-resume-evidence/coexistence.py` each completed exit 0. Coexistence proved mode change/uninstall/reinstall retention, completion and external boot/cessation for both runtimes, then exact Helm values and appliance-mode leader restoration.

All commands ran from `/home/rspazzol/git/bootc-volume-populator`. Exact commands, ordering, exits and sanitized outcomes are consolidated in `docs/story-1.13-acceptance-index.json` and `docs/story-1.13-resume-evidence/`. Earlier raw `/tmp` logs were lost on reboot; previously recorded outcomes are distinguished from newly captured proof. Bulky current snapshots persist under ignored `bin/story113-resume/`. No failed command is relabeled as passed.

### Review findings and dispositions

All four independent lenses completed: blind hunter, edge cases, verification gaps and intent alignment. The sibling plan records a separate disposition for all 19 observations. Seven accepted entries were fixed: original compilation provenance, cross-build lineage checks, explicit Linux/amd64 compilation, two provider regression gaps, outer-versus-guest resource documentation and durable acceptance evidence. Focused packaging tests and provider race tests passed; production Go behavior did not change. Eleven entries were rejected with evidence or the explicitly excluded generalized-cleanup scope. One medium, unverified directory-entry crash-durability question was recorded in the initiative deferred-work ledger; it is not a demonstrated supported-target defect. Root reread the complete implementation diff and the 1,131-line review-fix delta, including new tests and evidence.

### Risks, blockers and deferred work

No remaining build gate is blocked. DNS/auth interruptions and host reboot required diagnostic resumption; completed outputs were preserved. One fresh Filesystem diagnostic failed safely during builder preparation/pull with unknown underlying cause; later identical-pin full diagnostic runs passed. Historical raw `/tmp` logs are unavailable after reboot, with summarized evidence and boundaries retained in the repository.

One medium, unverified directory-entry crash-durability question remains deferred, along with the explicitly documented ambiguous-writer/manual-recovery limits. Support evidence is limited to the tested etl7 restricted profile, amd64/BIOS, ontap-san Block and ontap-nas Filesystem RWO cases. Generalized retry and abandonment cleanup remain successor-story work. Packaging provenance fixes were tested offline; existing final-3 runtime artifacts were not republished or misrepresented as a new build.

### Completion notes

Built after all final gates and records; not marked done and the epic remains open. Changes are uncommitted; awaiting user review and commit. HEAD remains `89663ee35c6fd81521526a1c23c629a8311630af`. No commit or push performed. Sprint status is a derived mirror validated against fresh ticket-board output.


### Walkthrough improvement — optional KubeVirt API checks

User-authorized source improvement on 2026-11-14: appliance volume exclusivity uses live discovery and skips absent VMI APIs, while always checking Pods. Discovery/list failures and unsupported-only VMI versions remain fail-closed. Retained legacy VM lifecycle remains unchanged. Fourteen regression cases and late-installation coverage passed, followed by the full Go/Python/static/generation/build/Helm-render command, exit 0; commands are in the acceptance index. No controller image was republished/deployed, and original final-3 live evidence predates this change. Updated deployment validation remains outstanding; plan returned to in-review. External KVM provisioning and the unverified deferred durability question remain as previously documented. No commit or push.

## Notes

- Decision: 2026-12-08 — **CUT / historical for product path.** Full adopt of operator-namespace privileged `bootc-image-builder` Pod workers supersedes this appliance as the living conversion runtime. Keep built evidence and attempt/result/cessation lessons; do not extend Quay appliance packaging as product scope. Downstream Stories 1.9–1.12 and new adopt/integration tickets consume the container path instead.
