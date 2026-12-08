---
id: 9
type: story
title: "Verify the prototype Helm lifecycle and retained identity"
parent: epic-prove-population-path
covers: [R5, R6, R7, R8, R11, R12]
after: [16, 17, 18, 19, 20]
hitl: false
risk: high
---

# Verify the prototype Helm lifecycle and retained identity

## Description

CUT 2026-12-08 (full container-worker adopt): Consume controller/reset/verifier image, installation-wide registry trust, Stories 1.15–1.16 storage and logLevel concepts, and the forthcoming adopt AD + operator-namespace privileged bootc-image-builder worker contracts. Complete typed lowerCamelCase values/schema, release-aware names, stable selectors, resources and RBAC where the long-lived controller stays non-elevated and only the dedicated operator-namespace worker SA may use the measured privileged profile. Chart must not install virtualization or publish/require a Quay worker appliance. Exercise install/upgrade/uninstall/reinstall with stable installationId and retained fingerprint key; preserve dynamic Pod workers/scratch/primes/copies, request records and populated PVCs at uninstall; adopt valid retained resources after reinstall; use selected default CRD lifecycle without custom hooks. Document configuration, prerequisites and retention; epic 4 still owns full supported-release operations.

## Requirements

Verify: Helm lint/render default/override/schema checks and kind lifecycle scenarios with active, failed and completed requests against the container worker: upgrade/reinstall preserves budget/evidence and adopts safely, uninstall preserves required resources, wrong identity/key fails closed, CRD behavior matches documented defaults, and values never require KubeVirt/appliance images for conversion workers.

## References

- parent — _bmad-output/initiative-bootc-volume-populator/tickets/epic-prove-population-path/epic-prove-population-path.md

## Notes

- Decision: 2026-12-08 — Board cut under full container-worker adopt. `after` includes Stories 1.18–1.20 (AD, bib integration, chart SA/SCC).
