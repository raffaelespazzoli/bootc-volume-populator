---
type: epic
title: "Populate supported images with request-scoped authorization"
parent: initiative-bootc-volume-populator
covers: ["R1", "R2", "R3", "R4", "R5", "R7", "R8", "R9", "R12"]
sources: ["_bmad-output/initiative-bootc-volume-populator/initiative-bootc-volume-populator.md"]
companions: ["_bmad-output/initiative-bootc-volume-populator/architecture-bootc-volume-populator/architecture-bootc-volume-populator.md", "_bmad-output/initiative-bootc-volume-populator/architecture-bootc-volume-populator/technical-design-bootc-volume-populator.md"]
after: []
refined: false
risk: high
---

# Populate supported images with request-scoped authorization

## Description

Using epic 1's proven conversion and storage contract, deliver the production request path: the two-field BootcImage API; explicit/default/anonymous credential selection without fallback on invalid selection; authorized inward copies; registry preflight and per-attempt digest resolution; evidence-backed capacity checks; isolated two-volume workers; verified raw output and expected-PV/claim-UID handoff; and original-PVC diagnostics. Own authorization enforcement, tenant namespace protection, secret-safe diagnostics, normal successful Secret/scratch cleanup and negative isolation tests. Preserve frozen inputs and credential consumption and reject stale results from the outset. Apply AD-14/AD-15 before independent worker/recovery implementation and settle their shared schemas before dependent story decomposition; exact output checks must follow the prototype. Failure/cancellation cleanup follows AD-16, with operator intervention where library cleanup is unavailable. Provide the attempt-bound completion and diagnostic contracts consumed by epic 3. Integrate with epic 3 before claiming safe private-request lifecycle support.

## Outcome

Authorized users can populate supported public and private bootc sources into correctly bound PVCs with safe diagnostics and request-scoped credentials and storage.

## Done when

- The deployed BootcImage API retains exactly image and optional name-only pullSecretRef, validates the adopted reference contract and uses same-user-namespace dataSourceRef requests.
- Explicit/default/anonymous credential selection, authorization, inward copying and registry preflight pass positive and denied-access tests; invalid selected credentials never fall back and values do not leak.
- Workers receive frozen digest-qualified input and credentials, no controller token, and only request scratch/output mounts; storage/capacity decisions follow epic 1 evidence and respect WaitForFirstConsumer.
- Raw output is verified before provider completion; only expected-PV binding to the original PVC UID reports succeeded, using trusted current-attempt evidence rather than annotations alone.
- Normal-success cleanup and original-PVC phase/stage/reason/retryability reporting pass integrated kind tests; attempt/completion/diagnostic contracts are available to epic 3.
- The production request path is delivered in the chart with target-cluster conversion validation; private-request lifecycle support requires epic 3 cleanup/recovery integration and release acceptance remains epic 4.

## Boundaries

Own normal authorized population, preflight, isolated execution, normal-success cleanup and completion/status contracts. Consume epic 1 evidence. Epic 3 owns production retries and abandonment/recovery cleanup, and epic 4 owns lifecycle release acceptance.

- Must not change: AD-1 through AD-16 and initiative C1–C8 remain binding; other deferred decisions remain unresolved.
- Out of scope: VM lifecycle, installation of virtualization, arbitrary non-bootc conversion and external disk publication.

## References

- parent — _bmad-output/initiative-bootc-volume-populator/initiative-bootc-volume-populator.md, Requirements R1, R2, R3, R4, R5, R7, R8, R9, R12; Constraints C1–C8; approved Boundaries.
- architecture — _bmad-output/initiative-bootc-volume-populator/architecture-bootc-volume-populator/architecture-bootc-volume-populator.md, AD-1–AD-16 and Deferred.
- design — _bmad-output/initiative-bootc-volume-populator/architecture-bootc-volume-populator/technical-design-bootc-volume-populator.md, request lifecycle, conversion prototype and open design questions.

## Notes

- Decision: 2026-11-02 — Supersedes the R2-3/R2-4 deferral notes below: apply adopted AD-14–AD-16. Keep the library unchanged; accept retained failed primes/finalizers with operator intervention where its cleanup cannot run. Those policy choices no longer block refinement; shared record/result/API conventions and prototype evidence remain gates. No stories are created by this update.

- Decision (superseded by later adoption above): 2026-11-02 — Keep R2-3 and R2-4 deferred; dependent story decomposition is blocked by explicit user instruction. This epic remains unrefined. Prerequisite-gated scope is preserved rather than reduced or treated as resolved.

- Decision: 2026-11-02 — User approved the four-epic outcome split and build order; implementation has not been started.
- Waits on epic 1 because: pinned deployable baseline, target-cluster conversion/security proof, measured sizing and output contract, and shared API/status conventions.
- Unknown: R2-3/R2-4 policy choices are adopted in AD-14–AD-16. Define and verify their shared schemas and integration before independent implementation; preserve the accepted manual-recovery limitation.
- Open question: Shared schema validation, annotation/reason and stable ownership details must be adopted in the architecture spine before dependent story decomposition.
