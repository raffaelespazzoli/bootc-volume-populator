# Recovery technology and source-verification review

Date: 2026-11-02
Scope: AD-14–AD-16 and their technical-design counterparts; R2-4 ownership boundary; unchanged lib-volume-populator v3.2.0.
Verdict: **PASS for architecture direction, with implementation gates retained.** No blocking technology-fit defect found in the adopted recovery decisions. This is a document and static-source review, not runtime validation or implementation readiness.

## Evidence and checks

The architecture spine and technical design consistently select controller-owned request ConfigMaps, bounded versioned worker outcomes, and provider cleanup that leaves library-managed storage and finalizers under library ownership. The user's accepted trade-off is retained failed primes/finalizers and operator intervention where the unmodified library cannot reach cleanup. This review does not reopen that trade-off or recommend a library patch.

### AD-14: durable request record

ConfigMap is a reasonable substrate for the small, non-secret, controller-owned record described here. Kubernetes documents a 1 MiB data limit and explicitly does not provide secrecy through ConfigMaps; the design excludes credential material and restricts access. The implementation must bound record growth and avoid an unbounded attempt/event history. This is an implementation constraint, not evidence that a new database or custom resource is needed. [Kubernetes ConfigMaps](https://kubernetes.io/docs/concepts/configuration/configmap/)

The proposed resource-version conflict handling matches Kubernetes optimistic concurrency: stale conditional updates fail, requiring reread and transition reevaluation. This supports record transitions; it does not create an atomic transaction spanning ConfigMap and Pod creation. AD-14 addresses that gap with durable reservation before creation, discovery after ambiguous create responses, and binding the actual worker UID before accepting results. The exact deterministic resource identity, transition schema and conflict tests remain required before independent implementation. [Kubernetes API updates](https://kubernetes.io/docs/reference/using-api/api-concepts/#updates-to-existing-resources)

Request-lifetime retention covers preflight failures, terminated workers, handoff and successful requests that must never reopen. Missing or inconsistent state fails conservatively rather than resetting retry budget or inferring success from user annotations. Retention across uninstall is architectural intent dependent on the eventual chart and ownership implementation; no tested retention guarantee is claimed.

### AD-15: termination-message result

Kubernetes exposes a termination message on successful and failed container termination. Messages are truncated above 4096 bytes per container, with a 12 KiB total Pod allowance divided across containers. Therefore the shared schema must define a byte limit that fits the actual Pod container count, and malformed/truncated outcomes must exercise the stated conservative fallback. Explicit `terminationMessagePolicy: File` is the appropriate implementation choice for the adopted prohibition on logs as an outcome protocol; `FallbackToLogsOnError` can otherwise substitute log output. [Kubernetes termination messages](https://kubernetes.io/docs/tasks/debug/debug-application/determine-reason-pod-failure/#customizing-the-termination-message)

The design does not treat the message alone as proof: worker UID/current attempt, supported schema, successful exit and persistent-output verification are required. Missing or unknown outcomes do not establish success. Accepted results are persisted before worker deletion. Upgrade decoder compatibility and bounded safe categories remain explicit shared-contract gates. These provisions fit the mechanism without asserting that termination messages survive Pod deletion independently of the controller record.

### AD-16 / R2-4: unmodified-library boundary

Inspected `/tmp/bootc-populator-v3.2.0-controller.go`, supplied from the pinned upstream [v3.2.0 controller source](https://github.com/kubernetes-csi/lib-volume-populator/blob/v3.2.0/populator-machinery/controller.go). Source-level observations:

| Source region | Observed behavior | Consequence for the design |
| --- | --- | --- |
| `syncPvc`, lines 606–710 | Working-namespace originals are ignored; original PVC, datasource and storage/selected-node prerequisites are processed before deletion handling. | Missing inputs can prevent cleanup even after deletion is requested. The design correctly avoids promising deletion always reaches cleanup. |
| Lines 720–746 | Prime lookup and provider parameters precede the original deletion branch. | Deletion can bypass population only after earlier prerequisites succeed. |
| Lines 809–830 | Provider start errors, completion errors and incomplete results return before cleanup. | A failed or terminal attempt does not itself trigger `PopulateCleanupFn`; independent provider cleanup is necessary. |
| Lines 930–973 | PV claim-reference handoff precedes waiting for prime claim loss. | A verified result awaiting handoff must remain preserved; failure cleanup must not compete with handoff. |
| Lines 979–1008 | Provider cleanup runs first; its error returns immediately. Prime deletion and original-PVC finalizer removal follow. | The provider must not report cleanup success while its writers or provider-owned cleanup remain outstanding. Library prime/PV/finalizer ownership must remain intact. |

The adopted text accurately reflects these limitations. It forbids fake population success to enter cleanup, automatic deletion of the user's original claim, direct library/storage-finalizer removal and provider deletion of library PVs. It preserves original/default Secrets and completed output, records unresolved obligations and requires safe independent cleanup of provider-owned resources. Retained prime/finalizer obligations are not silently reported as completed cleanup. Reinstallation resumes observations and safe cleanup without promising automatic storage reclamation.

## Findings and remaining gates

No blocker or major finding within the assigned recovery technology scope. The following are implementation acceptance conditions already implied by the adopted design, not newly unresolved architecture choices:

1. Specify a bounded ConfigMap schema, conditional transition protocol, resource discovery/identity rules and migration compatibility before splitting producers and consumers.
2. Specify the result byte limit, container selection, `File` termination-message policy, schema/category vocabulary and truncated/unknown-result tests.
3. Test independent provider cleanup when datasource/storage prerequisites block the library, callback cleanup errors, retained terminal primes, interrupted handoff and uninstall/reinstall separately.
4. Validate target-cluster runtime behavior and least privilege. Static library source inspection proves branch ordering only, not CSI behavior, VM boot, converter feasibility or successful cleanup under real failures.

The stack tables remain explicitly initial, untested baselines. No latest-version substitution or compatibility assertion is required by these decisions. Go/Kubebuilder/library compatibility, worker dependencies, Helm behavior and target-platform evidence remain deferred to the existing implementation/prototype gates.
