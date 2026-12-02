# V1 shared implementation contracts

Status: adopted planning contract, 2026-11-02. This document specifies the shared interfaces implementing AD-1–AD-16. It is not proof that the converter works or that any platform/storage combination is supported. API types, generated manifests and protocol fixtures must implement this contract together; changes affecting another component require updating it and the compatibility tests before independent implementation.

## AD-18 migration notice — 2026-11-08

The adopted worker is now a Fedora bootc-derived VM appliance distributed as a Quay containerDisk, with cloud-init conversion code; see [vm-worker-architecture.md](vm-worker-architecture.md). This document's Pod-specific attempt UID and termination-message transport remain the existing implementation contract, not the new VM contract. Version their VM/VMI/launcher and result-delivery replacements before independent controller/worker implementation. Preserve request identity, ownership, trusted persistence, credential isolation and one-writer guarantees. Diagnostic serial markers from the experiment are not automatically a production outcome protocol.

## API and validation

The only V1 spec fields of namespaced `bootc-volume-populator.redhat-cop.com/v1alpha1` `BootcImage` are required string `image` and optional object `pullSecretRef` containing required string `name`. Neither string may be empty. An omitted reference selects the configured default, otherwise anonymous access; an empty object or empty name is invalid, not omission. Secret names follow Kubernetes Secret object-name rules. There is no worker-image authentication field, request-status field or namespace in this reference.

`image` must explicitly contain a registry authority and repository path plus a tag or digest; do not default the registry, repository or tag. Reject schemes, URL query/fragment, user information, whitespace and implicit Docker Hub/latest references. Parse using the pinned OCI/distribution reference parser selected during scaffolding, with conformance cases for registry ports, nested repositories, tags and digests. If both tag and digest are provided, the digest identifies the content; preserve the user's reference for diagnostics without treating the tag as a retry-mutable input. Syntax acceptance is separate from bootc/architecture/registry support. Unsupported digest algorithms or image configurations fail safely at preflight rather than being silently rewritten.

Schema validation rejects missing/type/empty/name-shape violations; canonical parsing and registry/runtime checks run in controller preflight. The same pure validation function supplies controller tests and any admission validation added by the scaffold. Do not introduce a mandatory admission webhook merely to validate references. API-server rejection text is not a wire protocol. Controller reasons are stable below; safe diagnostic templates are `image must include registry/repository and tag or digest`, `pullSecretRef.name must be a valid non-empty Secret name`, and `selected credential is unavailable or invalid`. Do not echo credential data or unfiltered registry errors. Provider callback errors must also use sanitized fixed categories/templates, because the library may include their text in events. Generate CRD/schema/RBAC/deepcopy artifacts from Go types and markers; test representative accepted/rejected manifests against an API server.

Original PVC and datasource must share the user namespace and must be outside the controller/working namespace. `dataSourceRef` has group, kind and name, not a version. Existing authorization requirements remain binding; a valid same-namespace reference alone never proves authorization. Select and verify the actual RBAC/namespace enforcement during security implementation before real private-image use, including denial tests.

## Public request metadata

All dedicated keys use prefix `bootc-volume-populator.redhat-cop.com/`. The controller patches only its keys using original UID and resource-version/current-attempt checks, preserving unrelated metadata. Workers never patch the original PVC. The values mirror trusted state, never authorize operations.

| Annotation suffix | Values / meaning |
| --- | --- |
| `phase` | `pending`, `in-progress`, `succeeded`, `failed` |
| `stage` | `preflight`, `provisioning`, `scheduling`, `pulling`, `converting`, `verifying`, `binding`, `cleanup`, `complete` |
| `reason` | One reason from the table below |
| `retryable` | String `true` only while a classified transient failure has remaining automatic budget; otherwise `false` |
| `attempt` | Current worker Pod UID; absent before a worker exists |
| `attempt-number` | Current attempt ordinal within the retry cycle, starting at 1; absent before an attempt is charged |
| `next-retry-at` | RFC3339 UTC eligible retry time; absent when no automatic retry is scheduled |
| `cleanup` | `pending`, `complete`, `manual-intervention` |

