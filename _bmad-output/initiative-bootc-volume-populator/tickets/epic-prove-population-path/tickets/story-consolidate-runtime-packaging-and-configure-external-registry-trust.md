---
id: 14
type: story
title: "Consolidate runtime packaging and configure external registry trust"
parent: epic-prove-population-path
covers: ["R2", "R4", "R5", "R6", "R7", "R8", "R9", "R10", "R11", "R12"]
after: [8]
refined: false
hitl: true
risk: high
---

# Consolidate runtime packaging and configure external registry trust

## Description

Deliver one controller/reset/verifier image, explicit external registry trust throughout source access, and one maintainer appliance release workflow. Preserve the already implemented population contracts and supply the resulting configuration to Story 1.9. Platform owners provide target access and external guest-boot acceptance; this story does not start implementation or authorize deployment/publication now.

## Requirements

Verify: From a clean checkout, run established Go, generated-artifact, build, kind and Helm checks. Build the reusable appliance through the sole documented maintainer pipeline and deploy pinned artifacts to the target environment. Demonstrate real conversion, independent verification, matching original-PVC handoff and external guest boot, with scoped trust and permissions. Report failed, blocked and skipped checks explicitly; fixture evidence is simulated.

### Scope to refine into acceptance criteria

1. Relocate the fixture Containerfile under test images and update every live build/test reference. Keep its simulated worker in a separate test-only image.
2. Provide one binary/image with controller, reset and verify subcommands. Use separate Deployment/Pods; helper commands do not initialize controller API clients or receive controller tokens. Retain verifier read-only access, reset's scoped output writes, writer-cessation ordering and stale-result rejection. Remove both verifier image definitions and the standalone reset image definition.
3. Replace image-sourced CA material with a complete Secret/ConfigMap-provided registry trust bundle and explicit file arguments. Mount the installation bundle read-only into the controller and selected bundle into the appliance Pod; pass it read-only into the guest and configure all relevant registry clients, including the nested converter. Missing, unreadable, malformed or untrusted configuration fails safely without disabling TLS or silently falling back. Define rotation/restart and per-attempt consistency semantics during refinement. Keep Kubernetes API trust, registry authentication and other requests isolated from source-specific trust.
4. Start from an official version-pinned Fedora Cloud disk verified against its signed checksum. Customize it with pinned packages, the Go worker, startup service and embedded digest-pinned image-builder archive. Replace the bootc worker-OS build/conversion and separate guest-layer Containerfile; prove guest boot and real conversion with the resulting appliance. Customer source images remain bootc images.
5. Provide one cluster-independent maintainer local/CI release path: customize the Fedora Cloud disk, validate it, embed it directly with QEMU, launcher and required VM runtime in one worker container image, and publish that image by immutable digest. Remove KubeVirt worker support, containerDisk packaging/publication, cluster packager/composer images and dedicated publication scripts/options. Users run a normal appliance Pod and never build/publish appliances or output disks.
6. Update Helm values/schema, command arguments, image pins, scripts and documentation. Explain runtime images, build intermediates and test fixtures with one release entry point. Version or migrate changed invocation contracts as needed; retained old attempts and completed output must survive upgrade/adoption without reinterpretation under new arguments or images.
7. Prove command dispatch and permission isolation, safe reset/verification, credential separation and trust delivery using positive and negative tests. Exercise restart/retry and retained-attempt compatibility, chart lint/render and relevant lifecycle regression checks. Validate supported Block/Filesystem and applicable Immediate/WFFC paths on the target, including external boot. Story 1.9 owns the full lifecycle matrix; Story 1.12 integrates closing acceptance.

## Boundaries

