# Walkthrough: Story 1.1 — Deploy the kind fixture tracer

Target: uncommitted Story 1.1 implementation relative to `7ae42d1426d8bdb52f9481f2617d61c055057077`.

Review status: walkthrough complete. Blocks 1–8 are accepted; no current block. The user selected “commit everything”; the parent agent is preparing that action. The reviewed implementation/configuration/test files were verified byte-for-byte against the final successful tested snapshot; walkthrough and record-only additions do not require rerunning product tests.

## 1. Intent — [x] Accepted

> Create the pinned Go/Kubebuilder and unchanged lib-volume-populator baseline, generated two-field BootcImage API, minimal Helm chart and deterministic separate fixture worker. Own initial kind/storage setup, stable installation identity and administrator-provided retained fingerprint-key provisioning (human setup). Bound this tracer to one fixed anonymous image fixture, one known kind storage configuration and one attempt (explicit demo retryLimit=0); other paths fail closed. Establish exclusive controller-namespace access and deny tenant workload/record mutation before trusting records, witnesses or outcomes. Implement the shared v1 record/result/ownership contracts needed for that successful request, registry digest preflight, scratch/prime isolation, trusted verified fixture output, library handoff, expected PV/claim-UID binding and success cleanup. The demo shows a user-namespace source/PVC populated by controller-namespace resources; all output is explicitly simulated. Reject unsupported paths safely. Establish reproducible formatting, vet/lint, generation, build, unit, kind and Helm lint/render checks and only the protocol fixtures required by this path and its negative completion checks. Story 3 owns credential/content-fingerprint matrices, story 5 storage variations, story 6 retry/recovery transitions, story 8 full diagnostic vocabulary and story 9 full chart configuration/lifecycle matrices; the closing suite consolidates their protocol coverage. No unsupported path is reported as supported.