Reason is the event reason as well as the annotation value. Events describe state transitions with bounded safe messages, not raw errors or per-poll messages. Events may expire; annotations remain. Missing percentage progress is normal. Bound PVC status alone does not establish populator success.

| Reason | Meaning and controller treatment |
| --- | --- |
| `Pending`, `Provisioning`, `Scheduling`, `Pulling`, `Converting`, `Verifying`, `Binding` | Waiting or active stage; polling does not charge attempts |
| `Succeeded` | Verified current-attempt output plus expected PV bound to original PVC UID |
| `InvalidSource`, `CredentialUnavailable`, `CredentialRejected`, `UnsupportedConfiguration`, `InsufficientCapacity` | Terminal input/configuration failure, no automatic retry |
| `RegistryUnavailable`, `StorageUnavailable` | Positively identified transient failure; AD-13 budget/delay applies |
| `WorkerInterrupted` | Positively identified transient Kubernetes interruption; AD-13 applies |
| `ConversionFailed`, `OutputVerificationFailed` | Terminal unless separate trusted evidence establishes a listed transient cause; never infer from free text |
| `RetryScheduled`, `RetryExhausted` | Retry transition or exhausted budget; exhaustion retains failed-stage details in trusted state |
| `ResultInvalid`, `StateRecoveryRequired` | Missing/malformed/unsupported result or insufficient trusted state; no success and no guessed retry; intervention required |
| `CleanupPending`, `CleanupRequired` | Provider cleanup retry or retained library/ambiguous resource requiring intervention |

A cleanup failure must not overwrite a durably established `succeeded` population phase or trigger a rebuild; use the cleanup annotation/events independently. Before final binding, verified output remains `in-progress` / `binding`. Preserve primary failure details separately from cleanup diagnostics. If binding is uncertain, retain verified output and reconcile binding rather than launch another conversion. No automatic handoff timeout authorizes deleting the output.

## Resource identities and ownership metadata

Use the same prefix for protected-resource metadata. Labels `installation-id`, `request-uid`, and `component` (`request-state`, `worker`, `credentials`, `scratch`, `prime`) allow discovery; annotations `request-namespace`, `request-name`, `attempt-sequence`, and `worker-uid` carry full identities. Omit `worker-uid` until known. The prime's `request-record-uid` annotation is the protected admission witness from AD-14. Metadata is an index, not authorization: verify recorded object UID, original claim UID, installation identity, expected spec/mount relationships and library prime/PV identity before adoption or deletion.

Helm value `installationId` is a required stable lowercase UUID supplied by the administrator and reused on reinstall. Do not derive it from Deployment UID or generate a new value on each chart render. Chart validation checks syntax; deployment documentation requires one active installation owner for the identifier and exclusive controller namespace access. Controller name/release changes do not change identity. Do not share one controller namespace between independent installations. No Deployment ownerReferences or uninstall hook may garbage-collect dynamic request resources.

Provider object names use a role prefix and the first 40 hexadecimal characters of SHA-256 over `installationId`, a NUL separator, original namespace, NUL, original PVC UID and, for attempt-scoped objects, NUL and the monotonic attempt sequence. Validate full identities on every match; a collision is an error, never permission to overwrite. Library prime naming is library-owned; never impose provider naming on it. Use create-or-read with UID/spec verification after ambiguous API responses.

Controller configuration exposed through typed Helm values includes `installationId`, `sourcePullSecretName` (optional local default), `credentialRevisionKeySecretName` (required existing controller-namespace Secret), `worker.image` (digest-qualified), and `retryLimit` (nonnegative integer, default 3). Source authentication is separate from pod `imagePullSecrets`. Changing configuration does not mutate accepted running-attempt inputs. Scratch/storage/resource defaults remain prototype-derived chart settings; no invented capacity or resource guarantees are introduced here.

## Trusted request record v1

