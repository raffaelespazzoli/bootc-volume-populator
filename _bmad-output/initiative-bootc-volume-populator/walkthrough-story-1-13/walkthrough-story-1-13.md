# Story 1.13 walkthrough

Target: the uncommitted Story 1.13 diff against `89663ee35c6fd81521526a1c23c629a8311630af`.

Current block: 1. No block has been accepted. Work performed before this walkthrough does not mark a block accepted.

## 1. Intent and current direction

- [ ] **In progress** · Changed during review: No

> Replace the VM/VMI-based conversion worker for new attempts with a Pod that launches a packaged VM appliance, and implement the project-owned launcher and guest runtime in Go. Complete feasibility, minimum security-profile discovery, packaging, controller integration and target acceptance within this story. Supply the proven worker identity, result and cessation contract to Story 1.6 retries and Story 1.7 cleanup. Platform owners provide target access and review measured security and external guest-boot evidence.

Source: [Story 1.13 ticket](../tickets/epic-prove-population-path/tickets/story-run-conversion-in-a-pod-hosted-appliance-with-a-go-worker.md). The review target is the working-tree change set relative to the stated baseline.

## 2. Broad strokes: request through appliance

- [ ] **Unvisited** · Changed during review: No

The tour follows five connected entrypoints, one clause apiece:

- The [versioned appliance contract](../architecture-bootc-volume-populator/appliance-contracts-v3.md) defines request, result, identity, and lifecycle boundaries.
- The [provider path](../../../internal/provider/appliance.go) connects a request to the appliance and verifier.
- The [launcher](../../../internal/appliance/launcher.go) starts and supervises QEMU and guest I/O.
- The [guest runtime](../../../internal/appliance/guest.go) performs the conversion work.
- The [independent verifier](../../../internal/verify/appliance.go) reads back the persisted result.

Together, these entrypoints let us trace one new attempt and see where its identities and decisions become fixed.

## 3. Pod, guest, security, and credential boundary

- [ ] **Unvisited** · Changed during review: No

The worker is a Pod in the protected controller namespace with a packaged launcher and a disposable guest. Its resource specification and selected mounts are visible in the [worker builder](../../../internal/worker/appliance.go); the launcher boundary is in [launcher.go](../../../internal/appliance/launcher.go), and credential consumption is in the [guest runtime](../../../internal/appliance/guest.go). The adopted [appliance contract](../architecture-bootc-volume-populator/appliance-contracts-v3.md) explains the measured profile and the outer-Pod/guest distinction. This block follows what crosses from controller to Pod and from Pod to guest, including how selected credentials remain read-only and how request isolation is represented.

## 4. Storage, sizing, and safe output

- [ ] **Unvisited** · Changed during review: No

The storage path keeps Block and Filesystem output handling distinct. The [launcher](../../../internal/appliance/launcher.go) opens the configured destination and creates filesystem output under exclusive naming and measured-capacity rules. The [guest](../../../internal/appliance/guest.go) guards device identity, plans capacity, writes the conversion output, and persists its result. The [storage profile code](../../../internal/storage/profile.go) and [versioned contract](../architecture-bootc-volume-populator/appliance-contracts-v3.md) provide the surrounding admission and capacity context. The walkthrough can trace how request size and usable destination capacity constrain planning and how output exhaustion is kept from becoming success.

## 5. Results, cessation, independent verification, and handoff

- [ ] **Unvisited** · Changed during review: No

The guest result is evidence to validate, not by itself permission to hand off a disk. The [appliance result contract](../../../internal/protocol/appliance.go), [independent output verifier](../../../internal/verify/appliance.go), and [provider completion path](../../../internal/provider/appliance.go) show the separate checks: bind the result to the attempt, establish that writers stopped, read back persisted output, and preserve trusted evidence through the PVC/PV handoff. This block follows the order of those checks and where a failed or contradictory signal is handled.

## 6. Retained-runtime recovery and cleanup limits

- [ ] **Unvisited** · Changed during review: Yes

The [appliance recovery path](../../../internal/provider/appliance_recovery.go), [durable state model](../../../internal/state/appliance.go), and [contract document](../architecture-bootc-volume-populator/appliance-contracts-v3.md) describe how an existing attempt is rediscovered and validated after interruption or runtime-mode changes. The provider now discovers served KubeVirt APIs on each check and skips VMI inspection only when they are absent; Pod checks remain, and discovery/list failures or unsupported-only VMI versions fail closed. Legacy VM recovery is unchanged. This optional API inspection allows operation without KubeVirt APIs, while KVM provisioning remains external. Generalized retry and abandonment cleanup remain successor-story responsibilities. The tour can trace which resources are adopted by stored identity and where the documented manual-recovery limits apply.

## 7. Evidence and verification boundaries

- [ ] **Unvisited** · Changed during review: No

The repository keeps baseline, implementation, and resumed-target evidence in separate records. The [acceptance index](../../../docs/story-1.13-acceptance-index.json), [evidence narrative](../../../docs/story-1.13-evidence.md), and [resume evidence README](../../../docs/story-1.13-resume-evidence/README.md) are entry points for examining commands, snapshots, and recorded outcomes. This block is about interpreting those records: local and kind orchestration, packaged-runtime behavior, target-cluster conversion, independent readback, external consumer boot, and security observations are distinct evidence types. Their scope and limits can be inspected without substituting one for another.

## 8. Periphery: packaging, chart, and supporting documentation

- [ ] **Unvisited** · Changed during review: No

The remaining changes package the launcher, guest, and verifier, wire appliance mode into the chart, and document the architecture and acceptance process. The [appliance build definitions](../../../build/appliance/Containerfile), [chart values](../../../charts/bootc-volume-populator/values.yaml), [chart schema](../../../charts/bootc-volume-populator/values.schema.json), and [controller chart template](../../../charts/bootc-volume-populator/templates/controller.yaml) show how the runtime is built and selected. The [architecture](../architecture-bootc-volume-populator/architecture-bootc-volume-populator.md), [technical design](../architecture-bootc-volume-populator/technical-design-bootc-volume-populator.md), and [VM worker architecture](../architecture-bootc-volume-populator/vm-worker-architecture.md) explain the supporting design changes. This final block checks that these outer pieces connect to the runtime described above.
