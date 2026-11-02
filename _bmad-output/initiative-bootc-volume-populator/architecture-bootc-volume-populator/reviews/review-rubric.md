> **Historical review — disposition updated 2026-11-01:** The user has adopted controller-namespace primes/workers, direct default-Secret mounting, and temporary inward copies of explicit user Secrets with success/failure cleanup. Earlier claims about required user-namespace primes or outward default-Secret copies below describe the superseded design. F1 is resolved at design level; authorization, converter feasibility and other contracts remain gated. See the [updated validation report](validation-2026-11-01/validation-report.md) and current AD-2/AD-4/AD-7.

# Architecture completeness review — rubric walker

Date: 2026-11-01. Intent: validation only; no spine edits.

**Verdict: not complete as an implementation-ready initiative spine.** It is a coherent, explicitly provisional architecture direction suitable for targeted feasibility work. Every initiative requirement and constraint is mentioned or routed, but the Deferred section retains decisions that independently built epics must share. The existing `status: draft` accurately reflects this.

## Scope and evidence

Read the initiative ticket in full, the architecture spine, its existing working memlog, and the skill reviewer gate. Source locations below are line numbers in `architecture-bootc-volume-populator.md`. No Go application/module was found in the scoped repository scan, so this is greenfield rather than a brownfield conformance review. This review does not claim to have run a cluster prototype or independently refreshed upstream versions; the parent validation must combine the technology verification and deterministic lint results with this semantic assessment.

## High findings

### H1 — Two explicit feasibility gates remain open

**Evidence:** AD-2 line 37, AD-6 line 61, Deferred lines 159 and 161; the ticket expressly says conversion feasibility blocks architecture and implementation planning.

The selected converter has not proved raw PVC output and VM boot under the allowed OpenShift runtime profile. Separately, the selected library has not proved the required per-request PVC-prime namespace topology. Either outcome can reopen the engine or integration boundary. These are not missing implementation polish: they can invalidate independently planned controller, worker, security, and Helm components.

**Disposition: discuss and retain explicit blockers.** Run bounded target-cluster experiments with recorded commands/results, security profile, image/storage inputs, raw artifact persistence and VM boot, plus prime/worker namespace evidence. Do not call the architecture complete or authorize ordinary implementation on the basis of a structural lint pass. The document correctly identifies these blockers; validation does not imply they have failed.

### H2 — Request, output, and completion interfaces remain divergent

**Evidence:** AD-3 line 43, AD-6 line 61, Deferred line 160.

A worker and provider can comply with the text while choosing incompatible raw-file/block interfaces or completion evidence. Request UID is fixed, but mutable-tag resolution and source spec changes across attempts are not. A retry could therefore build a different image while retaining one request identity. Idempotency is required without a shared rule for attempt identity, stale completion rejection, and publication of durable verified output.

**Disposition: discuss before worker stories or parallel implementation.** Bind an immutable request snapshot, supported output interface, completion evidence and its request/attempt association, plus restart/retry publication rules. Keep exact CLI arguments behind the worker boundary once that boundary is fixed.

### H3 — The authorization and namespace contract is not implementable consistently yet

**Evidence:** AD-4 line 49, AD-7 line 67, authorization convention line 94, Deferred lines 161–163.

The worker resides with the PVC, while explicit Secrets reside with the datasource. The spine does not explicitly require datasource and PVC namespaces to match; its generic allowance for cross-namespace grants leaves a path in which the worker cannot directly mount the named Secret. It also requires per-request authorization but does not define which users/namespaces may invoke the controller's default credential. Merely omitting the field cannot establish that authorization. Copying a full default Secret into a tenant namespace is an adopted direction but still needs an explicit trust model and scope; short lifetime alone is not proof of isolation.

**Disposition: discuss before security review or API decomposition.** Fix the PVC–source namespace relation, authorized use policy for explicit/default credentials, tenant trust assumptions, and feasible controller permission/admission boundaries. Keep negative tests tied to those actual grants. Do not silently change the user's adopted Secret-copy direction; assess and resolve its security implications.

