---
id: 16
type: story
title: "Expose gated appliance conversion logs"
parent: epic-prove-population-path
covers: [R9, R12]
after: [15]
hitl: false
risk: medium
---

# Expose gated appliance conversion logs

## Description

After Story 1.15, add an installation-scoped logLevel (Helm/controller → frozen per attempt on the worker/guest config). Default keeps today's safe serial allowlist and adds the missing builder-load stage. logLevel=debug disables the launcher diagnosticWriter filter and redirects guest conversion subprocess stderr (and non-captured build output) to the serial console that already reaches the appliance Pod stdout, accepting possible credential or registry leakage in that mode. Never expose logLevel on BootcImage or other user request fields. Document the debug risk and how to collect oc logs from the worker Pod.

## Requirements

Verify: Unit tests prove default filtering still drops arbitrary serial lines while emitting stages including builder-load, and debug passes through representative builder/planner text. A kind or etl7 conversion with default logLevel shows builder-load in worker logs without raw image-builder stderr; the same path with debug shows planner/builder failure detail in the appliance container log. Confirm logLevel cannot be set from BootcImage and that credentials are not required to appear in default-mode logs.

## References

- parent — _bmad-output/initiative-bootc-volume-populator/tickets/epic-prove-population-path/epic-prove-population-path.md
