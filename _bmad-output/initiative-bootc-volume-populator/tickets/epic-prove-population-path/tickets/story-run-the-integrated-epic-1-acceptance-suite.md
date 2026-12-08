---
id: 12
type: story
title: "Run the integrated Epic 1 acceptance suite"
parent: epic-prove-population-path
covers: [R1, R2, R3, R4, R5, R6, R7, R8, R9, R10, R11, R12]
after: [11]
hitl: true
risk: high
refined: false
---

# Run the integrated Epic 1 acceptance suite

## Description

Consolidate earlier stories' tests into a reproducible closing acceptance suite for the **adopted operator-namespace privileged `bootc-image-builder` Pod worker**. Use kind (or equivalent) for controller/provider/lifecycle and isolation matrices; keep **separate etl7/ontap target evidence** for real conversion, handoff, external consumer boot and measured privilege. Do **not** require minikube KVM2/KubeVirt as a conversion-worker lane. Collect all eight epic evidence rows before closure.

## Requirements

Verify: From a clean checkout, run the documented acceptance entry points for the container-worker path. Record exact versions, image digests, expected/actual outcomes and sanitized diagnostics before cleanup. Every epic evidence row must pass; failed, blocked and skipped checks prevent closure.

1. **Reproducible controller/test environment** (R7, R11, R12)
   Given a clean checkout, when bootstrap runs, it creates or reuses the documented kind (or equivalent) fixture environment with a storage provisioner that exercises PVC-prime/PV handoff. Keep kubeconfig scoped; leave unrelated clusters unchanged. Insufficient resources fail with an actionable diagnosis. Nested KVM / KubeVirt bootstrap is **not** required for conversion workers.

2. **Usable CSI storage for handoff** (R4, R7, R11, R12)
   Given the selected test storage, bounded checks establish Block and/or Filesystem PVC persistence needed for prime/PV handoff proofs used by the suite. A failed storage smoke test stops dependent tests and collects diagnostics. Local provisioner success does not claim etl7/Trident support.

3. **Real container conversion worker** (R1, R2, R4, R7, R12)
   Given the adopted operator-namespace privileged nested `bootc-image-builder` worker (Story 1.17 foundation + adopt/integration predecessors), when a real request runs on the target lane, the controller creates that digest-pinned worker Pod (not an appliance/QEMU guest, not a worker VM/VMI). A Pod exit alone never counts as successful conversion. Missing container-worker prerequisites block this suite rather than substituting the appliance path or the old fixture as “real conversion.”

4. **Population and independent output verification** (R1, R2, R3, R4, R5)
   Given a supported datasource/PVC request, when the real controller completes population, the library performs prime/PV handoff and the original PVC binds to the expected PV and claim UID. Verify persisted raw output independently after the writer stops, then boot it using the **external consumer** VM workflow. Exercise applicable Block/Filesystem and WaitForFirstConsumer cases against the supported storage policy; reject unsupported combinations explicitly. Partial, corrupt or stale results must not produce success.

5. **Integrated failure and isolation matrix** (R2, R3, R5, R6, R8, R9, R10, R12)
   Given earlier stories' scenario implementations, when the closing suite runs, it reuses coverage for credential selection and denied access, secret leakage, capacity/topology failures, interruption, persistent retry budgets, controller restart, concurrent requests, stale attempts and cleanup failures — rebound to Pod workers. Demonstrate one writer, trusted completion and protected completed output, including failed-prime/manual-recovery limits. Missing coverage is a failed acceptance row, not a skipped success.

6. **Helm lifecycle with container workers** (R5, R6, R7, R8, R11, R12)
   Given active, failed and completed requests, when install, upgrade, uninstall and reinstall/adoption tests run, the retained installation/key identity and dynamic Pod workers/scratch/primes/copies follow the adopted lifecycle contract. Wrong identity/key must fail closed. Include default/override lint, render, schema and CRD packaging checks. Chart must not install virtualization or require Quay appliance images for workers.

7. **Separate target-platform gate** (R4, R5, R7, R8, R12)
   Given authorized etl7 access, when the target acceptance lane runs, use context etl7, controller namespace `bootc-volume-upload`, test namespace `bootc-volume-upload-test` and the configured ontap (or Helm-selected) storage. Record actual OpenShift versions, conversion, external guest boot, storage and measured worker privilege results. Kind success cannot establish SCC/SELinux or target-platform compatibility. Unsupported or unavailable target checks remain blocked.

8. **Repeatable evidence and bounded cleanup** (R1–R12)
   Given a clean checkout, when documented bootstrap/test/teardown commands execute, bounded waits and nonzero failure exits prevent false success. Produce a matrix linking all eight epic evidence rows to actual sanitized evidence. Collect diagnostics before cleanup; provide retain-on-failure. Label kind simulation, local orchestration and target-platform checks separately. Human owners review before epic acceptance.

## Boundaries

- Infrastructure bootstrap belongs to the development/test harness. The product Helm chart does not install KubeVirt, Ceph or host virtualization.
- **Full adopt 2026-12-08:** conversion workers are operator-namespace privileged nested `bootc-image-builder` Pods. Consumer-VM lifecycle remains an external validation workflow. AD-18 appliance/VM workers are not the living acceptance path.
- Reuse controller, result protocol and scenario tests from owning earlier stories; this closing story must not hide missing product implementation. Depends on story 1.11.
- Preserve fast unit/envtest and simulated kind coverage where useful. A simulated converter is never accepted as real conversion evidence.
- Story 1.13 appliance evidence remains historical; do not require appliance publication for suite green.

## References

- parent — `_bmad-output/initiative-bootc-volume-populator/tickets/epic-prove-population-path/epic-prove-population-path.md`
- spike foundation — Story 1.17 / `docs/story-1.17-decision-memo.md` (superseded hybrid recommendation by 2026-12-08 full adopt)
- historical appliance — Story 1.13 evidence (not living worker path)

## Notes

- Decision: 2026-12-08 — Board cut under full container-worker adopt. Drop minikube KVM2/KubeVirt-as-worker lane; suite centers on privileged bib Pod workers + separate etl7 target gate. New adopt/integration stories (cut next) remain prerequisites before this story is buildable as written.
- Decision: 2026-11-08 — At user request, expand existing story 1.12 rather than create a duplicate integration story. Select minikube KVM2/CRI-O, KubeVirt and Rook-Ceph RBD as the default local VM acceptance environment, using the dr-orchestrator setup as a reference. **Superseded for worker shape by 2026-12-08 cut.**
- Human steps: Provide target-cluster access and retained installation identity; review target security/storage evidence and epic acceptance.
- Execution gate: Story 1.11 and predecessors remain prerequisites. This criteria draft remains unrefined pending pre-build review after adopt stories land.
- Risk: High — incomplete/simulated evidence can falsely approve feasibility. Independently trace each acceptance result before closure.
- Decision: 2026-11-11 — Consume Story 1.13 through the closing-sweep dependency. **Superseded for new-attempt workers by 2026-12-08;** historical appliance recovery tests only if still required for retained old records.
