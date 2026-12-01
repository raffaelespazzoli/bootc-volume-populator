---
id: 15
type: story
title: "Admit RWX output and remove storage-vendor hardcodes"
parent: epic-prove-population-path
covers: [R3, R5, R11, R12]
after: [14]
hitl: true
risk: high
---

# Admit RWX output and remove storage-vendor hardcodes

## Description

After Story 1.14, make product admission and PV checks storage-agnostic: remove hardcoded Trident provisioner, ontap-* class names and exact StorageClass parameter equality from controller/provider/storage/chart product paths. Drive output and scratch class selection from typed Helm/controller configuration (Immediate and WFFC class names, scratch class name, optional provisioner allowlist empty meaning any). Admit original and prime PVCs that share a single access mode of ReadWriteOnce or ReadWriteMany; keep request-owned scratch Block and ReadWriteOnce. Update architecture/contracts that still claim RWO-only or ontap-only product policy. Do not build a multi-class support matrix; prove one configured RWX Block conversion through handoff and external boot on the existing target, and keep kind/etl7 values pointing at the measured Trident classes for tests only.

## Requirements

Verify: Unit and fake-client tests accept non-Trident StorageClasses and RWX when configured, and still reject mismatched claim/prime access modes, unsupported volume modes and invalid sizes. With Helm values set to the current etl7 classes, existing Block/Filesystem paths still pass. On etl7, one RWX Block request using the configured class completes conversion, independent verification, original-PVC handoff and external guest boot. Grep of product (non-test) code shows no remaining csi.trident.netapp.io, ontap-san/ontap-nas or Trident parameter equality gates.

## References

- parent — _bmad-output/initiative-bootc-volume-populator/tickets/epic-prove-population-path/epic-prove-population-path.md
