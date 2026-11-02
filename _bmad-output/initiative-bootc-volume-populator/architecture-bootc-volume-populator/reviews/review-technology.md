> **Historical review — disposition updated 2026-11-01:** The user has adopted controller-namespace primes/workers, direct default-Secret mounting, and temporary inward copies of explicit user Secrets with success/failure cleanup. Earlier claims about required user-namespace primes or outward default-Secret copies below describe the superseded design. F1 is resolved at design level; authorization, converter feasibility and other contracts remain gated. See the [updated validation report](validation-2026-11-01/validation-report.md) and current AD-2/AD-4/AD-7.

# Technology reality check — 2026-11-01

**Verdict: not ready for implementation approval.** The chosen library has a verified topology incompatibility; converter least-privilege feasibility remains an acknowledged, unpassed gate. No changes were made to the spine or memlog.

## TECH-1 — Blocker: pinned library cannot provide the required same-namespace topology unmodified

**Location:** AD-2; Deferred / Library topology and default credential handoff.

The v3.2.0 source makes this stronger than an unresolved configuration question. `syncPvc` returns without processing claims whose namespace equals the configured populator namespace (lines 615–619). Prime lookup (723), creation (779), and deletion (998) use that fixed namespace. The mutator runs before creation but does not alter the API client's namespace; changing object metadata alone cannot change the request endpoint or subsequent lookup/cleanup. Provider callbacks do not replace those library-owned operations.

Consequently, setting Namespace to the user's namespace causes the original claim to be ignored, while setting another namespace places the prime elsewhere. The spine correctly requires reopening integration rather than silently moving resources, but that reopening is now necessary. Select and prove an integration adaptation (upstream enhancement, maintained patch, or different orchestration boundary) before implementation approval; include two request namespaces and lifecycle cleanup in the proof.

Evidence: [pinned controller source](https://github.com/kubernetes-csi/lib-volume-populator/blob/v3.2.0/populator-machinery/controller.go#L615). Downloaded the pinned public source into `/tmp/architecture-lib-controller.go` and inspected it directly. [Public API documentation](https://pkg.go.dev/github.com/kubernetes-csi/lib-volume-populator/v3/populator-machinery) also distinguishes resource Namespace from CrossNamespace datasource support.

Exact source anchors: `if c.populatorNamespace == pvcNamespace {` followed by `return nil`; creation calls `PersistentVolumeClaims(c.populatorNamespace).Create(ctx, pvcPrime, metav1.CreateOptions{})`. Retrieval used `curl -L --fail --max-time 20` against `https://raw.githubusercontent.com/kubernetes-csi/lib-volume-populator/v3.2.0/populator-machinery/controller.go`, followed by line-numbered `rg` and targeted `sed` inspection; curl exited 0 and downloaded 38,164 bytes.

## TECH-2 — Blocker: Image Builder security fit is unproven

**Location:** AD-4, AD-6; Deferred / Converter feasibility and runtime profile.

Upstream documents root requirements for many builds involving loop devices and mounts; its container example uses privileged execution. This confirms the spine's warning, not that every build is impossible without privilege. Documentation alone cannot establish compliance with the forbidden privileged mode/host device/host mount profile on OpenShift. No target-cluster prototype evidence was supplied in the reviewed architecture and memlog.

Complete the already-required proof using the pinned worker image and exact allowed SCC/securityContext, application credential handoff, PVC output, restart behavior, and a VM boot. Reopen AD-6 if the allowed profile cannot work. Do not promote AD-6 from provisional direction to proven implementation fit.

Evidence: [Image Builder usage](https://osbuild.org/docs/developer-guide/projects/image-builder/usage/) and [upstream README](https://github.com/osbuild/image-builder). These also support the worker's local container-storage staging approach; they do not prove the target Kubernetes runtime.

## TECH-3 — Nonblocking evidence qualification: version existence does not establish tested compatibility

| Pin / claim | Current evidence | Assessment |
| --- | --- | --- |
| Go 1.27.3 | [official release history](https://golang.google.cn/doc/devel/release), [downloads](https://golang.org/toolchain) | Exists; release history records 2026-10-19. |
| Kubebuilder 4.16.0 | [official releases](https://github.com/kubernetes-sigs/kubebuilder/releases) | Exists; release assets dated 2026-09-10. |
| lib-volume-populator v3.2.0 | [versioned source](https://github.com/kubernetes-csi/lib-volume-populator/blob/v3.2.0/populator-machinery/controller.go), [API docs](https://pkg.go.dev/github.com/kubernetes-csi/lib-volume-populator/v3/populator-machinery) | Exists. Indexed API page warns it is not the latest module version; do not reaffirm the memlog's historical latest-release assertion without another check. A deliberate older pin is not itself a defect. |
| Image Builder v87.0.0 | [release](https://github.com/osbuild/image-builder/releases/tag/v87.0.0) | Exists; release dated 2026-10-14. |
| OCP 4.22 / Kubernetes 1.35 | [Red Hat release notes](https://docs.redhat.com/en/documentation/openshift_container_platform/4.22/html/release_notes/ocp-4-22-release-notes) | Mapping confirmed. |

No dependency build, generated-project compile, OpenShift Virtualization runtime, CSI matrix, or conversion prototype was executed in this review. Kubebuilder and Go existence must not be reported as proof that a combined dependency set builds. The v3.2.0 release-note claim about recommended Kubernetes version was not independently retrieved (web cache miss); this is unavailable verification, not evidence that the claim is false.

## Evidence boundary

Read the current architecture and its `.memlog.md`. Checked primary upstream documentation and version pages. Initial sandbox DNS failure fetching the pinned library source was resolved by an approved network read; source inspection succeeded. No architecture editing, version rebinding, implementation changes, or experimental runtime results are implied.