One controller-owned ConfigMap per original PVC, named using the `request-` role above, contains a single UTF-8 JSON document in `data["request.json"]`. `schemaVersion` is integer `1`. The controller validates schema and identities before use; unknown versions are read-only recovery cases until a compatible controller or explicit migration is available. Unknown optional object fields may be ignored; missing required fields, unknown enums, conflicting identities and invalid transitions fail closed. No credential bytes, raw errors or log excerpts are stored.

| JSON field | Required shape and invariant |
| --- | --- |
| `schemaVersion` | `1` |
| `installationId` | Stable installation UUID |
| `request` | `{namespace, name, uid}` of original PVC |
| `prime` | `{namespace, name, uid}` of verified library prime; append `pv: {name, uid}` once known |
| `revision` | Nonnegative logical revision incremented with each durable transition; API `resourceVersion` is the compare-and-swap guard |
| `phase`, `stage`, `reason` | Public vocabulary above; terminal success is irreversible |
| `cycle` | `{number, attemptsStarted, retryLimit, terminal, nextRetryAt?}`; number starts at 1, attemptsStarted at 0; terminal is boolean, initially false; nextRetryAt RFC3339 UTC; snapshot retryLimit per cycle |
| `nextAttemptSequence` | Monotonically increasing integer across all cycles; never reused |
| `input` | Optional until preflight; `{source: {namespace,name,uid}, image, resolvedDigest?, credential: {mode, namespace?, name?, uid?, resourceVersion?}}`; mode `explicit`, `default`, or `anonymous`. No credential content. |
| `attempt` | Optional before reservation; `{sequence, ordinal, state, startedAt, worker?: {namespace,name,uid}, scratch?: {namespace,name,uid}, credentialCopy?: {namespace,name,uid}}`; state `reserved`, `running`, `verified`, `failed`; ordinal is cycle-local |
| `result` | Optional; `{attemptSequence, workerUid, sourceUid, resolvedDigest, primeUid, pv: {name,uid}, verified, outcome, stage, category, observedAt}`; `verified: true` only from accepted current worker success after required output checks |
| `failure` | Optional; `{stage, reason, retryClass, observedAt}` with retryClass `transient`, `user-action`, `intervention`; preserves failure independently of cleanup |
| `cleanup` | `{worker, credentials, scratch, prime, finalizer}` each `not-created`, `pending`, `complete`, `retained`; object identity remains in attempt/prime fields until its deletion is verified. `retained` is not `complete`. |
| `inputObservation` | Optional before the first observation; exact InputObservation object defined below; no credential values |

The fixture implementation uses optional internal v1 fields `attempt.invocation = {image, serviceAccount, storageClass}` and `failure.category`. New reservations freeze the digest-qualified worker image, worker service account and scratch storage class before resource creation; subsequent configuration changes cannot rewrite that invocation. The bounded failure category preserves a validated worker outcome when the public reason is intervention. These optional extensions add no datasource fields and change no retry, identity, authorization or completion rules. Existing verified records without invocation remain valid completion evidence; an unverified legacy attempt without sufficient invocation evidence requires recovery rather than a guessed writer or fresh budget. See `docs/kind-fixture.md` for the implementation's conservative legacy adoption boundary.

`InputObservation` is `{source, selection, credential, observedAt}`. `source` is `{state, namespace, name, uid?, image?, pullSecretName?}`; state is `present`, `missing`, `inaccessible` or `invalid`. Retain UID and structurally readable typed spec fields even when semantic/canonical/preflight validation fails, so distinct invalid-but-readable inputs remain distinguishable; omit a field only when unavailable or structurally unreadable; an absent optional pullSecretRef is represented as `pullSecretName: null`, not an empty string. `selection` is `{mode, defaultSecretName}` with mode `explicit`, `default` or `anonymous`, and defaultSecretName string or null. `credential` is `{state, namespace?, name?, uid?, resourceVersion?, fingerprintKeyId?, fingerprintKeyCheck?, changeToken?}`; state is `present`, `missing`, `inaccessible`, `invalid` or `anonymous`. A present credential has namespace/name/UID/revision and fingerprintKeyId/fingerprintKeyCheck/changeToken from the keyed-content policy below; missing/inaccessible observations retain only requested namespace/name, invalid observations retain identity and a keyed token when the Secret was readable, including missing/invalid supported data keys, but no raw contents. `observedAt` is RFC3339 UTC. Unknown states or inconsistent combinations invalidate the record. Anonymous has no Secret identity or changeToken.

