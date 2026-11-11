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
