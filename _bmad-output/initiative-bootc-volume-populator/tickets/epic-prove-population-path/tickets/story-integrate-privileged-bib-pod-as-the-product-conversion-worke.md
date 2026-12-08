---
id: 19
type: story
title: "Integrate privileged bib Pod as the product conversion worker"
parent: epic-prove-population-path
covers: [R2, R3, R4, R5, R6, R7, R8, R9]
after: [18]
hitl: true
risk: high
---

# Integrate privileged bib Pod as the product conversion worker

## Description

After Story 1.18 AD, replace appliance/VM launch paths in the provider with an operator-namespace privileged bootc-image-builder worker shaped by Story 1.17: mount output prime (and scratch if required), freeze digest/credentials per attempt, no worker API token, verify raw before completion, Pod UID/termination-message (or adopted equivalent) for attempt results. Fixture mode remains for kind simulation until replaced. Preserve attempt isolation, one writer, and library prime/PV handoff. Rebind logLevel diagnostics to worker Pod logs. Target etl7 proof required for real conversion; kind may simulate orchestration only.

## Requirements

Verify: Unit/provider tests cover fixture and bib worker branches without appliance/VM launchers. On etl7, a real request creates the privileged controller-ns bib Pod, writes verified raw, completes handoff to the original PVC UID, and rejects stale/forged results. Kind suites stay green for fixture. No Quay appliance image required.

## References

- parent — _bmad-output/initiative-bootc-volume-populator/tickets/epic-prove-population-path/epic-prove-population-path.md