The comparison projection contains source UID/image/pullSecretName, selected mode/default configuration, and credential UID/changeToken or confirmed missing state. Observation timestamps and source metadata are excluded. Inaccessibility or transient API-read failures are not proof of correction and never reopen the budget. Invalid-but-readable inputs may be retried only on a real change in the projection, and their failed preflight consumes that attempt normally. Compare against the last durably consumed inputObservation, not against an in-memory watch event. A stopped request's changed projection is consumed atomically with creating the fresh cycle and updating its terminal guard; repeated events and restart cannot consume that correction twice. Within an active cycle, update observation with accepted retry input but never reset the cycle. Accepted source identity/digest and invocation remain frozen even if later observations differ. Per the 2026-11-09 user clarification, directly mounted default credential bytes may rotate before startup or during use; the stored preflight observation is not proof of the exact bytes subsequently consumed. Rotation alone does not reset budgets or trigger replacement work. Missing source/Secret restoration is detected by confirmed state/identity changes. If the source is missing, keep the last known selection only for comparison; do not reuse it to authorize a new attempt.

Initial creation records request/prime identity before work. Create the protected record-UID witness on the verified prime before charging preflight or creating provider resources. A witness pointing to missing/different state requires recovery; do not create a fresh budget. A first admission interrupted before its witness may finish only after matching existing record/prime identity and proving no work was charged or launched. A bound original PVC is never a new request because its record disappeared. After handoff, keep the original recorded prime UID even when its object no longer exists.

Before preflight, reserve an attempt with a unique sequence and increment attemptsStarted once in a conflict-checked update. A failed preflight consumes that reservation; waits/polls do not reserve a second attempt. Bind actual worker UID after create/read and before accepting outcomes. Persist retry timing on classified failure; restart preserves it. A cycle permits `1 + retryLimit` attempts; default delays after the first three transient failures are 30 seconds, 2 minutes and 5 minutes. For administrator limits above three, subsequent delays remain 5 minutes, with no added datasource field. Do not overwrite the previous attempt identity/resource references until its provider-owned worker/copy/scratch cleanup is confirmed; cleanup API failures hold the next attempt pending without spending another attempt. Library-retained prime/finalizer obligations remain separately tracked and do not authorize provider deletion. Stop all old writers before reset/new writer; a changed digest requires clean compatible workspace/output, never overwrite verified output.

Input observation is performed only for failed-attempt retry or stopped-request reopening, not to mutate running/verified/succeeded inputs. Source UID/image/pullSecretRef, selected Secret UID/content token, and selected-default configuration changes are correction signals; remote tag movement alone is not. Secret resourceVersion is recorded for observation consistency, but excluded from the correction projection: labels, annotations and other metadata-only edits never grant a fresh budget. Missing source/Secret is an explicit state, so creation/restoration can be detected. Reopening is a conflict-checked new cycle, not resetting the existing attempt. Preserve the terminal guard until changed input and the fresh cycle are durably recorded.

### Credential-content comparison

The administrator provisions one stable Secret in the controller namespace, referenced by `credentialRevisionKeySecretName`, with `key` containing at least 32 cryptographically random bytes and `keyId` a stable UUID. Require an immutable Secret and mount these two keys read-only only into the controller; never mount them in workers. Never pass secret key bytes as arguments, render them into Helm values, or store/log secret key bytes in request records. The keyId is non-secret metadata and may be stored as fingerprintKeyId. This is installation configuration: request cleanup and Helm uninstall never delete it. Reinstall must reuse it. Its scoped mount introduces no new general Secret API read permission. Document provisioning, retention and recovery as deployment prerequisites; never use a source registry credential as the key.

