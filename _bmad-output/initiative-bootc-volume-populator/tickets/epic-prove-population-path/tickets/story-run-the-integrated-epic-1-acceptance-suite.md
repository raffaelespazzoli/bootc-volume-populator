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

Consolidate the earlier stories' tests into a reproducible closing acceptance suite, using a VM-capable local environment and separate target-platform evidence. Bootstrap minikube KVM2 with CRI-O, KubeVirt and Rook-Ceph RBD for the real appliance-Pod/guest lane. Retain fast simulated checks and require all eight epic evidence rows before closure.

## Requirements

Verify: From a clean checkout, bootstrap the isolated environment and run the documented acceptance entry points. Record exact versions, image digests, expected/actual outcomes and sanitized diagnostics before cleanup. Every epic evidence row must pass; failed, blocked and skipped checks prevent closure.

1. **Reproducible VM environment** (R7, R11, R12)
   Given a host with explicitly allocated resources, when bootstrap runs, it creates one isolated minikube KVM2/CRI-O profile and installs pinned, compatible Kubernetes, KubeVirt and supporting components. Verify nested KVM access inside nodes and usable KVM resources for guests; fail preflight instead of silently enabling emulation. Keep the kubeconfig/context scoped to the profile and leave unrelated clusters unchanged. Document CPU, memory and disk requirements based on the 8 GiB conversion guest, platform overhead, scratch/output claims and storage overhead; insufficient resources fail with an actionable diagnosis.

2. **Usable CSI storage** (R4, R7, R11, R12)
   Given dedicated empty virtual disks allocated to this test profile, when the pinned Rook-Ceph deployment starts, bounded checks establish monitor/OSD and RBD CSI readiness and successful data persistence on both Block and Filesystem PVCs. Explicitly select those disks; never discover and wipe arbitrary host disks. Record the development replication policy, capacity budget and reclaim behavior, without claiming production HA. Minikube's default provisioner is not a substitute for this gate. A failed storage smoke test stops dependent tests and collects diagnostics.

3. **Real worker appliance and guest execution** (R1, R2, R4, R7, R12)
   Given the Pod-hosted appliance and Go runtime delivered by Story 1.13, when a real request runs, the controller creates the digest-pinned Quay appliance Pod, its packaged guest executes conversion, and the versioned result/cessation contract is verified without a new worker VM/VMI. All built images use quay.io/raffaelespazzoli/<image-name>. A running VM, a boot message or a shutdown alone never counts as successful conversion. Missing appliance/controller prerequisites block this suite rather than substituting the old Pod fixture.

4. **Population and independent output verification** (R1, R2, R3, R4, R5)
   Given a supported datasource/PVC request, when the real controller completes population, the library performs prime/PV handoff and the original PVC binds to the expected PV and claim UID. Verify persisted raw output independently after the writer stops, then boot it using the external consumer workflow. Exercise applicable Block/Filesystem and WaitForFirstConsumer placement cases against the supported storage policy; reject unsupported combinations explicitly. Partial, corrupt or stale results must not produce success. Do not infer target storage support from local RBD results.

5. **Integrated failure and isolation matrix** (R2, R3, R5, R6, R8, R9, R10, R12)
   Given the earlier stories' scenario implementations, when the closing suite runs, it reuses coverage for credential selection and denied access, secret leakage, capacity/topology failures, interruption, persistent retry budgets, controller restart, concurrent requests, stale attempts and cleanup failures. Demonstrate one writer, trusted completion and protected completed output, including failed-prime/manual-recovery limits. Missing coverage is a failed acceptance row, not a skipped success.

6. **Helm lifecycle with appliance workers** (R5, R6, R7, R8, R11, R12)
   Given active, failed and completed requests on the VM-capable lane, when install, upgrade, uninstall and reinstall/adoption tests run, the retained installation/key identity and dynamic resources follow the adopted lifecycle contract. Wrong identity/key must fail closed. Include default/override lint, render, schema and CRD packaging checks. Resolve the existing kind Helm timeout or document an explicit replacement mapping and pass equivalent VM-lane coverage; changing platforms alone does not resolve the recorded failure.

