> Superseded by the [round-two review](../validation-2026-11-01-round2/validation-report.md). Earlier finding history follows.

# Architecture validation — 1 November 2026

**Verdict: The current architecture is not complete for implementation or downstream epic decomposition. It is a coherent, structurally valid draft suitable for focused architecture decisions and feasibility work.**

Validated on 1 November 2026 against the initiative R1–R12 and C1–C8, the current spine and memlog, technical-design companion, PRD and addendum. Three independent reviewers ran: rubric, technology reality check, and adversarial seams. Updated after the user adopted controller-namespace topology, inward credential copying and AD-8 per-attempt image/retry/completion semantics and AD-9 original-PVC events/annotations. Architecture, technical design, product references and decision log now reflect the change; no product code was implemented.

The deterministic lint returned ok=true with zero findings. It checks mechanical structure, not semantic completeness, runtime compatibility or diagram rendering. No target-cluster prototype, VM boot, build or integration test was run. All requirements and constraints have topic coverage; coverage does not mean their gates have passed. The namespace finding was confirmed by inspecting the pinned upstream source, including lookup/create/delete and the same-namespace early return.

## Findings

F1, F5, F6, F7, F8 and F9 resolved at design level; three high-priority findings, zero medium findings and one low-priority cleanup group remain. Severity describes planning risk; it is not a claim that deployed software is vulnerable.

### F1 · Resolved — Controller-namespace topology adopted

**Location:** AD-2; technical design namespace boundary.