### H4 — Shared source versus request status ownership is still open

**Evidence:** AD-3 line 43; AD-7 line 67; Deferred line 162.

The request key is a PVC UID, but source resource identity is distinct and more than one PVC can reference a source unless forbidden. The status owner and schema remain deferred. A single source-level success/failure field would conflate concurrent requests, while separate provider/worker writers could overwrite each other. Kind/group/version also remain unresolved even though CRD, chart, controller and consumer manifests need one shared API contract.

**Disposition: discuss before downstream epic decomposition, as already required by the spine.** Choose resource identity, source reuse/mutation semantics, where per-PVC progress lives, and one owner for each status surface. Exact message wording may be implementation detail, but state/reason classification shared across components must be fixed.

## Medium and low findings

- **M1 — Operational lifecycle is represented but under-bound (lines 55, 95, 166).** Helm ownership and PVC preservation are clear. In-flight upgrade/uninstall behavior, worker version compatibility and cleanup authority are not decided or explicitly named as open. Two chart/controller implementations could disagree on whether to drain, stop, orphan or resume existing work and temporary Secrets. Discuss these cross-component lifecycle invariants before chart/controller decomposition. Metrics names and pilot ownership can remain deferred.
- **M2 — R5/R12 diagnostics are only partly explicit (lines 43, 55, 165).** Storage errors are distinguished generally, but a requirement to diagnose undersized/incompatible PVCs and unsupported image/architecture/storage combinations should be explicitly connected to preflight or conversion-result classification. Supported matrix values can wait for measurements; the validation owner and diagnostic boundary should not.
- **L1 — Stale deferral wording contradicts adopted credential details (lines 67, 94, 163).** AD-7 already fixes the Secret name field and accepted types, while Deferred asks to confirm them and the convention calls same-namespace resolution an assumption. Autofix the stale wording without silently expanding cross-namespace support.
- **L2 — Traceability map omits newer governing decisions (lines 149–150).** Add AD-7 to R1/R2/R3 mapping. C6 is covered only in Deferred and C8 mostly by the Stack plus implementation gate; making those links explicit improves auditability without adding new design scope.

## Requirement coverage

“Covered” below means a binding architectural rule exists, not that runtime acceptance passed. “Partial/gated” means the topic is present but a prerequisite or cross-unit decision remains unresolved.

| ID | Assessment | Evidence and remaining work |
| --- | --- | --- |
| R1 | Partial/gated | AD-7 defines registry-qualified tag/digest input; AD-3 terminal invalid-reference errors. Mutable tags and schema/API validation still open (H2/H4). |
| R2 | Partial/gated | AD-4/7 fix supported Secret forms, precedence and safe diagnostics. Authorization and namespace/default handoff need closure (H3). |
| R3 | Partial/gated | AD-1/7 select provider integration and dataSourceRef; AD-3 distinguishes storage errors. Prime topology and concrete API remain open (H1/H4). |
| R4 | Partial/gated | AD-3/5/6 bind raw output and VM boundary. Bootability, architecture/boot matrix and runtime feasibility await prototype; unsupported-condition mapping needs explicit ownership (H1/M2). |
| R5 | Partial/gated | AD-3 requires durable full artifact and protects completed output. Output interface, handoff evidence and undersized/incompatible PVC handling remain open (H2/M2). |
| R6 | Partial/gated | AD-3 binds restart safety and forbids partial readiness. Attempt/snapshot and completion evidence need shared rules (H2). |
| R7 | Partial/gated | AD-4 bans forbidden privileges and requires individual justification. Documented executable profile and target prototype have not been supplied (H1). |
| R8 | Partial/gated | AD-2/4 isolate request workers and require negative authorization checks. Credential/default permissions and namespace contract are unresolved (H3). |
| R9 | Partial/gated | AD-3 and conventions fix four states, stages, retryability and redaction. Status ownership and multi-request representation are open (H4). |
| R10 | Partial/gated | AD-3 classifies transient versus terminal failures and requires safe retry. Retry identity and stale output exclusion are unbound (H2). |
| R11 | Partial/gated | AD-5 and conventions bind Helm install/upgrade/uninstall and output retention. Configuration and checks are deferred; in-flight lifecycle needs an explicit invariant (M1). |
| R12 | Partial/gated | AD-5 and Deferred require empirical support matrices. Matrix values may appropriately await prototype, but unsupported diagnostics and validation responsibility need binding (M2). |

