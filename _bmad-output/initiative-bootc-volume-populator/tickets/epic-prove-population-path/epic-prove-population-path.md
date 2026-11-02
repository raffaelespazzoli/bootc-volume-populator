---
type: epic
title: "Prove the bootc-to-PVC path on the target platform"
parent: initiative-bootc-volume-populator
covers: ["R1", "R2", "R3", "R4", "R5", "R6", "R7", "R8", "R9", "R10", "R11", "R12"]
sources: ["_bmad-output/initiative-bootc-volume-populator/initiative-bootc-volume-populator.md"]
companions: ["_bmad-output/initiative-bootc-volume-populator/architecture-bootc-volume-populator/architecture-bootc-volume-populator.md", "_bmad-output/initiative-bootc-volume-populator/architecture-bootc-volume-populator/technical-design-bootc-volume-populator.md"]
after: []
refined: false
risk: high
---

# Prove the bootc-to-PVC path on the target platform

## Description

Deliver the pinned Go/Kubebuilder, provider-library and Helm baseline with reproducible build, generation, unit, kind and chart checks. Demonstrate the API-to-fixture-worker-to-prime-to-original-PVC tracer in kind, explicitly distinguished from real conversion. Then prove the selected Image Builder raw conversion, durable output, controller-namespace topology, selected-node/WaitForFirstConsumer handoff and representative VM boot on OpenShift Virtualization 4.22 under a reviewed allowed security profile. Own the initial measured image/storage/resource envelope and actual converter integration contract consumed by epic 2. Own the minimum prototype implementations and checks for authorized credential use/copying, credential cleanup on success/failure/deletion/restart, interruption without false readiness, safe retries and absence of secret leakage; these checks cannot depend on epics 2 or 3. Later epics own production generalization and exhaustive regression coverage. Explicitly revisit R2-3 before any independent prototype worker/recovery implementation and R2-4 before prototype failure/cancellation cleanup; do not invent either decision or waive a failed gate. Reopen the converter decision if the security gate fails; no support claim follows from fixture success. Resolve shared API/status/ownership contract details in the architecture spine before downstream story decomposition; keep R2-3/R2-4 deferred until explicitly revisited.

## Outcome

Engineering can deploy a reproducible baseline and demonstrate a bootable raw PVC on the target platform, with recorded evidence that the selected converter meets the allowed security profile.

## Done when

- A pinned Go/Kubebuilder and provider-library baseline deploys through Helm; reproducible formatting, vet/lint, generation, build, unit, kind and chart checks run successfully and are documented from actual commands.
- The kind fixture tracer proves datasource selection, separate worker execution, PVC-prime/PV handoff and expected original-claim binding; evidence labels conversion as simulated.
- The real target-cluster prototype produces persistent raw output and a representative VM boot using the existing external workflow; records supported candidate storage/guest modes, topology, resource measurements and converter invocation.
- Minimum prototype checks prove authorized credentials, cleanup after success/failure/deletion/restart, interrupted conversion without false readiness, safe retry and absence of secret leakage. R2-3 and R2-4 are explicitly settled before dependent work.
- The reviewed target security profile passes the prohibition on privileged containers, host namespaces, hostPath and host block access; every other permission is justified and any required root/capability exception is individually approved. Failure reopens AD-6.
- The deployable baseline and measured prototype contracts are integrated into the product release path consumed by epic 2; experimental results alone do not establish production support.

## Boundaries

Own the platform baseline and the minimum complete prototype proof, including exploratory credential, interruption and cleanup checks. Epics 2 and 3 generalize the production request and recovery paths; epic 4 owns the supported release matrix and operations. Consume Image Builder, registry, CSI and library handoff behavior; do not replace them.

- Must not change: AD-1 through AD-13 and initiative C1–C8 remain binding; deferred decisions remain unresolved.
- Out of scope: VM lifecycle, installation of virtualization, arbitrary non-bootc conversion and external disk publication.

## References

- parent — _bmad-output/initiative-bootc-volume-populator/initiative-bootc-volume-populator.md, Requirements R1, R2, R3, R4, R5, R6, R7, R8, R9, R10, R11, R12; Constraints C1–C8; approved Boundaries.
- architecture — _bmad-output/initiative-bootc-volume-populator/architecture-bootc-volume-populator/architecture-bootc-volume-populator.md, AD-1–AD-13 and Deferred.
- design — _bmad-output/initiative-bootc-volume-populator/architecture-bootc-volume-populator/technical-design-bootc-volume-populator.md, request lifecycle, conversion prototype and open design questions.

## Notes

- Decision: 2026-11-02 — Keep R2-3 and R2-4 deferred; dependent story decomposition is blocked by explicit user instruction. This epic remains unrefined. Prerequisite-gated scope is preserved rather than reduced or treated as resolved.

- Decision: 2026-11-02 — User approved the four-epic outcome split and build order; implementation has not been started.
- Unknown: R2-3 and R2-4 remain explicitly deferred. Do not select trusted state storage or prime/PV/finalizer ownership by inference; revisit before dependent story decomposition or implementation.
- Open question: Shared schema validation, annotation/reason and stable ownership details must be adopted in the architecture spine before dependent story decomposition.
