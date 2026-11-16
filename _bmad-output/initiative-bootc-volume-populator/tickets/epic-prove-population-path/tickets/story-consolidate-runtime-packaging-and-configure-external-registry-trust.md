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
4. Build the complete guest OS from an official digest-pinned Fedora bootc base in the worker-appliance build definition, including the Go worker and startup service. Eliminate the separate guest-layer Containerfile; update the package inventory/lock through a reviewed dependency change and prove conversion/boot with the resulting base.
5. Retain one maintainer local/CI release path: build guest OS, convert it to a raw disk, embed that disk directly in the outer QEMU appliance, validate and publish immutable release artifacts. Remove the cluster packager/composer images and dedicated publication scripts/options. No intermediate containerDisk publication is required for appliance mode. Preserve containerDisk packaging where the separately supported KubeVirt worker mode needs it. Users install/pull released images and never publish appliances or output disks.
6. Update Helm values/schema, command arguments, image pins, scripts and documentation. Explain runtime images, build intermediates and test fixtures with one release entry point. Version or migrate changed invocation contracts as needed; retained old attempts and completed output must survive upgrade/adoption without reinterpretation under new arguments or images.
7. Prove command dispatch and permission isolation, safe reset/verification, credential separation and trust delivery using positive and negative tests. Exercise restart/retry and retained-attempt compatibility, chart lint/render and relevant lifecycle regression checks. Validate supported Block/Filesystem and applicable Immediate/WFFC paths on the target, including external boot. Story 1.9 owns the full lifecycle matrix; Story 1.12 integrates closing acceptance.

## Boundaries

- Preserve library ownership of prime/PV handoff, durable attempt/retry accounting, cleanup ownership and completed output.
- Preserve supported KubeVirt worker operation and retained VM attempts; removing that mode is not approved.
- No consumer VM lifecycle management or user-output publication. External guest boot is acceptance activity only.
- Do not silently add a BootcImage field or change controller mounting semantics before the trust-selection decision is settled.
- No new privilege exception is implied by combining executables or changing the release pipeline.

## References

- parent — _bmad-output/initiative-bootc-volume-populator/tickets/epic-prove-population-path/epic-prove-population-path.md, Requirements and Notes: Story 1.14 decision.

## Notes

- Decision: 2026-11-15 — User accepted the eight-task packaging/trust summary and requested one story between 1.8 and 1.9. Preserve existing story IDs; use 1.14 with build order 1.8 → 1.14 → 1.9.
- Decision: 2026-11-15 — Complete external registry trust must reach controller and guest/converter; the appliance Pod passes mounted files into the guest. CA certificates are distinct from registry credentials and the existing retained fingerprint key.
- Decision: 2026-11-15 — Select the local/CI publication route and retire cluster packager/composer publication. No customer-side publication workflow is required.
- Unknown: Per-source trust selection remains unsettled. Decide whether BootcImage gains a same-namespace Secret/ConfigMap/key reference or trust is installation-wide. If references are added, explicitly revise the two-field API contract, define authorization and protected copies, and resolve API reads versus the user's controller-file-mount requirement before implementation.
- Unknown: Decide whether the image-builder dependency is embedded in the released appliance or remains a separately pinned runtime pull. One publication method does not itself settle offline/self-contained operation. Do not claim a self-contained appliance until this is decided and verified.
- Risk: High — incorrect trust scope or execution boundaries can expose credentials or corrupt output. Additional focused check: change trust configuration across controller restart during an active attempt and prove consistent attempt handling, isolation of other requests and no premature handoff.
- Implementation locations requested by user: move Dockerfile.fixture to test/images/fixture/Containerfile; consolidate Dockerfile, Dockerfile.reset, Dockerfile.verifier and build/appliance/Containerfile.verifier; consolidate build/appliance/Containerfile.guest and appliance-worker.service into build/worker-appliance; keep build/appliance/Containerfile as the outer QEMU image; remove Containerfile.packager and Containerfile.composer with their dedicated publication callers.
- Refinement: Scope is approved; full acceptance criteria and the two design gates are not yet settled. Keep refined false and require refinement before starting.
