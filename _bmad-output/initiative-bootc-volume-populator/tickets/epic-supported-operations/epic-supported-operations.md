---
type: epic
title: "Install, upgrade and recover a supported release"
parent: initiative-bootc-volume-populator
covers: ["R7", "R8", "R11", "R12"]
sources: ["_bmad-output/initiative-bootc-volume-populator/initiative-bootc-volume-populator.md"]
companions: ["_bmad-output/initiative-bootc-volume-populator/architecture-bootc-volume-populator/architecture-bootc-volume-populator.md", "_bmad-output/initiative-bootc-volume-populator/architecture-bootc-volume-populator/technical-design-bootc-volume-populator.md"]
after: []
refined: false
risk: high
---

# Install, upgrade and recover a supported release

## Description

Finish and verify the Helm lifecycle using the baseline from epic 1 and the runtime/adoption contracts from epics 2 and 3: typed documented values and schema, least-privilege RBAC, digest-pinned worker deployment, upgrade adoption without restarting valid attempts, uninstall retention of workers/primes/scratch/credential copies and populated PVCs, and reinstall adoption/cleanup using stable validated installation identity. Test selected default CRD lifecycle behavior without custom preservation hooks. Own supported-platform release acceptance, z-stream/guest/storage/boot-mode compatibility matrix, measured resource guidance, credential and recovery runbooks, prerequisites and unsupported-input guidance. Run integrated kind lifecycle tests and separate OpenShift 4.22 conversion/boot/security acceptance for every supported case before releasing; VM lifecycle and virtualization installation remain external.

## Outcome

Administrators can install, upgrade, uninstall and reinstall the supported release with documented compatibility and predictable retention and recovery.

## Done when

- AD-14 request records survive worker cleanup, controller replacement and uninstall/reinstall; retry budget and verified completion are preserved. Missing/inconsistent records stop unsafe writes unless sufficient owned evidence reconstructs them. Records remain while the original PVC exists and are removed only after its deletion and confirmed cleanup, including explicitly retained prime/finalizer obligations. Integration tests cover each transition.

- The production chart exposes documented typed values/schema, release-aware names, stable selectors, configurable resources, justified service accounts/RBAC and a digest-pinned worker; lint/render/install checks pass.
- Upgrade adopts live workers and retained results without unnecessary restart; uninstall retains populated PVCs and dynamic workers/primes/scratch/credential copies; reinstall with stable identity safely adopts and resumes cleanup.
- The selected default Helm CRD lifecycle is documented and tested without custom preservation/deletion hooks; namespace/resource deletion exclusions are explicit.
- Kind install/upgrade/uninstall/reinstall tests cover in-flight work, handoff and unrelated-resource protection; target OpenShift/Virtualization 4.22 acceptance separately proves real conversion and VM boot for every supported case.
- The tested z-stream, guest/boot/storage/capacity matrix, measured resource envelope, prerequisites, credentials, unsupported configurations and recovery runbooks are available before release.
- The release security review verifies every permission/mount/capability/device and no secret leakage, with all least-privilege and supported-platform gates passed.

## Boundaries

Own chart lifecycle, release acceptance, support matrix and operator documentation. Consume the baseline and runtime contracts from epics 1–3; do not substitute Helm hooks for runtime cleanup or introduce custom CRD lifecycle policy.

- Must not change: AD-1 through AD-16 and initiative C1–C8 remain binding; other deferred decisions remain unresolved.
- Out of scope: VM lifecycle, installation of virtualization, arbitrary non-bootc conversion and external disk publication.

## References

- parent — _bmad-output/initiative-bootc-volume-populator/initiative-bootc-volume-populator.md, Requirements R7, R8, R11, R12; Constraints C1–C8; approved Boundaries.
- architecture — _bmad-output/initiative-bootc-volume-populator/architecture-bootc-volume-populator/architecture-bootc-volume-populator.md, AD-1–AD-16 and Deferred.
- design — _bmad-output/initiative-bootc-volume-populator/architecture-bootc-volume-populator/technical-design-bootc-volume-populator.md, request lifecycle, conversion prototype and open design questions.

## Notes

- Decision: 2026-11-02 — Supersedes the R2-3/R2-4 deferral notes below: apply adopted AD-14–AD-16. Keep the library unchanged; accept retained failed primes/finalizers with operator intervention where its cleanup cannot run. Those policy choices no longer block refinement; shared record/result/API conventions and prototype evidence remain gates. No stories are created by this update.

- Decision (superseded by later adoption above): 2026-11-02 — Keep R2-3 and R2-4 deferred; dependent story decomposition is blocked by explicit user instruction. This epic remains unrefined. Prerequisite-gated scope is preserved rather than reduced or treated as resolved.

- Decision: 2026-11-02 — User approved the four-epic outcome split and build order; implementation has not been started.
- Waits on epic 1 because: Helm baseline and target-cluster prototype evidence.
- Waits on epic 2 because: enforced authorization/security profile and supported population behavior.
- Waits on epic 3 because: restart-safe attempt adoption, retained completion, cleanup and ownership contracts.
- Open question: Shared schema validation, annotation/reason and stable ownership details must be adopted in the architecture spine before dependent story decomposition.
