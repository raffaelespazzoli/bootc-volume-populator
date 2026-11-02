# F8 rubric and requirements review

Scope: AD-12, technical design, initiative and PRD; 2026-11-01. Documentation review only; no runtime validation.

## Findings

1. **Medium — stale AD-2 boundary.** AD-2 Prevents says image credentials do not share the controller process, while AD-12 explicitly gives registry authentication and selected-credential reads to the controller. Narrow AD-2 to conversion execution and volume mounting, preserving worker service-account isolation.
2. **Medium — authoritative access requirement still singular.** Initiative R8 allows only image credentials and the output PVC; PRD FR-8 says only the credentials and PVC needed. Explicitly include request-owned scratch storage and controller preflight in those requirements so the AD-12 linkage does not contradict the authoritative requirement text.

## Checks passed

- AD-12 has stable ID, Binds/Prevents/Rule and adopted status; no datasource spec fields added.
- Controller credential authentication, per-attempt digest resolution and capacity preflight are explicit; worker still detects runtime failures.
- Provider/library creation ownership is distinct; original claim is not mounted as a third worker volume.
- Scratch cleanup, retry isolation, uninstall retention and stable ownership inherit AD-8/AD-11.
- Capacity policy, output mapping and platform feasibility remain prototype gates rather than unsupported guarantees.
- Current component diagrams now include scratch and controller registry authentication; no stale one-volume structure remains in those diagrams.
- Structured worker errors preserve the no-log-parsing contract; controller maps them into original-PVC observability.

Disposition: adopt after the two wording fixes above. F8 policy can be closed while measured sizing and runtime support remain open.

## Recheck

Both findings resolved in the current files: AD-2 now isolates conversion execution/volume mounting and worker identity while explicitly permitting AD-12 credential preflight; initiative R8 and PRD FR-8 now permit authorized request-owned scratch and output PVCs. PASS for this update; no remaining blocking rubric findings. Prototype gates remain unchanged.
