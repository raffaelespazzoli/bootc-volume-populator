---
type: epic
title: "Recover interrupted requests and clean abandoned attempts safely"
parent: initiative-bootc-volume-populator
covers: ["R5", "R6", "R8", "R9", "R10"]
sources: ["_bmad-output/initiative-bootc-volume-populator/initiative-bootc-volume-populator.md"]
companions: ["_bmad-output/initiative-bootc-volume-populator/architecture-bootc-volume-populator/architecture-bootc-volume-populator.md", "_bmad-output/initiative-bootc-volume-populator/architecture-bootc-volume-populator/technical-design-bootc-volume-populator.md"]
after: []
refined: false
risk: high
---

# Recover interrupted requests and clean abandoned attempts safely

## Description

Extend epic 2's attempt lifecycle with trusted durable recovery under the explicitly adopted R2-3 decision: one writer, restart adoption, retained completion through handoff, concurrent request isolation, safe changed-digest retries and protection of completed output. Implement AD-13's three retries after the initial attempt with 30-second, 2-minute and 5-minute delays, preflight budget consumption, persistent terminal guards and corrective-input reopening without reopening successes. Under an explicitly settled R2-4 boundary, implement cancellation/failure/request-deletion cleanup, API-error retry of Secret/scratch deletion and safe prime/PV/finalizer interaction without competing with library ownership. Own interruption/exhaustion/cleanup diagnostics and failure-injection integration evidence; expose stable adoption and cleanup contracts for epic 4. Both deferred decisions remain prerequisites, not assumed designs.

## Outcome

Operators can recover interrupted requests and correct failed input without duplicate writers, false readiness, lost retry budgets or deletion of completed output.

## Done when

- Restarts and repeated callbacks preserve accepted inputs, one writer and trusted attempt/result evidence, including final reporting after library cleanup; stale attempts cannot authorize success or delete current resources.
- AD-13 permits four total attempts by default with 30-second, 2-minute and 5-minute retry delays; failed preflight consumes budget, waits do not, and count/timing/terminal guards survive restart.
- Corrective datasource or selected-credential changes reopen eligible stopped requests; active-sequence changes do not reset budgets, remote tag changes alone do not reopen them, and successes never reopen.
- Failure, cancellation, deletion and API-error cleanup follows the resolved R2-4 boundary, stops writers before reset/deletion and preserves original/default Secrets, unrelated resources and completed output.
- Integrated failure-injection tests cover restarts, concurrent requests, changed inputs/digests, exhausted retries and cleanup retries, with safe original-PVC diagnostics and bounded waits.
- The recovery behavior ships in the deployed product and supplies the validated adoption/cleanup contracts used by epic 4 lifecycle tests.

## Boundaries

Own failure/retry/restart/concurrency and abandonment cleanup behavior over epic 2 contracts. The library retains prime provisioning and PV handoff; the resolved R2-4 decision defines failure/finalizer boundaries. Epic 4 owns Helm lifecycle orchestration and support documentation.

- Must not change: AD-1 through AD-13 and initiative C1–C8 remain binding; deferred decisions remain unresolved.
- Out of scope: VM lifecycle, installation of virtualization, arbitrary non-bootc conversion and external disk publication.

## References

- parent — _bmad-output/initiative-bootc-volume-populator/initiative-bootc-volume-populator.md, Requirements R5, R6, R8, R9, R10; Constraints C1–C8; approved Boundaries.
- architecture — _bmad-output/initiative-bootc-volume-populator/architecture-bootc-volume-populator/architecture-bootc-volume-populator.md, AD-1–AD-13 and Deferred.
- design — _bmad-output/initiative-bootc-volume-populator/architecture-bootc-volume-populator/technical-design-bootc-volume-populator.md, request lifecycle, conversion prototype and open design questions.

## Notes

- Decision: 2026-11-02 — Keep R2-3 and R2-4 deferred; dependent story decomposition is blocked by explicit user instruction. This epic remains unrefined. Prerequisite-gated scope is preserved rather than reduced or treated as resolved.

- Decision: 2026-11-02 — User approved the four-epic outcome split and build order; implementation has not been started.
- Waits on epic 2 because: authorized population, attempt-bound completion and diagnostics contracts, plus explicit resolution of R2-3 and R2-4 for dependent work.
- Unknown: R2-3 and R2-4 remain explicitly deferred. Do not select trusted state storage or prime/PV/finalizer ownership by inference; revisit before dependent story decomposition or implementation.
- Open question: Shared schema validation, annotation/reason and stable ownership details must be adopted in the architecture spine before dependent story decomposition.
