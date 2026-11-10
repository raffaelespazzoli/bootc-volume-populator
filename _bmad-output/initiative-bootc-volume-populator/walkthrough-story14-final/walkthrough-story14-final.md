# Story 1.4 human walkthrough

Target: [Story 1.4: Integrate verified raw output and external guest boot](../tickets/epic-prove-population-path/tickets/story-integrate-verified-raw-output-and-external-guest-boot.md)

Current block: **Complete**

Walkthrough status: complete. All eight blocks were explicitly accepted.

## 1. Intent — accepted

> Implement the real worker output adapter from story 2 and authorized inputs from story 3 in the existing provider path. Use accepted digest, two PVCs and bounded v1 termination results, verify raw output with the experimentally established method and retain trusted completion through library handoff. Include corrupted/partial/exit-result mismatch checks and durability after worker exit/rescheduling. A human uses the existing external VM workflow to boot a representative guest from the populated PVC; the product creates or manages no VM. Record guest architecture/boot mode and exact output contract for later stories.

**Source clarification:** the approved plan Intent is authoritative where the older story wording mentions Pod/v1 results or no worker VM. It says: “Deliver independently verified raw output through provider/library handoff to the original PVC and demonstrate external consumer boot. AD-18 requires a Fedora bootc-derived worker appliance; the earlier Fedora Cloud experiment does not validate it.” The worker VM is the disposable conversion worker defined by AD-18; the consumer guest remains externally launched and outside product lifecycle management.

Walkthrough status: ☒ accepted · ☐ follow-up

## 2. Broad strokes — accepted

The flow connects five entrypoints:

1. [Provider callbacks and PVC population](../../../internal/provider/provider.go) admit the request, invoke the worker path, evaluate completion, and perform owned cleanup.
2. [VM lifecycle reconciliation](../../../internal/provider/vm.go) creates and observes the exact worker, records cessation, and coordinates verification.
3. [Worker VM and payload assembly](../../../internal/worker/vm.go) builds the VM and its versioned payload; the [guest supervisor](../../../internal/worker/payload/supervisor.py) runs conversion and records the bounded result.
4. [Independent disk verification](../../../internal/verify/disk.go) validates the result and persisted raw output; [the verifier command](../../../cmd/verifier/main.go) exposes that check to the controller.
5. [External consumer workflow](../../../test/prototype/story14/consumer.py) launches and observes a representative guest using the populated claim.

Walkthrough status: ☒ accepted · ☐ follow-up

## 3. Request identity, attempt identity, and admission boundary — accepted

Admission binds the attempt to the original claim and prime identities, a fresh invocation, a resolved source digest, and an approved storage profile. The v2 record pins the worker appliance, builder, payload, verifier, service account, storage sizes, and credential selection before resource creation. Each VM, VMI, launcher, verifier, payload Secret, scratch PVC, and prime PVC is tracked by namespace, name, and UID. Storage policy rejects unsupported profiles before a writer starts. The initial real profile is Block/RWO on `ontap-san` with Immediate binding; the simulated fixture remains separate.

See the [provider admission and storage checks](../../../internal/provider/provider.go) and the [v2 invocation and identity contract](../architecture-bootc-volume-populator/vm-contracts-v2.md).

Walkthrough status: ☒ accepted · ☐ follow-up

## 4. Private registry credentials — accepted

An explicitly selected credential is authorized and copied into a filtered, request-owned Secret. A configured default is mounted directly and may rotate; all its keys are available to that worker under the approved policy. Anonymous selection mounts no credential. The selected Secret reaches the guest through read-only virtiofs and is consumed from guest tmpfs by the outer Podman pull and inner builder. Credential values do not enter cloud-init, logs, annotations, result data, or output disks.

See the [v2 credential transport contract](../architecture-bootc-volume-populator/vm-contracts-v2.md) and [worker payload assembly](../../../internal/worker/vm.go).

Walkthrough status: ☒ accepted · ☐ follow-up

## 5. Scratch result and independent raw verification — accepted

Conversion uses scratch storage separate from the output PVC. The supervisor writes a bounded, versioned result slot only after observing the actual converter exit and flushing the result and output. Verification waits for positive cessation evidence for the VM, VMI, and launchers, then uses a token-free, read-only verifier. The verifier checks the closed result schema, invocation identity, converter status, output length and digest, GPT structures, partition bounds, and protective MBR. A partial, malformed, mismatched, or failed result cannot authorize handoff.

See the [wire format and cessation contract](../architecture-bootc-volume-populator/vm-contracts-v2.md), [strict result decoder](../../../internal/protocol/vm.go), and [disk verifier](../../../internal/verify/disk.go).

Walkthrough status: ☒ accepted · ☐ follow-up

## 6. Provider/library handoff and success — accepted

Before reporting completion, the provider persists trusted verifier and output evidence. The library owns prime provisioning and PV handoff. Success is reported only after the original PVC is Bound to the recorded PV UID and that PV claim reference matches the original claim UID. PVC annotations are projections and do not establish completion.

See [provider completion and handoff checks](../../../internal/provider/provider.go) and the [durable result and handoff contract](../architecture-bootc-volume-populator/vm-contracts-v2.md).

Walkthrough status: ☒ accepted · ☐ follow-up

## 7. Recovery, deadlines, cleanup, and manual recovery — accepted

Create intent and deadlines are durable across reconciliation. Recovery adopts only exact owned objects after checking identity and specification; same-name replacements do not become the attempt's resources. Expiry fails the current attempt and requests an identity-checked stop. Cleanup waits for writer and verifier safety, deletes only owned temporary resources, and preserves completed output and ambiguous resources for manual recovery. This story does not add general retries or reopen successful requests.

See [VM recovery, observation, and cleanup](../../../internal/provider/vm.go), [provider cleanup](../../../internal/provider/provider.go), and the [recovery and retention contract](../architecture-bootc-volume-populator/vm-contracts-v2.md).

Walkthrough status: ☒ accepted · ☐ follow-up

## 8. Periphery and explicit scope — accepted

- [Worker appliance build](../../../build/worker-appliance/Containerfile) fixes the accepted package closure and keeps credentials out of the image; the build tooling records appliance lineage.
- [Helm RBAC](../../../charts/bootc-volume-populator/templates/rbac.yaml) grants the controller the API access used by the provider and worker lifecycle.
- [Story 1.4 evidence](../../../docs/story-1.4-evidence.md) and [final verification record](../../../docs/story-1.4-final-verification.json) distinguish local, simulated, and target evidence.
- Real Filesystem support is explicitly tracked by Story 1.5 in the [approved Story 1.4 plan](../tickets/epic-prove-population-path/tickets/story-integrate-verified-raw-output-and-external-guest-boot-plan.md); the current real target profile is Block/RWO.

Walkthrough status: ☒ accepted · ☐ follow-up

## Walkthrough log

See the append-only [walkthrough log](walkthrough-story14-final-log.md). All eight blocks are accepted.
