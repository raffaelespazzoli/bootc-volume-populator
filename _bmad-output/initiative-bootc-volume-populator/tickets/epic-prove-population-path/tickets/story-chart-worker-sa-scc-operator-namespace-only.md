---
id: 20
type: story
title: "Chart worker SA/SCC: operator-namespace only"
parent: epic-prove-population-path
covers: [R7, R8, R11]
after: [18]
hitl: true
risk: high
---

# Chart worker SA/SCC: operator-namespace only

## Description

After Story 1.18 (and in parallel with or immediately after 1.19), ship Helm values/schema/templates for the privileged bib worker ServiceAccount and measured SCC/PSA binding only in the operator/controller namespace. Controller Deployment stays non-elevated. Prove chart defaults never bind the elevated SCC to tenant namespaces. Document install prerequisites. Negative test: tenant SA cannot use the product worker SCC. Out of scope: healing unrelated cluster SCCs (e.g. linux-bridge).

## Requirements

Verify: Helm lint/render with representative overrides; kind or OpenShift install shows worker SA in operator ns with required profile; controller lacks privileged; automated or scripted check fails closed when tenant tries to use the worker SCC. values.schema.json documents the surface.

## References

- parent — _bmad-output/initiative-bootc-volume-populator/tickets/epic-prove-population-path/epic-prove-population-path.md
