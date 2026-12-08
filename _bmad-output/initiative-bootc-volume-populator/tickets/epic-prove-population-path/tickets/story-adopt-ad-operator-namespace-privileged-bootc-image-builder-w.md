---
id: 18
type: story
title: "Adopt AD: operator-namespace privileged bootc-image-builder worker"
parent: epic-prove-population-path
covers: [R4, R5, R7, R8, R12]
after: [17]
hitl: true
risk: high
---

# Adopt AD: operator-namespace privileged bootc-image-builder worker

## Description

After Story 1.17 spike evidence and the 2026-12-08 full-adopt decision, supersede AD-18 as the living product worker path. Write and land the architecture decision: conversion workers are operator/controller-namespace Pods running nested privileged bootc-image-builder writing verified raw to the mounted PVC prime; long-lived controller and tenant namespaces stay non-elevated; workers get no API token; result transport is Pod-native (not guest serial/cloud-init); Quay appliance / disposable conversion VMs are historical. Tombstone vm-worker-architecture.md and appliance-contracts as archive. Update AGENTS.md, technical-design, and epic notes so builders cannot diverge. Out of scope: controller integration (1.19), chart SCC wiring beyond documenting required policy (1.20).

## Requirements

Verify: Architecture spine shows the new AD as adopted; AD-18 is explicitly superseded/historical; AGENTS.md and technical-design match; no remaining living-product language that requires Quay appliance or KubeVirt conversion workers. Review confirms Story 1.17 evidence is cited and consumer VM lifecycle remains external.

## References

- parent — _bmad-output/initiative-bootc-volume-populator/tickets/epic-prove-population-path/epic-prove-population-path.md
