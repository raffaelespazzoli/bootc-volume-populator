# Round 2 — technology and integration review

Reviewed 2026-11-01: current architecture AD-1–AD-12 and technical design, against the supplied pinned v3.2.0 source `/tmp/architecture-lib-controller.go`. F9 compatibility verification is accepted implementation work; F3 remains an explicit prototype gate. No architecture files changed.

## Findings

### T1 — P2: Define the missing-input cleanup exception and its recovery owner

Locations: architecture AD-4 (line 49), AD-11 (line 91); technical design lines 68 and 183.

AD-4 requires request-deletion/restart cleanup independent of the normal library callback, while AD-11 allows manual intervention when original inputs are missing. These can coexist, but the exception does not say whether missing source objects only prevent conversion resumption or also suspend safe credential/scratch cleanup. The pinned library resolves the datasource at lines 661–671, and the StorageClass and selected node at lines 678–706, before reaching deletion handling at line 743 or cleanup at lines 978–1009. Deleting the BootcImage while its request is active therefore prevents even deletion of the original PVC from reaching library cleanup. Its finalizer, prime, scratch, worker and credential copy can remain with a running controller. A generic completion/failure handler alone does not cover this early-return path.

Closure: name an independent owned-resource cleanup/recovery observer for absent/deleting inputs, and define which resources it can safely remove and who removes the library finalizer/prime; or explicitly accept manual intervention for this scenario and document the retained resources. Do not make a new source object with the same name sufficient authority to resume the old request. This is a lifecycle contract clarification before cleanup stories, not evidence that the selected library is unusable.

Primary evidence: [v3.2.0 source lookup](https://github.com/kubernetes-csi/lib-volume-populator/blob/v3.2.0/populator-machinery/controller.go#L661), [cleanup](https://github.com/kubernetes-csi/lib-volume-populator/blob/v3.2.0/populator-machinery/controller.go#L978).

### T2 — P2: Terminal failure needs a shared restart/recovery rule

Locations: architecture AD-3 line 43 and AD-8 line 73; technical design lines 115 and 123–133.

The design distinguishes retryable and terminal failure but does not settle what permits another attempt after terminal failure (changed source, rotated Secret, explicit retry action, or replacement PVC). Datasource/credential mutation is explicitly open, so this is an existing open contract, not a newly discovered unacknowledged flaw. It matters at the library boundary: `PopulateFn` runs before every completion check (lines 802–817); errors and incomplete results requeue (lines 588–599, 818–826). There is no terminal provider result distinct from incomplete or error. An annotation saying failed does not itself stop subsequent callbacks, and user-editable annotations cannot be the authoritative terminal guard under AD-9.

Closure: choose the durable provider-side terminal guard and the event/input change that releases it; keep repeated callbacks from launching workers or generating repeated user-action failures after terminal failure. This can reuse the already-required internal attempt/result record. No new user-facing CR is implied. Decide before retry/worker stories; exact queue/backoff mechanics remain implementation detail.

Primary evidence: [provider callback order and result handling](https://github.com/kubernetes-csi/lib-volume-populator/blob/v3.2.0/populator-machinery/controller.go#L802), [queue behavior](https://github.com/kubernetes-csi/lib-volume-populator/blob/v3.2.0/populator-machinery/controller.go#L588).

## Previously risky seams now adequately covered

- Prime/worker namespace agrees with the pinned working-namespace behavior; requests in the controller namespace are explicitly excluded.
- Scratch WFFC deadlock is explicitly prohibited by AD-12 and technical design line 200: create the scheduling consumer without requiring scratch to bind first. Two-volume topology compatibility remains a test gate.
- Final original-PVC readiness has an independent observer after provider callbacks stop, with expected-PV/claimRef checks and result retention (AD-9). This addresses the early return once original PVC `spec.volumeName` is set.
- Successful results survive worker/credential cleanup; failure-path credential cleanup is independent of `PopulateCleanupFn`.
- Raw file versus block-device output is explicitly unproven, not misrepresented as a supported Image Builder flag.
- Image Builder privileges, scratch layout, output verification, sizing and target-cluster VM boot are accepted prototype gates. They must block support claims, not be rediscovered as fresh design defects.
- Technology baselines are intentional pins rather than current-latest claims; compile/platform/packaging compatibility is accepted implementation/release validation under F9.

## Verdict

The technology direction is coherent enough for scoped prototype and scaffold work. No new technology-selection blocker was found. T1 and T2 are cross-component lifecycle contracts to settle before implementing cleanup and terminal retry behavior; existing security/converter and compatibility gates remain required.