- Preserve library ownership of prime/PV handoff, durable attempt/retry accounting, cleanup ownership and completed output.
- User decision 2026-11-16 supersedes the AD-18 bootc worker-OS/containerDisk direction and previous KubeVirt-retention scope: support only Pod-hosted QEMU with a Fedora Cloud guest. Define safe handling of retained legacy KubeVirt attempts before removing their code; never reinterpret them as Pod attempts, delete retained output or start a competing writer.
- No consumer VM lifecycle management or user-output publication. External guest boot is acceptance activity only.
- Do not silently add a BootcImage field or change controller mounting semantics before the trust-selection decision is settled.
- No new privilege exception is implied by combining executables or changing the release pipeline.

## References

- parent — _bmad-output/initiative-bootc-volume-populator/tickets/epic-prove-population-path/epic-prove-population-path.md, Requirements and Notes: Story 1.14 decision.

## Notes

- Decision: 2026-11-15 — User accepted the eight-task packaging/trust summary and requested one story between 1.8 and 1.9. Preserve existing story IDs; use 1.14 with build order 1.8 → 1.14 → 1.9.
- Decision: 2026-11-15 — Complete external registry trust must reach controller and guest/converter; the appliance Pod passes mounted files into the guest. CA certificates are distinct from registry credentials and the existing retained fingerprint key.
- Decision: 2026-11-15 — Select the local/CI publication route and retire cluster packager/composer publication. No customer-side publication workflow is required.
- Decision: 2026-11-16 — User selected one installation-wide CA bundle. Preserve the two-field BootcImage API and controller file mounting; no per-source trust API reference is added.
- Decision: 2026-11-16 — User selected embedding the image-builder dependency in the released appliance. Implement and verify availability from embedded content in fresh attempt storage; population still needs access to its source registry, so embedding the builder alone is not an offline-operation guarantee.
- Risk: High — incorrect trust scope or execution boundaries can expose credentials or corrupt output. Additional focused check: change trust configuration across controller restart during an active attempt and prove consistent attempt handling, isolation of other requests and no premature handoff.
- Implementation locations requested by user: move Dockerfile.fixture to test/images/fixture/Containerfile; consolidate Dockerfile, Dockerfile.reset, Dockerfile.verifier and build/appliance/Containerfile.verifier; consolidate build/appliance/Containerfile.guest and appliance-worker.service into build/worker-appliance; keep build/appliance/Containerfile as the outer QEMU image; remove Containerfile.packager and Containerfile.composer with their dedicated publication callers.
- Refinement: Scope, installation-wide trust and embedded builder are approved. Fedora Cloud customization and a single Pod-hosted QEMU worker artifact are approved; full plan refinement/approval remain pending. Keep refined false before starting implementation.


## Agent Record

### Identity and baseline

Codex (GPT-6), with delegated implementation/investigation and independent review agents. Run-start and repair baseline: `af4df20787acf952a77c6599683f0973e324a60c`. Both clean-start checks returned empty status. The user explicitly authorized investigation and repair after the initial integration gate failed. No commits or pushes were created.

### Implementation summary

Story 1.14 runtime packaging/trust implementation has not started. The separately authorized baseline repair reduces unnecessary observer fallback polling: active retries/pending cleanup retain five-second checks; terminal retry records retain one-minute corrective-input polling; other retained cleanup diagnostics use five minutes. Indexed resource events still reconcile immediately, and API-error backoff is unchanged. Retry budgets, ownership, permissions and library code are unchanged. Added behavioral recovery tests and documented intervals. The draft plan now identifies the remaining design choices.

### Changed, added and deleted files

Files changed or added by this run:

