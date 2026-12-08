---
id: 11
type: story
title: "Refactor sweep"
parent: epic-prove-population-path
after: [1, 2, 3, 4, 5, 13, 6, 7, 8, 14, 15, 16, 17, 18, 19, 20, 9, 10]
hitl: false
risk: medium
---

# Refactor sweep

## Description

CUT 2026-12-08: After stories 1–10 and 13–20, inspect plans and deferred findings and perform cleanup-only refactoring. Primary cleanup theme: finish removing or archiving any residual appliance/VM-worker product surface after 1.18–1.20 and the approved inventory buckets, without deleting historical evidence docs. Determine exact scope at story start; no feature omitted from another story may be moved here. Preserve adopted shared interfaces, security policy and measured container-worker behavior.

## Requirements

Verify: Run all established applicable formatting, static, generation, build, unit, kind and Helm checks after cleanup; show addressed review findings, removed appliance product surface, and unchanged public BootcImage/PVC contracts, with no functional acceptance work hidden in this sweep.

## References

- parent — _bmad-output/initiative-bootc-volume-populator/tickets/epic-prove-population-path/epic-prove-population-path.md

## Notes

- Decision: 2026-12-08 — Board cut under full container-worker adopt. Sweep owns deleting/archiving dead appliance product surface after adopt/integration land; evidence docs stay.
