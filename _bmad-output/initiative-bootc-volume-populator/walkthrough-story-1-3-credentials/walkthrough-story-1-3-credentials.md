# Story 1.3 — Authorize and freeze prototype image credentials

Review target: Story 1.3 implementation and its supporting chart, tests, and documentation. Review complete: the user accepted all eight blocks; no current block remains.

## 1. Intent — accepted

- [x] **Accepted by user.** Changed during review: no. The story states:

> Extend the tracer controller/chart and worker adapter prerequisites with explicit/default/anonymous credential selection, both supported Secret formats and enforceable authorization before inward copying. Extend story 1 namespace protection with credential authorization and unrelated-resource denials, freeze accepted digest/credential consumption, mount only request credentials read-only and give workers no API token. Implement the approved controller-only keyed content fingerprint, immutable retained key validation and key-loss recovery behavior; never fall back from invalid selected credentials. Include normal credential-copy cleanup and safe credential diagnostics. Supply private-image inputs to story 4 and correction observations to story 6.

This wording is from the [Story 1.3 description](../tickets/epic-prove-population-path/tickets/story-authorize-and-freeze-prototype-image-credentials.md). A later user-approved clarification allows the configured default Secret to remain mutable and directly mounted: each newly admitted PVC reads it afresh, and rotation before startup or during use is not rejected by a content-equality check. Explicit credentials still use an isolated request-owned copy.

## 2. Broad strokes — accepted

- [x] **Accepted by user.** Changed during review: no.
  1. [Credential preflight and selection](../../../internal/provider/credentials.go) chooses explicit, configured-default, or anonymous input and records the accepted identity.
  2. [Provider orchestration](../../../internal/provider/provider.go) freezes accepted inputs into request state and coordinates worker execution and cleanup.
  3. [Worker Pod construction](../../../internal/worker/pod.go) defines the credential mount and worker-facing boundary.
  4. [Controller startup](../../../cmd/controller/main.go) validates the retained fingerprint key and wires credential configuration.
  5. [Chart RBAC](../../../charts/bootc-volume-populator/templates/rbac.yaml) expresses the namespace permissions used by that flow.

## 3. Selection and named-Secret authorization — accepted

- [x] **Accepted by user.** Changed during review: no.

Credential choice is made during preflight. An explicit datasource reference takes precedence and is fetched by exact namespace and name, so the API server's administrator-managed named grant is the authorization check; a configured local default is used when no explicit reference exists, and absence of either selects anonymous access. A selected Secret that is missing, unauthorized, malformed, or registry-inapplicable fails without falling back to another identity. A transient API read failure leaves trusted request state unchanged for reconciliation; it is not persisted as a credential failure.

The accepted selection and credential identity are captured in the request record by [preflight](../../../internal/provider/credentials.go) and checked by [record validation](../../../internal/state/record.go). The supported Secret formats and registry-specific parsing live in [credential parsing](../../../internal/credentials/credentials.go). The authorization grant and namespace boundary are visible in the [chart RBAC rules](../../../charts/bootc-volume-populator/templates/rbac.yaml) and [fixture guide](../../../docs/kind-fixture.md).

## 4. Rotation and per-attempt inputs — accepted

- [x] **Accepted by user.** Changed during review: no.

Preflight resolves the source image to a digest and records the credential selection and source identity used for that accepted request. An explicit Secret is copied into a request-owned immutable Secret in the controller namespace; later source changes do not silently replace the accepted attempt's bytes. The mutable default is consumed through its configured direct mount, preserving the approved rotation behavior.

The accepted input fields and retry-independent attempt references are represented in [the state record](../../../internal/state/record.go); explicit-copy creation and recovery are handled in [provider credential handling](../../../internal/provider/credentials.go) and [resource recovery](../../../internal/provider/recovery.go). The worker consumes the digest and selected credential reference assembled in [Pod construction](../../../internal/worker/pod.go).

## 5. HMAC observations and key recovery — accepted

- [x] **Accepted by user.** Changed during review: no.

For selected credentials, the controller stores a keyed content-change token rather than credential bytes or a raw content hash. The token encoding includes the supported Secret type and credential data while excluding metadata, so metadata-only edits do not signal a content change. The controller validates the immutable retained key at startup and checks its identity against stored observations; key mismatch preserves trusted request state and requires recovery rather than resetting it.

The encoding and key checks are in [credential fingerprinting](../../../internal/credentials/credentials.go), and the persisted observation/key guard is in [input observations](../../../internal/state/observation.go). [Controller startup](../../../cmd/controller/main.go) verifies the named retained key before starting provider work. The [fixture guide](../../../docs/kind-fixture.md) describes retention and the administrator recovery boundary.

## 6. Worker isolation and owned-copy cleanup — accepted

- [x] **Accepted by user.** Changed during review: no.

Workers receive only the selected credential projection at a read-only mount. Explicit credentials point at the request-owned copy; defaults use the configured local Secret directly. The worker has no controller API token, and its projected data is limited to the one Docker configuration key required by the selected Secret format.

The exact Secret reference, key projection, and read-only mount are assembled in [worker Pod construction](../../../internal/worker/pod.go). Copy ownership is checked before use in [provider credential handling](../../../internal/provider/credentials.go), and [cleanup](../../../internal/provider/provider.go) deletes only the owned copy after validating its identity. The [worker service-account and Secret permissions](../../../charts/bootc-volume-populator/templates/rbac.yaml) establish the surrounding access boundary.

## 7. Verification mechanisms and boundaries — accepted

- [x] **Accepted by user.** Changed during review: no.

The implementation has distinct checks for credential parsing and fingerprint encoding, persisted-state validation, provider selection/copy lifecycle, and exact worker mount shape. The real-controller credential matrix exercises authorization and runtime behavior, while API and chart checks cover their respective interfaces. These mechanisms demonstrate the fixture tracer contract; they do not establish production registry compatibility or real private-image conversion.

Entry points for those mechanisms include [credential unit tests](../../../internal/credentials/credentials_test.go), [provider credential tests](../../../internal/provider/credentials_test.go), [worker mount tests](../../../internal/worker/pod_test.go), and the [credential integration matrix](../../../test/integration/credentials.sh). This block describes where the checks live, not their outcomes.

## 8. Periphery — accepted

- [x] **Accepted by user.** Changed during review: no.

- [Fixture guide](../../../docs/kind-fixture.md) documents administrator grants, retained-key handling, rotation behavior, and fixture limits.
- [Chart values](../../../charts/bootc-volume-populator/values.yaml) expose the selected local default and retained key name.
- [Values schema](../../../charts/bootc-volume-populator/values.schema.json) validates the chart configuration shape.
- [Makefile](../../../Makefile) registers the credential integration check with the repository verification targets.