- `_bmad-output/initiative-bootc-volume-populator/sprint-status.yaml`
- `_bmad-output/initiative-bootc-volume-populator/tickets/epic-prove-population-path/tickets/story-consolidate-runtime-packaging-and-configure-external-registry-trust-plan.md`
- `_bmad-output/initiative-bootc-volume-populator/tickets/epic-prove-population-path/tickets/story-consolidate-runtime-packaging-and-configure-external-registry-trust.md`
- `docs/diagnostics.md`
- `docs/story-1.14-baseline/evidence.json`
- `docs/story-1.14-baseline/story114-baseline-checks.log`
- `docs/story-1.14-baseline/story114-baseline-cluster.log`
- `docs/story-1.14-baseline/story114-baseline-repair.log`
- `docs/story-1.14-baseline/story114-repair-cluster-final.log`
- `docs/story-1.14-baseline/story114-repair-images.log`
- `docs/story-1.14-baseline/story114-repair-integration.log`
- `docs/story-1.14-baseline/story114-repair-isolated-cluster.log`
- `docs/story-1.14-baseline/story114-repair-isolated-images.log`
- `docs/story-1.14-baseline/story114-repair-local-final.log`
- `docs/story-1.14-baseline/story114-repair-local-rerun.log`
- `docs/story-1.14-baseline/story114-repair-local.log`
- `docs/story-1.14-baseline/story114-repair-original-extended.log`
- `internal/provider/observer.go`
- `internal/provider/observer_test.go`

Deleted files: none.

### Decisions and deviations

Preserved the original cluster, retained resources and installation identity. Reused the already established `bootc-story17-final` regression fixture after inspecting it, matching the prior story's documented setup. Used supported bounded harness waits without weakening assertions. The original fixture's full integration also passed with its supported 1800-second wait; the default 240-second timeout still fails. Unchanged informer resyncs were investigated and ruled out; no resync setting was changed.

### Baseline and final verification

Exact ordered commands, working directory, exit codes and retained logs are in `docs/story-1.14-baseline/evidence.json`, referenced by the plan. Initial API/local checks passed and original integration timed out. The repair's complete local formatting, vet/lint, generation, build, race-unit/prototype and Helm render checks passed. Complete API, integration, credentials, retries, cleanup, diagnostics and actual Helm lifecycle checks passed on the existing regression fixture. Original-cluster extended integration passed separately. Sandbox cache/generation failures and deliberately interrupted experiments are recorded, not counted as passing tests. Target conversion/external boot was not rerun for this observer-only change; no target support claim follows.

### Review findings and dispositions

Independent repair review and final-diff review found no actionable issues. Tests verify immediate resource-event recovery despite the slower fallback, retained PV safety and unchanged retry accounting. Live credential-only correction and cleanup/restart regressions passed. The requested thorough review of Story 1.14 implementation remains pending because that implementation has not started.

### Risks, blockers and deferred work

Large retained-request backlogs still exceed the original four-minute integration deadline; extended success is eventual-progress evidence, not a latency guarantee. The user selected installation-wide trust and an embedded builder. The user subsequently selected a cluster-independent Fedora Cloud customization pipeline and dropped KubeVirt worker support. Finalize contracts and obtain plan approval before runtime implementation. No scope was silently removed and no separate deferred-work entry was created.

### Completion notes

Baseline repair validated. Story plan remains draft; no build or acceptance completion is claimed. The sprint status is a validated derived mirror of the ticket board. Changes are uncommitted; awaiting user review and commit. Continue this workflow after the plan's open questions are answered.

### Planning clarification — 2026-11-16

Recorded the user’s installation-wide CA bundle and embedded image-builder choices in the draft intent. The user requested elaboration on local versus KubeVirt build-time conversion; that decision and plan approval remain pending. No runtime implementation or additional tests were performed for this documentation-only clarification.

### Worker architecture decision — 2026-11-16

User explicitly dropped KubeVirt: the sole supported worker runs as a normal Pod containing QEMU, required VM runtime and the Fedora Cloud-based conversion guest disk. Publish one worker image with the embedded image-builder dependency. This supersedes earlier KubeVirt-retention and bootc worker-OS requirements, while preserving guest isolation, least privilege, installation-wide trust and the customer bootc source contract. Refine safe legacy-attempt retirement and align architecture/technical design during implementation. Documentation only; runtime removal and new appliance validation have not yet occurred.