## Constraint coverage

| ID | Assessment | Evidence and remaining work |
| --- | --- | --- |
| C1 | Covered, evidence pending | AD-5 fixes OCP/Virtualization 4.22 and tested z-stream documentation. |
| C2 | Covered | AD-3/6 raw-only output. |
| C3 | Covered as a prohibition, feasibility pending | AD-4 forbids privileged/host access and gates added permissions individually; prototype must prove compliance. |
| C4 | Covered | AD-4 bans secret leakage including artifacts unless approved; AD-7 does not embed credentials in source objects. |
| C5 | Explicitly deferred, evidence pending | AD-5 and storage/resources Deferred require target-cluster matrix. Choose worker output mode/interface before worker implementation. |
| C6 | Explicitly deferred, acceptable | Storage/resources Deferred requires duration, CPU/memory and temporary-storage measurements; it invents no response-time target. |
| C7 | Covered | AD-5 spells out VM, platform-install, non-bootc and external-publication exclusions. |
| C8 | Covered direction, enforcement deferred | Stack and seed choose Go/Kubebuilder; implementation gates assign generation/lint/dependency/review enforcement to planning, matching the constraint's timing. |

## Good-spine checklist

| Rubric | Result |
| --- | --- |
| Fixes all real divergence points for independently built epics | Not yet: H2–H4 and M1 are shared contracts, not local implementation detail. |
| Each Rule enforceable and prevents its claimed divergence | Mixed: AD-1/2/5/6/7 strongly select boundaries/directions; AD-3/4 express important outcomes whose completion/authorization mechanisms still need contracts. |
| Nothing deferred allows independent units to diverge | Fail for implementation readiness: worker interface, status, API identity, namespace/credential scope and lifecycle do. Their explicit gates make the draft honest, not final. |
| Named technologies verified-current | Not independently assessed in this lens. Existing workspace memlog records 2026-10-27 checks; parent must refresh primary evidence. Pinning is separate from proving platform fit. |
| Ratifies brownfield reality | Not applicable: scoped scan finds no product implementation. |
| Every ticket requirement covered | All R1–R12 and C1–C8 addressed, but many partially/gated; none silently absent. |
| Parent invariants preserved | No inherited parent spine; initiative hard exclusions and least-privilege bans preserved. |
| Every structural dimension accounted for | Broadly yes: topology, data, credentials, state, output, deployment, storage, resource and compatibility envelope. In-flight lifecycle remains insufficiently explicit. |

## Deferrals: acceptable timing versus completeness blockers

**Block complete architecture/implementation planning:** converter and prime-topology proofs; worker output/completion/retry contract; source API and per-request status ownership; namespace and default-credential authorization contract. These are explicitly or necessarily upstream of independently built epics.

**May remain deferred with a clear revisit point:** measured z-stream/guest/storage/resource matrix values until representative prototype results; precise CLI arguments and internal file layout after an output interface is fixed; metrics/alerts specifics and pilot scheduling until operational planning; Go/Kubebuilder enforcement details until implementation planning. Filesystem-versus-block support cannot wait beyond worker contract design merely because other matrix measurements can.

**Recommended next action:** retain draft, resolve the shared contracts in a focused architecture Update, and run the two feasibility experiments. Re-run the reviewer gate with evidence. This report does not change adopted decisions or mark a prototype as passed.
