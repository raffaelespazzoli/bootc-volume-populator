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

Auto (Composer) via `/bmad-build`, with prior delegated planning/implementation turns in this continuous workflow. Canonical baseline Git revision for this implementation: `e82eef8eb3133cf71585d3ecfdc99641d0d0b65d` (clean at baseline gate). HEAD remains that revision; all implementation is uncommitted. User approved plan (1A/2C/3A/4D), authorized baseline repair, and authorized fixture cleanup/diagnostic recovery for final verification. No commits or pushes.

### Implementation summary

Delivered one multi-subcommand controller/reset/verify binary and image; relocated the fixture Containerfile; installed installation-wide file-backed registry trust through controller and guest/converter with exclusive RootCAs and per-attempt TrustPEM re-read; removed KubeVirt/`SchemaVersion` 2 execution paths (retained schema 2 decode refuses with `StateRecoveryRequired`); added sole maintainer `cloud-release.py` entry with Fedora Cloud 45-1.4 pin, `virt-customize`, embedded builder OCI archive and hard-fail of old publishers. Kind fixture suites prove simulated population. 2026-11-29: published digest-pinned appliance to Quay, deployed to etl7, and proved real conversion, PV handoff and external guest boot (`story114-8b49c52c`).

### Changed, added and deleted files

Uncommitted tree relative to `e82eef8` (path list from `git status --porcelain=v1 --untracked-files=all` at record time). Deleted: standalone `Dockerfile.fixture`/`Dockerfile.reset`/`Dockerfile.verifier`, verifier appliance mains, KubeVirt VM provider/worker sources and tests, containerDisk/packager/composer Containerfiles. Added: `cmd/bootc-volume-populator/`, `internal/command/`, `internal/source/trust.go`, `internal/provider/trust.go`, `hack/worker-appliance/cloud-release.py`, `test/images/fixture/Containerfile`, `docs/runtime-packaging.md`, related tests. Modified: chart values/schema/RBAC/controller args, appliance guest/launcher/config, provider populate/cleanup/credentials/diagnostics, source resolver, state/protocol contracts, kind build script, retries harness Conflict retry, docs/architecture notes, plan/sprint records. Full path inventory is in the working tree; detailed logs remain under `/tmp/bootc-story114-impl-20261126/` and the plan Verification section.

### Decisions and deviations

Locked decisions: virt-customize (1A), no RPM lock (2C), OCI archive + `podman load` (3A), no KubeVirt/schema-2 compat (4D). Used isolated `bootc-story114-baseline` kind cluster for baseline and final gates after original-fixture backlog latency; original fixture preserved. Cleared leftover credential-registry pods/finalizers when session keyring quota blocked registry Ready. Retries harness now retries Conflict-only on protected ConfigMap delete. Target proof follow-ups: `SelectAppliance` stages MeasuredBuilder before attaching archive fingerprint; guest closes whole-disk FD before partition mkfs on Fedora 45; story14 observe/consumer assert schema 3/`result.appliance`.

### Baseline and final verification

Baseline: recorded in plan Verification and `docs/story-1.14-baseline/evidence.json`; isolated suite exit 0 after user-authorized repair.

Final kind (2026-11-27), env as above:
- `LOCAL_EXIT:0` — `/tmp/bootc-story114-impl-20261126/final-local.log`
- `IMAGES_EXIT:0` — `/tmp/bootc-story114-impl-20261126/final-images.log`
- `test-api`/`test-integration`/`test-credentials` 0; first `test-retries` Conflict flake then harness patch; resume `test-retries`/`test-cleanup`/`test-diagnostics`/`helm-test` all 0 — `/tmp/bootc-story114-impl-20261126/final-cluster.log` and `final-cluster-resume.log`

Target (2026-11-29, etl7 release `story14`):
- Appliance `@sha256:97fa00f289…`; controller `@sha256:9068e578d4…`; builder archive `0976bc79…`; runtime `95cbbe49…`
- Population `story114-8b49c52c` succeeded (schema 3, converter/verifier 0, verified handoff) — `/tmp/bootc-story114-target/acceptance3.log`, evidence `…/evidence-story114-8b49c52c/population/`
- External consumer Multi-User boot — `CONSUMER_EXIT:0`, `/tmp/bootc-story114-target/consumer3.log`, evidence `…/consumer/result.json`

### Review findings and dispositions

Quick lens (iteration 0): exclusive SSL_CERT_DIR/RootCAs, TrustPEM re-read on freeze, cloud-release guest image build, virt-customize enable appliance-worker, builder.oci basename, hard-fail old publishers — all patched. False finding on fixture trust mount rejected (insecure allowlist path). No deferred review findings.

### Risks, blockers and deferred work

Kind remains simulated; target conversion/handoff/boot and Quay appliance publication are evidenced. Retained-request backlog and keyring quota can still flake kind suites without cleanup. Historical prototype Python VM modules remain for local tests only. Working tree stays uncommitted.

### Completion notes

Plan status `built`. Uncommitted; awaiting user review and commit. Sprint mirror updated for story 1.14 `built`.

## Notes

- Decision: 2026-12-08 — **CUT / partial keep.** Keep shared controller/reset/verifier image and installation-wide registry trust. Fedora guest OS + Quay appliance publication pipeline is historical under full container-worker adopt; Stories 1.9+ must not require appliance publish as a living product gate.

