# F5 technology review

Date: 2026-11-01

Scope: AD-9 and the technical design, checked against the previously pinned lib-volume-populator v3.2.0 controller source at `/tmp/architecture-lib-controller.go`. No dependency version changes.

Verdict: PASS for the F5 decision. The events/annotations decision fits the upstream provider-function integration. The initial post-handoff observation clarification is resolved: both AD-9 and the technical design now explicitly assign it to a controller-side PVC/PV observer and retain current-attempt results across library cleanup until final state is recorded.

- The library supplies the original PVC and an event recorder to provider callbacks. Its own warnings and lifecycle events target the original PVC. Controller-owned original-PVC annotations are application work; the updated documents correctly avoid claiming the library supplies them.
- The library emits `PopulateOperationFinished` after the provider completion callback succeeds but before PV reassignment. This event is artifact completion, not consumer readiness. AD-9 correctly requires verified current-attempt output plus the expected PV bound to the original PVC UID.
- Population and completion callbacks execute only while the original PVC has no `spec.volumeName`. The library subsequently observes prime `Lost`, emits `PopulatorFinished`, and calls cleanup. A controller-side observer must continue reconciling original PVC/PV binding and retained result records after population callbacks stop. This is compatible with the design and requires no Forklift-specific progress extensions.
- Annotations as observable state, conflict-aware metadata patches, Kubernetes ownership of PVC binding status, and rejection of annotations as trusted completion proof are all appropriate. The exact bounded key/reason contract remains an explicit implementation prerequisite.

Evidence: pinned controller source, provider parameters and callbacks around lines 730-840; PV claimRef reassignment and prime-Lost/cleanup handling around lines 920-1010.
