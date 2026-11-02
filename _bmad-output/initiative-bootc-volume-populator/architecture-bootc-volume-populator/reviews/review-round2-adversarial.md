# Round 2 adversarial architecture review

Scope: AD-1–AD-12 and technical design, current 2026-11-01 files. Document-contract review only, not runtime validation. Accepted uninstall retention, interrupted handoff risk, per-attempt tag resolution, F3 prototype gate and F9 implementation compatibility work are not defects.

## Findings

### A1 — High: authorization has no selected principal/policy (known open security gate)

References: technical design lines 64–66, 189, 223; spine AD-4/AD-12 and Deferred lines 204–206.

The rules require authorized explicit reads and default eligibility but do not choose whose authority makes a reference valid. A controller implementer can treat every same-namespace reference as authorized; a security implementer can expect per-requester Secret access or administrator grants. Both fit the current prose. Controller RBAC alone establishes controller permissions, not tenant entitlement to credentials/private output. Registry preflight additionally runs with controller network access; target endpoint eligibility remains implicit.

Close before credential implementation: select namespace-trust/administrator grant/requester authorization semantics, identify how that principal or grant is obtained durably, choose default repository/request eligibility and registry endpoint policy, and test denied Secret/default/endpoint cases. This is not a request to reverse controller-namespace placement.

### A2 — Medium: source correction/replacement and terminal recovery semantics remain undecided (known open contract)

References: technical design lines 71, 115, 123, 225; spine Deferred lines 203, 205.

One reconciler can reread a corrected BootcImage/Secret and retry a terminally failed PVC; another can require a new PVC. A retry implementation can follow a newly recreated same-name BootcImage, whereas another rejects the UID change. Per-attempt digest freezing does not settle either behavior. This affects API, retry and credential components together.

Close before worker/API stories: specify accepted source UID/spec reference, what may change between attempts (including Secret rotation), and an explicit action that reopens terminal failure or requires recreation. Retain intended per-attempt tag resolution.

### A3 — Medium: current-attempt/result authority still lacks a shared storage contract (known open contract)

References: technical design lines 111, 119, 129–133, 225; spine AD-8/AD-9.

The rules correctly reject PVC annotations as trustworthy completion evidence and permit either retaining the successful pod or persisting an equivalent result. Independent cleanup and final-binding observers can choose different permitted alternatives: cleanup deletes the pod assuming a durable record; binding observer expects the retained pod. The invariant flags the obligation but the selected owner/storage sequence remains open.

Close before splitting worker/recovery stories: select one authoritative record and its writer, persist or retain request/source/digest/attempt/expected-PV identity before cleanup, specify cleanup ordering and crash recovery. A retained pod is sufficient if every component adopts that contract; no new request CR is inherently required.

### A4 — Medium: structured failure results need a compatibility fallback across controller upgrades

References: technical design lines 175–177, 200; spine AD-11/AD-12.

AD-11 commits to adopting old workers; AD-12 adds structured failure categories while deferring encoding/codes. A newer controller may not recognize an older/missing result (OOM, eviction, process crash); neither blanket terminal nor automatic retry behavior is selected. Success still works through pod status, but reliable retry classification now requires a shared failure protocol.

Close in worker protocol planning: define compatible category semantics/versioning, retain interpretation across supported upgrades, and specify safe handling of unknown/missing/malformed outcomes without log parsing or credential disclosure. Exact encoding is properly an implementation detail once this fallback invariant is fixed.

### A5 — Medium: terminal failure cleanup does not allocate ownership for output prime/PV/finalizer resolution

References: technical design lines 68, 104–109, 202; spine AD-1, AD-3, AD-12.

The design explicitly states population errors bypass normal-success cleanup and gives the provider independent Secret cleanup plus scratch abandonment cleanup. It leaves the failed output prime and original-PVC finalizer under the broad library ownership rule without specifying how terminal abandonment reaches that lifecycle. One provider can retain failed primes indefinitely awaiting library cleanup, while a cleanup reconciler can delete the prime/PV before handoff state is reconciled. Uninstall retention does not settle this case because the controller is running.

Close: verify the pinned library failure/deletion path and state who triggers prime/PV/finalizer cleanup for terminal failure/cancellation, distinguishing a retryable partial volume, an abandoned incomplete volume and a PV already in handoff. Do not independently mutate library-owned resources without an agreed integration path. If the library already covers these cases, cite that behavior and add failure/deletion acceptance tests rather than a second controller.

### A6 — Medium: no admission/budget policy for shared controller-namespace workloads

References: technical design lines 137–141, 191–202, 226; spine AD-2/AD-12 and Deferred line 208.

Each user request creates output storage, scratch storage and a worker in one shared namespace. Individual capacity validation and per-request isolation do not define shared concurrency/resource admission. One implementation can launch every valid request while another expects an installation-wide queue or per-tenant budget. A tenant can monopolize the shared namespace/storage even if each individual request satisfies its output size check.

Close before production sizing: decide where admission is enforced (operator limits/queue, platform policy, or an explicitly accepted trusted-tenant model), how scratch and output are charged, and how resource-pressure delays appear on original PVCs. Numeric limits can remain prototype-derived. Also document preflight ordering: the prime already exists before provider capacity/credential checks, so provider admission alone may not prevent prime allocation.

## Disposition

No reason found to reopen adopted namespace placement, soft ownership, tag retries, original-PVC feedback, two-volume separation, or accepted uninstall risk. A1–A3 are explicit remaining gates, not newly discovered contradictions. A4–A6 sharpen missing seams. Exact annotation names, sizing numbers, raw path support, CLI privileges and version compatibility should remain their stated implementation/prototype gates.
