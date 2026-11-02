# PRD Quality Review — Bootc Volume Populator

## Overall verdict

The PRD gives a coherent product thesis: remove out-of-band conversion by making Bootc-to-PVC population a Kubernetes-native flow, with least privilege as a release gate. It is a useful product draft, but it is not ready to drive implementation planning until the converter feasibility gate and source API contract are made concrete; several FRs also leave retry, compatibility, and privilege behavior open.

## Decision-readiness — adequate

The document states the key product outcome, v1 OpenShift Virtualization 4.22 target, Kubernetes volume populator framework, Helm install, and least-privilege constraint. It honestly records that the converter path has not been proven and marks it as blocking architecture and implementation planning (§9.1), which is better than presenting one of the tools as selected. However, the PRD does not yet define the pass criteria for the prototype or the exact evidence that releases this block.

### Findings
- **[high]** Make the conversion gate executable (§§1, 4.3 FR-7, 9.1) — The core converter choice remains unresolved and the addendum says public documentation does not prove any option meets the least-privilege pod requirement. “Passes a prototype” has no stated acceptance criteria for output format, PVC write path, OpenShift Virtualization boot success, or allowed pod privileges. *Fix:* Define those prototype acceptance criteria and keep downstream architecture/epic work gated on them.

## Substance over theater — adequate

The user jobs, non-goals, and features are grounded in the actual workflow: image reference, PVC population, VM consumption, and diagnosing failure. The least-privilege constraint is product-specific rather than generic boilerplate. The performance NFR correctly avoids inventing targets before measurements. Some secondary success metrics still name “share” without defining a target or measurement method, so they are not yet operational measures.

### Findings
- **[medium]** Make secondary pilot metrics measurable (§8, SM-3 and SM-4) — “Share of failed pilot requests” and “Share of supported pilot clusters” lack targets, denominators, or collection methods. The absence of an adoption baseline is clearly disclosed, but these quality measures can still be defined as testable acceptance checks or have a target assigned. *Fix:* State how the pilot will determine the numerator and denominator, or recast them as acceptance criteria with explicit pass conditions.

## Strategic coherence — strong

The thesis in §1 directly addresses the user's stated gap: today the image-to-VM path requires conversion outside Kubernetes. The features support one coherent flow rather than a broad virtualization platform: source request, bootable PVC, status/recovery, security, and Helm installation. SM-1 and SM-2 validate that outcome, and the counter-metrics protect against satisfying them by relaxing security or hiding partial failures.

### Findings

None.

## Done-ness clarity — thin

Each FR has consequences, and many are integration-testable (for example, secret values must not enter status/events/logs and failed population must not be marked ready). Several high-impact consequences still leave different behaviors equally acceptable. FR-6 permits either resuming/retrying or reporting a failure; FR-10 does not define retryable classes or limits; FR-7 leaves the acceptable privilege profile to a future prototype. The target disk format and supported image matrix also remain open, so “supported image” is not yet a testable fixture set.

### Findings
- **[high]** Bound least-privilege behavior and exceptions (§4.3 FR-7) — The clause allowing privileged execution or host namespace/path access after a “documented security review” weakens the stated release gate and gives no acceptance threshold for the requested least-privilege profile. *Fix:* State the non-negotiable boundary or require a named approval authority and explicit exception criteria; identify the privileges the prototype must test.
- **[medium]** Specify recovery outcomes (§4.2 FR-6; §4.4 FR-10) — FR-6 accepts multiple alternatives (“safely resumes/retries or reports a recoverable/terminal state”), while FR-10 leaves transient failure classification and retry policy undefined. *Fix:* Define minimum state transitions and observable retry behavior, leaving implementation mechanics to architecture.

## Scope honesty — strong

The PRD names VM creation, OpenShift Virtualization installation, non-Bootc conversion, and external publishing as non-goals. The open questions carry owner roles and revisit conditions, and the conversion feasibility item is explicitly marked as a blocker. The raw/QCOW2 ambiguity and credentials are surfaced as assumptions rather than silently chosen. The internal evaluation horizon remains open without being turned into a false product requirement.

### Findings

None.

## Downstream usability — adequate

The PRD has a glossary, globally numbered FRs, numbered success metrics, and useful references to the addendum. The internal technical product reasonably uses a capability spec and JTBDs without invented user journeys. Downstream architecture still lacks the concrete source resource schema and API version; §9.5 correctly identifies this as an open contract question, so the current PRD should not be treated as sufficient input for epics.

### Findings
- **[high]** Resolve the source resource contract before epic decomposition (§4.1, FR-3, §9.5) — Requiring the Kubernetes Volume Populators and Data Sources framework is clear, but the PRD does not define which source object carries the image and credential references or how it binds to a PVC. The document itself says this must be settled before downstream epics are decomposed. *Fix:* Keep epic creation gated until the source resource schema, API version, and supported reference flow are documented.

## Shape fit — strong

This is an internal Kubernetes capability with an administrator as the primary operator, so the capability-oriented shape fits better than a user-journey-heavy consumer format. The three JTBDs cover the administrator, image builder, and cluster security concern without multiplying personas. The compact non-goal and NFR sections address the relevant concerns without adding irrelevant enterprise or consumer sections.

### Findings

None.

## Mechanical notes

- FR IDs are contiguous from FR-1 through FR-12; SM-1 through SM-4 and SM-C1 through SM-C2 are unique. References resolve.
- Assumptions are indexed. The private-registry Secret assumption appears in both the 4.1 description and FR-2 but is listed once under FR-2; consider noting both locations for a strict roundtrip.
- No UJs are present, which is appropriate for this internal technical capability spec.
- The OpenShift Virtualization 4.22 target is explicit; the underlying OpenShift Container Platform version remains a tracked open question.
- The addendum is appropriate for the requested Go/Kubebuilder constraints and detailed converter comparison.