The user adopted the library working namespace as the controller namespace. PVC prime and conversion worker live there; original PVC and datasource stay together in a separate user namespace. This matches pinned v3.2.0 prime placement and removes the prior topology contradiction. [Primary evidence](https://github.com/kubernetes-csi/lib-volume-populator/blob/v3.2.0/populator-machinery/controller.go#L615).

**Disposition:** Resolved at design level. Verify provisioning, scheduling and PV handoff on the target cluster; no library fork is required for this placement.

**Owner / deadline:** Architecture/engineering; target-cluster integration test.
**Review coverage:** TECH-1 resolved by adopted update.

### F2 · High — Credential enforcement remains a security gate

**Location:** AD-4 / AD-7.

The outward default-Secret exposure path is removed: workers mount the default directly in the protected controller namespace. Explicit user Secrets are copied inward and deleted after success/failure. The design now requires tenant exclusion, isolated worker identity and owned-copy cleanup. Exact request authorization, default repository eligibility and enforcement evidence remain open. [Primary evidence](https://kubernetes.io/docs/concepts/security/secrets-good-practices/).

**Disposition:** Prove narrow authorized user-Secret reads, default eligibility, tenant and worker isolation, and restart-safe copy cleanup. Failure cleanup must run independently of the library normal cleanup callback.

**Owner / deadline:** Security/platform; before security approval.
**Review coverage:** Credential-copy direction fixed; enforcement remains open.

### F3 · High — Converter feasibility remains an unpassed gate

**Location:** AD-4 / AD-6; Deferred converter feasibility.

The selected Image Builder direction has no target-platform evidence proving allowed capabilities/devices/mounts, persistent raw output and a successful VM boot. Upstream root and privileged examples identify a risk; they do not prove that every compliant approach is impossible. [Primary evidence](https://osbuild.org/docs/developer-guide/projects/image-builder/usage/).

**Disposition:** Discuss / evidence gate: run the recorded least-privilege prototype after resolving topology. Capture security profile, raw output durability, interrupted-run behavior and boot evidence. Reopen AD-6 if the gate fails.

**Owner / deadline:** Engineering/security/platform; before implementation approval.
**Review coverage:** TECH-2; rubric H1.

### F4 · High — Attempt contract adopted; mutation and output integration remain open

**Location:** AD-8; technical design Image resolution, retries and completion.

Tags resolve once per attempt; new attempts may select newer digests. Workers receive only digests, fresh pod UIDs distinguish attempts, credential cleanup/results are attempt-bound, and only one attempt writes the prime. Changed-digest retries start clean. Completion is current-worker success after verified PVC output, retained before worker deletion. These decisions narrow the original finding.

**Disposition:** Before worker stories, decide datasource edits/replacement and credential rotation between attempts, select durable attempt/result storage, and verify exact filesystem-file/block-device output mapping and checks against the pinned CLI. Do not assume direct block support.

**Owner / deadline:** Architecture/engineering; before worker decomposition.
**Review coverage:** F4 partially resolved by AD-8; residual decisions and integration verification remain.

### F5 · Resolved — Original-PVC events and annotations adopted

**Location:** AD-9; technical design Events and persistent request state.

The original PVC carries lifecycle/error events and controller-owned annotations for phase, stage, safe reason, retryability and current attempt. The controller/provider owns dedicated keys; workers do not write status. Kubernetes owns PVC binding status. Succeeded requires verified current-attempt output and the expected PV bound to the original PVC UID. Shared datasource progress cannot collide.

**Disposition:** Resolved at design level. Before implementation, specify common annotation keys and bounded reasons; test conflict handling, stale attempts, restart recovery, event expiry and binding failures. Annotations are observable state, not trusted authorization or standalone completion proof.

**Owner / deadline:** Architecture/engineering; implementation validation.
**Review coverage:** F5 resolved by AD-9.

### F6 · Resolved — BootcImage API identity adopted

AD-10 fixes group `bootc-volume-populator.redhat-cop.com`, kind `BootcImage`, version `v1alpha1`, plural `bootcimages` and namespaced scope. The CRD name is `bootcimages.bootc-volume-populator.redhat-cop.com`. Datasource/PVC namespace placement was already settled. CRD, generated API, controller, registration, Helm and examples must agree. Detailed schema validation and generated-manifest tests remain implementation work.

**Disposition:** Resolved at design level by the user decision. No CRD was generated or installed.

### F7 · Resolved — Controller lifecycle and retention policy adopted

AD-11 requires replacement controllers to adopt existing workers, preserve the successful-termination contract and apply AD-9 binding checks. Failures use original-PVC events with bounded sanitized logs when available. Uninstall leaves runtime workers/primes/temporary Secret copies; interrupted handoff and credential retention while the controller is absent are explicitly accepted. Stable installation/request/attempt labels or annotations support validated reinstallation adoption without Deployment-triggered GC. Selected Helm packaging defaults govern CRD lifecycle and must be documented. Explicit namespace/resource deletion is outside retention guarantees.

**Disposition:** Resolved at design level. Implement and test marker schema, upgrade compatibility, sanitized log reporting, concrete Helm defaults and recovery. Automatic cleanup requires an available controller; no runtime test was performed.

### F8 · Resolved — Validation ownership and two-volume storage adopted

AD-12 assigns controller credential/registry authentication, per-attempt digest resolution, capacity checks and infrastructure diagnostics. Provider code manages scratch; the library manages output prime. Worker validates image/build compatibility and detects runtime failures. Controller maps small structured worker outcomes to original-PVC events/annotations. Scratch inherits AD-11 retention and recovery.

**Disposition:** Resolved at design level. Sizing policy, storage topology, Image Builder scratch/output mapping and exact worker failure encoding remain prototype/implementation gates; no runtime validation is claimed.

### F9 · Resolved — Compatibility verification assigned to implementation

The user accepts initial baseline versions, pinned dependencies/artifacts, scaffold build checks, and platform/worker/Helm prototype and release tests. Record tested combinations before claiming support; latest-release status is not required. This resolves the policy question, not the tests themselves.

**Disposition:** Implementation/release evidence gate; no compatibility test claimed.

### F10 · Low — Residual requirement traceability

**Location:** Capability map.

Credential assumption wording and AD-7 image/credential references are reconciled. Resource-envelope C6 and implementation-enforcement C8 traceability remains indirect.

**Disposition:** Improve remaining traceability during the relevant planning pass.

**Owner / deadline:** Architecture; implementation planning.
**Review coverage:** Rubric L1 resolved; residual L2.

## Path to completion

1. Prove the adopted placement on the target cluster and close F2 authorization/enforcement checks.
2. Run the F3 feasibility prototype with the selected topology and security profile.
3. Close the remaining F4 contracts, validate AD-12 sizing/storage integration. F5–F8 decisions are adopted.
4. Resolve remaining shared contracts and feasibility gates, then rerun the reviewer gate before downstream slicing.

Exact metrics, measured capacity limits, tested z-streams and guest matrices may remain deferred until their stated evidence gates. They should not be invented to make the document appear complete.

## Historical independent reviews

[Requirement-by-requirement rubric](../review-rubric.md)
[Technology and pinned source evidence](../review-technology.md)
[Adversarial seam review](../review-adversarial.md)

## Original review source fingerprints (before topology update)

Spine SHA-256: `37482b862e9044951ca8bd9f402aa791cf25641a28a61f69feb7b4e5efa79107`
Memlog SHA-256: `c86e5b4293f7286f27ed30dc5c420e9267cc0dc32b0240af460ecfdbde9e444e`
Technical design SHA-256: `f7d61af808057e420410ceb09c4b009bb7347cb9086ed9a87830273f679420f8`

## Topology update reviews

- [Rubric and input reconciliation](../review-topology-update-rubric.md)
- [Technology](../review-topology-update-technology.md)
- [Adversarial](../review-topology-update-adversarial.md)

## AD-8 and AD-9 reviews

- [F4 rubric](../review-f4-rubric.md)
- [F4 technology](../review-f4-technology.md)
- [F4 adversarial](../review-f4-adversarial.md)
- [F5 rubric](../review-f5-rubric.md)
- [F5 technology](../review-f5-technology.md)
- [F5 adversarial](../review-f5-adversarial.md)

## AD-10 reviews

- [F6 rubric](../review-f6-rubric.md)
- [F6 technology](../review-f6-technology.md)
- [F6 adversarial](../review-f6-adversarial.md)

## AD-11 reviews

- [F7 rubric](../review-f7-rubric.md)
- [F7 technology](../review-f7-technology.md)
- [F7 adversarial](../review-f7-adversarial.md)

## AD-12 reviews

- [F8 rubric](../review-f8-rubric.md)
- [F8 technology](../review-f8-technology.md)
- [F8 adversarial](../review-f8-adversarial.md)