`changeToken` is lowercase hexadecimal HMAC-SHA-256 over a domain-separated length-prefixed binary encoding of: literal `bootc-credential-content-v1`, installationId, original PVC namespace and UID, Secret type, and the supported data key entries `.dockercfg` then `.dockerconfigjson`. Encode every field as unsigned 64-bit big-endian byte length followed by its bytes; each data entry also contains a one-byte presence flag before its length/value. Use decoded Kubernetes Secret data bytes, not YAML/base64 presentation; distinguish absent from present-empty data. Ignore all other Secret fields/data keys. Include Secret type even when invalid, so fixing a type is a change. Raw credential bytes are used transiently for authorized preflight/fingerprinting and never persisted in this record. This byte-content policy may detect whitespace changes inside credential JSON, but never metadata-only changes.

Store the keyId and `fingerprintKeyCheck = HMAC-SHA-256(key, UTF8("bootc-fingerprint-key-check-v1"))` with each keyed observation; this non-secret verifier detects accidental key replacement even when keyId was reused. Compare content tokens only when keyId and key-check match. Missing/malformed key, changed keyId or key-check mismatch is `StateRecoveryRequired`, never credential correction, a new retry budget or a reason to discard prior state. Preserve observations and running/verified/succeeded attempt state. Key rotation requires an explicit administrative migration/recovery procedure that preserves budgets; automatic migration or reset is out of scope. Anonymous observations need no fingerprint, but deployment still requires the installation key so later credential selection is consistent. Tests must prove metadata-only edits do not reopen, content/type/missing-key fixes can reopen stopped requests, duplicate observations consume a correction once, restart/reinstall preserves comparison, and key loss/replacement cannot reset budgets.


Controller serialization covers callbacks and independent observers; only one may reserve/create/complete/clean an attempt at a time. Successful output must be recorded with matching worker/digest/prime/PV identities before PopulateCompleteFn returns true. On record-write failure, completion returns false/error and does not authorize handoff. Recheck real PV claimRef and original PVC UID before final success. A stale observer cannot move success backwards. Keep trusted state through uninstall and worker/library cleanup; remove it only after original-PVC deletion and all cleanup obligations are confirmed, including operator-resolved retained resources.

## Worker outcome v1

Use a standalone worker Pod with pod-level `restartPolicy: Never`, one regular conversion container and no container-level restart override. A failed process never restarts inside the same attempt; a retry creates a fresh Pod/UID under the controller budget. Any added init/regular containers must keep the combined total at six or fewer so the per-container termination-message allocation remains at least 2048 bytes; do not add restartable sidecars. Worker receives immutable accepted digest and invocation inputs, mounts credentials read-only and gets no API token. Explicit credentials use the request-owned copy. The mutable default remains directly mounted and may rotate during use; no default snapshot or preflight-content equality check is required. New PVCs and new attempts reread the selected Secret; no process-wide credential cache is authoritative. Configure `terminationMessagePath: /dev/termination-log` and `terminationMessagePolicy: File`. Write a single UTF-8 JSON object, maximum 2048 bytes; do not use fallback-to-logs. The controller reads the configured conversion container's terminated state, never an unrelated sidecar's result.

Required fields: `schemaVersion: 1`, `outcome: "succeeded" | "failed"`, `stage`, and `category`. Allowed stages are `pulling`, `converting`, `verifying`; `succeeded` requires `stage: "verifying"` and `category: "Success"`. Failure categories are `CredentialRejected`, `RegistryUnavailable`, `UnsupportedConfiguration`, `InsufficientCapacity`, `StorageUnavailable`, `ConversionFailed`, `OutputVerificationFailed`, `InternalError`. No arbitrary diagnostic field is required: use controller-owned safe templates. Ignore unknown optional fields but never display them; reject missing fields, bad types, unsupported enums/versions, invalid JSON, duplicate keys or oversized messages.