7. **Separate target-platform gate** (R4, R5, R7, R8, R12)
   Given authorized etl7 access, when the target acceptance lane runs, use context etl7, controller namespace bootc-volume-upload, test namespace bootc-volume-upload-test and ontap-san Block/scratch plus ontap-nas Filesystem storage. Record the actual OpenShift/Virtualization versions against the planned 4.22 baseline, conversion, external guest boot, storage and least-privilege results. Local minikube success cannot establish SCC/SELinux, Trident or target-platform compatibility. Unsupported or unavailable target checks remain blocked.

8. **Repeatable evidence and bounded cleanup** (R1, R2, R3, R4, R5, R6, R7, R8, R9, R10, R11, R12)
   Given a clean checkout, when documented bootstrap/test/teardown commands execute, bounded waits and nonzero failure exits prevent false success. Produce a matrix linking all eight epic evidence rows to actual sanitized evidence, tested identities and versions. Collect diagnostics before cleanup and provide an explicit retain-on-failure option. Teardown removes only the owned test environment/resources and preserves unrelated resources. Label kind fixture simulation, local real VM conversion and target-platform checks separately. Human owners review results before epic acceptance.

## Boundaries

- Infrastructure bootstrap belongs to the development/test harness. The product Helm chart does not install KubeVirt or Ceph or configure host virtualization.
- Follow AD-18: VM lifecycle is permitted for conversion workers; consumer-VM lifecycle remains an external validation workflow. For the appliance worker, apply the scoped minimum elevated security profile authorized in the initiative Notes on 2026-11-11 and validated by Story 1.13. Other workloads do not inherit that profile. Document the platform operators' infrastructure privileges separately from the populator's permissions.
- Reuse the controller, result protocol, appliance pipeline and scenario tests from their owning earlier stories; this closing story must not hide missing product implementation. Keep dependency on story 1.11; reusable environment tooling may be introduced by earlier owning stories and consolidated here.
- Preserve fast unit/envtest and simulated kind coverage where useful. A simulated converter is never accepted as real conversion evidence.
- Install CDI only if the selected import tests require it; containerDisk boot alone is not a reason to add it. Pin it if required.

## References

- parent — _bmad-output/initiative-bootc-volume-populator/tickets/epic-prove-population-path/epic-prove-population-path.md, Requirements and acceptance evidence.
- architecture — _bmad-output/initiative-bootc-volume-populator/architecture-bootc-volume-populator/vm-worker-architecture.md, AD-18 worker appliance and security boundary.
- design — docs/vm-test-environment.md, reference configuration, test split and local resource assessment.
- evidence — docs/vm-worker-feasibility.md and docs/vm-interruption-retry.md, measured VM conversion and fresh-storage retry limits.

## Notes

- Decision: 2026-11-08 — At user request, expand existing story 1.12 rather than create a duplicate integration story. Select minikube KVM2/CRI-O, KubeVirt and Rook-Ceph RBD as the default local VM acceptance environment, using the dr-orchestrator setup as a reference.
- Human steps: Allocate sufficient host disk/RAM and virtualization access; provide target-cluster access and retained installation identity; make new Quay repositories public when needed; review target security/storage evidence and epic acceptance.
- Execution gate: Story 1.11 and its predecessors remain prerequisites. Exact compatible version pins, measured resource allocation and target permissions must be recorded by implementation; the local readiness assessment is not a deployed environment. This criteria draft remains unrefined pending the normal pre-build review.
- Risk: High — unsafe disk selection can destroy data and incomplete/simulated evidence can falsely approve feasibility. Review disk ownership/teardown and independently trace each acceptance result before closure.

- Decision: 2026-11-11 — Consume Story 1.13 through the existing closing-sweep dependency. Validate its Pod-hosted appliance, Go runtime, compatibility and measured security profile; do not require the superseded VM/VMI/cloud-init path for new attempts. Historical old-worker recovery tests remain required.