Source: [story description](../tickets/epic-prove-population-path/tickets/story-deploy-the-kind-fixture-tracer.md#description).

## 2. Broad strokes — [x] Accepted

Four entry points trace the request end to end:

- [controller main](../../../cmd/controller/main.go#L68) starts leader election and the real lib-volume-populator controller.
- [provider callbacks](../../../internal/provider/provider.go#L47) supply Populate, Complete, and Cleanup; the library continues to own prime provisioning and PV handoff.
- [fixture output](../../../internal/fixture/output.go#L19) writes the explicitly simulated bytes, syncs and closes the file, then reopens and verifies it.
- [integration runner](../../../test/integration/run.sh#L1) drives the real cluster handoff and an independent readback after the writer is removed.

## 3. API and preflight — [x] Accepted

BootcImage has two spec fields: required `image` and optional name-only `pullSecretRef`; the tracer rejects credential references. Image syntax must include an explicit registry and tag or digest, and the resolver accepts only the exact configured fixture. Admission requires the source namespace to match the claim and a source UID, plus the configured storage class, Filesystem mode, exactly ReadWriteOnce, and exactly 1Gi. The resolver fetches the manifest with a 15-second timeout, no redirects, and a 1MiB bound, then freezes its SHA-256 digest before scratch or worker creation. Reservation happens first, so failed preflight consumes the sole attempt. See [API type](../../../api/v1alpha1/bootcimage_types.go#L21), [source validation and resolver](../../../internal/source/reference.go#L24), [manifest request and bounds](../../../internal/source/reference.go#L88), [Populate admission and reservation](../../../internal/provider/provider.go#L52), and [storage policy](../../../internal/provider/provider.go#L184).

## 4. Trusted state and one attempt — [x] Accepted

The protected controller-namespace ConfigMap stores `request.json`, binding installation and original PVC UID to the prime, frozen input digest, worker and scratch identities, result, and cleanup obligations. Before reservation, the prime carries the ConfigMap UID witness. A witness without its record, or any mismatched identity, requires recovery and cannot start a fresh budget. The tracer reserves and saves its sole attempt and frozen invocation before creating scratch or worker resources. Updates use resourceVersion, and Save rejects stale or changed frozen identities, input, invocation, or result, as well as backward success transitions. This is the one-attempt tracer path; full retry and recovery behavior is deferred to later stories. See [state store and witness](../../../internal/state/store.go#L21), [admission](../../../internal/state/store.go#L34), [conflict-checked Save](../../../internal/state/store.go#L86), [single-attempt reservation](../../../internal/state/record.go#L150), and [provider sequence](../../../internal/provider/provider.go#L52).

## 5. Worker isolation and simulated bytes — [x] Accepted

The worker uses its dedicated service account, disables API token mounting and restarts, and runs as UID/GID 65532 with nonroot enforcement, runtime-default seccomp, a read-only root filesystem, all capabilities dropped, and privilege escalation disabled. It mounts only the prime at `/output` and separate scratch at `/scratch`. The frozen digest is passed as an argument, but no source layers are consumed: the worker writes a deterministic literal repeated 256 times. Output creation is exclusive, so an existing file is not overwritten. It syncs and closes the file, reopens it, and verifies length and SHA-256; then it writes a schema-version-1 outcome to the termination log, exiting zero only on success. See [worker pod](../../../internal/worker/pod.go#L25), [fixture writer and verifier](../../../internal/fixture/output.go#L19), and [fixture worker outcome](../../../cmd/fixture-worker/main.go#L29).

## 6. Completion, handoff, and cleanup — [x] Accepted

Complete checks the recorded worker UID and frozen invocation/security, waits for terminal Pod phase, and requires a valid success outcome, exit code zero, and Succeeded phase. It verifies the prime UID and ConfigMap witness plus the PV claimRef to that prime, then persists verified result evidence including the expected PV UID before returning true to the unchanged library handoff. The observer reports success only after the original PVC UID is Bound to that PV; transient API read errors wait for another observation. Cleanup deletes the identity-checked worker with UID/resourceVersion preconditions, waits until it is gone before deleting scratch, and retains the result and populated output. The library owns prime and finalizer cleanup; errors keep cleanup obligations pending. See [completion](../../../internal/provider/provider.go#L233), [binding observer](../../../internal/provider/observer.go#L27), and [provider cleanup](../../../internal/provider/provider.go#L405).

## 7. Integration and Helm evidence — [x] Accepted

The integration runner creates a fresh request and exercises the real controller, worker, and CSI path. It checks PV claim UID binding and verifies bytes with an independent reader after worker deletion; it also checks tenant mutation denials and forged status repair for successful and failed requests. The Helm lifecycle flow upgrades, uninstalls while retaining the key, state, and output, tampers with phase while uninstalled, then reinstalls and checks success restoration from the same record with one attempt and no worker before rereading the bytes. See [integration runner](../../../test/integration/run.sh), [Helm lifecycle](../../../test/helm/lifecycle.sh), and [story evidence](../tickets/epic-prove-population-path/tickets/story-deploy-the-kind-fixture-tracer-evidence.md).

## 8. Periphery: docs and build — [x] Accepted

- [Makefile](../../../Makefile) defines formatting, vet/lint, generated consistency, build, race-enabled unit, API, kind integration, and Helm targets.
- [Tool pins](../../../hack/tools.sh) select Go 1.27.3, controller-gen 0.20.0, and goimports 0.40.0.
- [CI workflow](../../../.github/workflows/ci.yml) runs local Go, generation, and test gates; it does not run Helm rendering or cluster deployment.
- [Helm chart](../../../charts/bootc-volume-populator) contains the values schema, values, RBAC/templates, and packaged generated CRD.
- [Kind fixture guide](../../../docs/kind-fixture.md) documents setup commands, security constraints, simulation limits, and retention.
- [README](../../../README.md) states the product scope and implementation boundaries.