The controller obtains worker identity from the Pod API and matches trusted invocation/record state; it does not trust a worker-supplied request or PV identity. Success requires exit code zero, a supported success outcome and the worker's verified output contract. A failure outcome or nonzero exit never establishes success. Missing/malformed/unsupported results become `ResultInvalid`; use stable Kubernetes state only when it positively identifies a transient infrastructure interruption, otherwise intervention is required. OOM alone is not proof of a transient condition and does not trigger an unbounded retry.

`RegistryUnavailable` and `StorageUnavailable` permit bounded retry only when the worker adapter classifies a known transient condition; authentication, unsupported input and capacity failures require correction. `InternalError` maps to intervention. Unknown converter errors map to `ConversionFailed`; never classify by parsing raw logs. Shared golden fixtures must cover valid success, each failure category, unknown version/category, malformed/truncated/oversized data, stale worker and exit-code mismatch. All controllers advertised as upgrade-compatible must decode v1 outcomes from existing workers; no schema migration may discard retained success or reset a retry guard.

## Prototype deliverables and planning readiness

This contract closes naming/schema conventions for story decomposition; it does not prescribe unsupported converter flags or a fictitious storage matrix. Plan explicit experimental work to discover output path/device mapping, bootability, capacity and permitted security profile. Record pass/fail results, actual versions, command lines and sanitized diagnostics. A failed least-privilege prototype reopens AD-6 and blocks converter support; it does not retroactively prevent writing the experiment's story.

A supported-output adapter is accepted only when the prototype establishes its destination, validation method, durability and safe reset behavior. File existence, zero exit alone or percent progress alone cannot prove bootable/persistent output. Kind's deterministic worker fixture uses the same identity/result protocol but must label its output as simulated. Tests on kind and real target-cluster tests have separate acceptance results.

For each story, require unit checks of changed decisions and real-controller kind checks for applicable handoff/scheduling/lifecycle behavior; use envtest for API semantics. Establish actual Makefile/CI commands during scaffolding, bounded waits, isolated resources and diagnostics-before-cleanup. Helm baseline needs lint/render tests for default and representative values plus lifecycle tests. Target access and individual approval of any root/capability exception are prerequisites of the relevant experiment, not epic-refinement prerequisites. No privilege exception is approved by this document.

## Story 1.4 implementation contract — 2026-11-09

The approved [VM contracts v2](vm-contracts-v2.md) define configuration-driven output admission (matching claim/prime RWO or RWX; scratch remains Block/RWO), separate bounded scratch result slot, selected Secret virtiofs transport, VM/VMI/launcher/verifier identities, independent restricted read-only verification and retained PV-binding evidence. They supersede Pod-only transport for new v2 requests while preserving v1 fixture records and completed output. Defaults remain directly mounted and may rotate; explicit credentials use authorized filtered copies. Real Filesystem support remains Story 1.5 work. Contract publication and the Block-read probe do not establish appliance, private conversion, handoff or consumer-boot acceptance.

## Retry/reset extension v1 — Story 1.6

New admissions carry `retry.version: 1` independently of runtime schema 1/2/3.
Retained records without it keep their zero-retry contract. The extension freezes
reset image/service account per cycle. Failure classification and timestamps are
persisted once; duplicate failure observations never move the deadline.
After positive cessation and completed owned cleanup, a CAS reserves the next
sequence and retains the preceding attempt/input/observation/failure/cleanup in
`retry.previous`. A terminal correction is consumed in that same CAS through
`retry.correction`; the new cycle snapshots the current administrator limit.
No runtime schema or accepted result is migrated. The next reservation runs fresh
authorized preflight and an output-only reset before conversion. Reset belongs to
and consumes that reservation; cleanup waits consume none.

