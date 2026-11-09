# Local VM test environment plan

Inspected 2026-11-08 at the user's request. This is a migration assessment, not a newly deployed cluster. The previously recorded kind Helm failure was resolved by the event-driven observer refactor; see [Helm regression evidence](observer-helm-regression.md).

## Reference configuration

The user's `/home/rspazzol/git/dr-orchestrator/hack/multisite/setup-clusters.sh` starts minikube with `--driver=kvm2`, `--container-runtime=cri-o`, and extra node disks for Rook-Ceph. It configures CRI-O `device_ownership_from_security_context = true` for non-root block-device consumers. The multisite setup also installs Cilium and cluster mesh; those are requirements of that project, not prerequisites for this populator.

`setup-kubevirt.sh` checks `/dev/kvm` inside each minikube node and access from virt-handler, installs KubeVirt (script default v1.8.4), and exercises containerDisk and PVC-backed guests. It deliberately requires KVM rather than an emulation fallback. CDI is also installed for that project's disk-import workflow. The reference resolves some versions dynamically and uses unpinned smoke images: a port to this project must pin Kubernetes, minikube, KubeVirt, storage tooling and image digests instead of copying those defaults unchanged.

## Selected test split

- Keep unit/envtest and the existing simulated orchestration/storage tests as fast checks. Their kind lifecycle timeout was resolved on 2026-11-08: the full fixture integration and Helm lifecycle suite passed after the observer refactor with all old records retained and no timeout increase.
- Add a separate isolated minikube KVM2/CRI-O/KubeVirt lane for the adopted VM worker: containerDisk boot, cloud-init, serial logs, conversion, independent persistence checks, interruption, controller adoption and Helm lifecycle with real VM workers.
- Install pinned Rook-Ceph with RBD CSI on dedicated empty virtual disks for the default local lane, proving both Block and Filesystem persistence and the required lib-volume-populator prime/PV handoff. Minikube's default storage alone is not evidence for those contracts. Select and test Block support explicitly; do not assume the old kind fixture's Filesystem path covers it.
- Keep etl7 as the OpenShift security, ontap-san and supported-platform validation lane. Generic minikube success cannot establish OpenShift SCC/SELinux or Trident compatibility.

The reference defaults to 6 GiB worker-node RAM; that cannot fit this prototype's 8 GiB guest plus platform overhead. Node memory and disk budgets must be adapted to the measured workload.

A single isolated cluster is sufficient for this project's first VM lane. Do not copy the reference's two four-node clusters, cluster mesh, ScyllaDB or DR workloads. CDI need is determined by the selected import/storage tests; booting the worker directly from containerDisk does not itself require a CDI import.

## Current local readiness

Read-only host checks found nested Intel KVM enabled (`Y`) and minikube installed. `/home` had about 12 GiB free and 16 GiB RAM available, with substantial existing swap use. The successful conversion guest alone uses 8 GiB RAM plus launcher overhead and 40 GiB/20 GiB scratch/output claims. A new local VM/storage environment needs a deliberate disk/resource allocation first; no existing profiles were altered or removed, and no host virtualization settings were changed.

## Primary references

- [Minikube KVM2 driver](https://minikube.sigs.k8s.io/docs/drivers/kvm2/)
- [KubeVirt minikube quickstart](https://kubevirt.io/quickstart_minikube/)
- [Linux KVM nested guests](https://www.kernel.org/doc/html/next/virt/kvm/x86/running-nested-guests.html)

## Integration story

Story 1.12, `tickets/epic-prove-population-path/tickets/story-run-the-integrated-epic-1-acceptance-suite.md` under the initiative, records the bootstrap, storage, VM, controller, Helm and target-platform acceptance criteria. This is the selected plan, not an installed environment. The closing suite retains its dependency on story 1.11; earlier stories may supply reusable environment tooling for their own checks.
