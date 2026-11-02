# Epic 1 shared-contract technology review

Date: 2026-11-02. Scope: actual working-tree AD-17/diff, shared-contracts-v1.md and unchanged v3.2.0 controller source at `/tmp/bootc-populator-v3.2.0-controller.go`. Planning review only; no runtime or platform support established.

Verdict: suitable for decomposition after the worker restart rule below is explicit. No library patch or converter feasibility claim is needed to finish refinement.

## Findings

1. **P1 — Disable implicit worker restarts.** The worker outcome/identity protocol (shared contracts, worker outcome section) binds an attempt to a fresh Pod UID, but neither it nor the inspected architecture/TDD sets `restartPolicy: Never`. Kubernetes defaults to `Always`; `OnFailure` also permits repeated conversion under one UID without a new charged attempt. A restart can rewrite output after the first termination. Require provider-created standalone worker Pods to use `restartPolicy: Never`, with no container-level override/restart rule enabling the conversion container to restart. Validate the accepted Pod spec during adoption and cover this in the worker fixture. The library's `MakePopulatePodSpec` does use Never, but the provider-callback path does not automatically construct the provider worker. [Kubernetes Pod lifecycle](https://kubernetes.io/docs/concepts/workloads/pods/pod-lifecycle/#restart-policy).

2. **P2 — Qualify the 2048-byte result allowance by Pod topology.** Kubernetes caps a container message at 4096 bytes and also divides a 12KiB budget across init and regular containers. The 2048-byte maximum is safe for up to six counted containers, not arbitrary injected sidecars/init containers. Require the admitted worker Pod to preserve at least 2048 bytes for the conversion result (for example at most six counted containers), or reduce the wire bound to the actual per-container allowance. Current small required payloads fit comfortably; the issue is the advertised maximum and upgrade/unknown optional fields. Existing truncated-result rejection is safe but converts avoidable transport truncation into intervention. [Kubernetes termination messages](https://kubernetes.io/docs/tasks/debug/debug-application/determine-reason-pod-failure/).

## Verified fit and implementation checks

- Metadata prefix and named suffixes satisfy qualified-key syntax. Lowercase UUID installation/request values and component values fit label limits; role prefix plus 40 hexadecimal hash characters is practical for object names. Namespace/name are correctly stored as annotations rather than potentially oversized label values. Preserve full-identity checks on hash matches. [Kubernetes labels](https://kubernetes.io/docs/concepts/overview/working-with-objects/labels/).
- Secret references use DNS-subdomain names rather than the narrower 63-character DNS-label rule. Schema minLength/required/type/name constraints plus controller parsing are implementable without a mandatory webhook. Test generated CRDs with the actual API server; generic prose is not proof of the generated schema. [Kubernetes Secrets](https://kubernetes.io/docs/concepts/configuration/secret/#restriction-names-data).
- `data["request.json"]` is a valid ConfigMap entry and UTF-8 JSON is appropriate. ConfigMaps have a 1MiB data limit. Add a serialized-record size bound and finite input lengths during schema implementation; retain current state, not an indefinitely appended event history. The current schema has no unbounded history array. [Kubernetes ConfigMaps](https://kubernetes.io/docs/concepts/configuration/configmap/).
- ConfigMap resourceVersion compare-and-swap is suitable; it does not alone serialize external create/delete operations. The explicit callback/observer serialization and ambiguous-create UID/spec checks remain mandatory.
- v3.2.0 creates the prime before provider callbacks and invokes PopulateFn only after prime volumeName is populated (source lines 746–810). Record/prime witness before provider work is compatible; it does not require intercepting library prime provisioning.
- v3.2.0 calls PopulateCompleteFn before PV rebinding (816–830 onward) and calls PopulateCleanupFn before deleting prime/removing finalizer (979–1010). Durable result before completion and independent observation of later library cleanup match this order. Missing datasource/storage prerequisites can prevent callbacks, consistent with AD-16's manual-recovery boundary.
- API/dataSourceRef identity, namespaced state, terminationMessagePolicy File, and fail-closed malformed/unknown outcomes introduce no impossible Kubernetes mechanism. Concrete generated schemas/fixtures, including inputObservation representation, remain implementation acceptance work.
- Version baselines remain to be verified by implementation and prototype execution. This review does not label a baseline latest, supported, or validated on OpenShift.

## Final targeted recheck

The updated worker contract closes findings 1 and 2: standalone Pod, `restartPolicy: Never`, no conversion-container restart override/restartable sidecars, and at most six init plus regular containers. These preserve one execution per attempt and the stated 2048-byte allocation. Implementers must validate the admitted/adopted Pod, including mutations.

The explicitly approved controller-only HMAC-SHA-256 comparison is technically implementable. A mounted immutable administrator Secret can supply a stable random key without granting the controller additional general Secret API reads. Kubernetes immutable Secrets prevent data edits, although deletion/recreation remains possible; the persisted key identifier plus HMAC key verifier detects accidental replacement for existing keyed observations. The contract correctly requires recovery instead of treating key replacement as credential correction. Deployment must arrange the volume mount and retention; no source credential or key bytes belong in the record. [Kubernetes immutable Secrets](https://kubernetes.io/docs/concepts/configuration/secret/#secret-immutable).

Length-prefixed/domain-separated bytes avoid concatenation ambiguity; content tokens ignore metadata-only edits while detecting supported auth-data/type changes. A high-entropy key makes the retained verifier/token usable for comparison without exposing the key. Anonymous mode does not need a token. No runtime or platform-support claim follows from this review.

**Minor wording correction required:** The initial key paragraph prohibits storing “these two keys” in records, while the later paragraph requires persisting keyId as fingerprintKeyId. Narrow the prohibition to secret key bytes; explicitly permit the public key identifier and verifier. With that clarification, technology/conformance review passes for refinement. Golden vectors and generated schema/API tests remain implementation acceptance work, not evidence already obtained.

## Final author disposition

Final author verification: only secret key bytes are prohibited from record/log storage; public keyId and verifier are explicitly permitted. Worker Never restart and termination capacity fixes retained. All reported findings addressed.