`retry.reset` binds a version-1 reset invocation to the request, prime/PV, prior
sequence, fresh sequence and exact Pod UID. Persist create intent before create,
retain a finalizer until exact terminal container/Pod evidence is saved, then
remove only that finalizer and delete the reset Pod with UID/resourceVersion
preconditions. Missing or interrupted reset requires recovery; it is never
recreated from absence. Successful reset and confirmed disappearance precede
conversion. No credentials, scratch, host paths or API token are mounted.
Filesystem reset removes only canonical regular single-link `disk.raw`/`disk.img`
using a retained directory descriptor, no-follow opens, identity checks and
directory sync; unexpected entries fail closed. Block reset clears and syncs
the entire usable device, including stale tail, before guest disk guards run.
Verified results, bound claims and ambiguous ownership prohibit reset.

`retry.outputOwner` retains the last failed writer and cessation/cleanup evidence across intervening preflight-only failures. Such failures never erase the outstanding output-reset obligation. A completed reset clears that inherited obligation only when advancing from a reservation that never launched another writer.

Reset recovery refinement: `retry.reset.recoveryRequired` is a monotonic terminal
guard for missing/replaced reset identity, interrupted reset, or original-request
abandonment during reset. Persist and project `StateRecoveryRequired` without
replacing the ambiguous Pod UID or authorizing another reset. `stoppedAt` and
`exitCode` record exact terminal reset cessation independently of successful
`completedAt`. Cleanup may set `removed` after positive cessation and observed
absence even when reset failed; this permits owned-resource cleanup only.
`removed` without `completedAt`, or any `recoveryRequired`, never authorizes
conversion or a fresh retry. Retain the reset Pod's owned finalizer until its
exact terminal evidence is persisted; cleanup touches no prime/PV/library finalizer.

Retry failure and eligibility timestamps retain RFC3339 fractional seconds, so
no reservation begins before the full policy delay. Explicit credential
selection excludes unselected default-Secret configuration from its correction
projection; selected default changes still participate normally.

## Cleanup and retirement extension v1 — Story 1.7

Optional `cleanupDiagnostic` is `{version:1, reason, resource?, observedAt}`.
Reason is one of `CleanupPending`, `WriterCessationRequired`,
`ResourceIdentityMismatch`, `LibraryPrimeRetained`, `LibraryVolumeRetained`,
`LibraryFinalizerRetained`. Resource is an exact namespace/name/UID identity;
PV identities use an empty namespace. Diagnostics contain no arbitrary messages,
API errors or credentials and do not replace population phase, failure or result.
Keep the timestamp unchanged until the diagnosis changes.

New fixture invocations freeze `stopVersion:1`. Their writer has the existing
provider `retain-writer` finalizer; `attempt.stopRequestedAt` records stop intent
before normal UID/resourceVersion-conditional deletion. Persist exact terminal
Pod/container cessation in `writersStoppedAt` before releasing that finalizer
and removing dependencies. Legacy invocations retain their original rendering;
nonterminal legacy writers without the finalizer require intervention. Missing
writers without durable cessation are never proof of termination.

The independent observer records library prime/finalizer obligations even after
the original disappears. Retained PVs whose claimRef identifies the original or
prime remain operator obligations, including Retain-policy backend storage.
No observer action deletes library storage/finalizers. Provider callbacks wait
only for provider obligations. Request retirement requires a fresh protected
record, original UID absent (termination is still presence), no prime or linked
PV obligation, and completed provider obligations. Delete only that ConfigMap
using both its UID and resourceVersion; conflicts and read failures retain it.
Source deletion alone does not cancel frozen admitted work.

## Diagnostic projection refinement — Story 1.8

Initial and retry reservations remain at preflight until accepted inputs are
persisted. Validated guest failure stage and bounded category survive verifier
transport in VM/appliance records, including retry scheduling/exhaustion.
Optional worker diagnostic text remains ignored. Existing result versions and
completion authority are unchanged.

Observed false PodScheduled conditions report scheduling; stable image-pull
waiting reasons report pulling without charging retries. Running worker runtime
is represented as converting, not proof of a live guest substage. Guest failures
are reported only after validated structured results. Pre-admission library
waits remain library-owned. Provider events include stage/attempt/deadline
transitions, use fixed remediation messages and remain best effort, with no
outbox or per-poll event guarantee. See `docs/diagnostics.md`.
