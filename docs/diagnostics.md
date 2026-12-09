# Inspect population diagnostics

The original user PVC carries the current projection of a protected request
record. Its ordinary Kubernetes `Bound` status alone does not prove successful
population. Provider `phase=succeeded` requires verified output and the expected
PV bound to the original PVC UID. Tenant annotations never authorize completion,
retries, output reset or cleanup.

```bash
namespace=team-a
claim=my-disk
kubectl -n "$namespace" get pvc "$claim" -o json |
  jq '.metadata.annotations | with_entries(select(.key | startswith("bootc-volume-populator.redhat-cop.com/")))'
uid=$(kubectl -n "$namespace" get pvc "$claim" -o jsonpath='{.metadata.uid}')
kubectl -n "$namespace" get events --field-selector "involvedObject.uid=$uid" --sort-by=.metadata.creationTimestamp
# Administrator access to the protected controller namespace is required:
kubectl -n "$controller_namespace" get configmaps \
  -l "bootc-volume-populator.redhat-cop.com/request-uid=$uid,bootc-volume-populator.redhat-cop.com/component=request-state" \
  -o json | jq '.items[].data["request.json"] | fromjson'
```

Never copy Secret data into a support bundle. Provider messages use fixed reason
and remediation templates, not optional worker text, registry response bodies,
Kubernetes message fields or log parsing. Result schemas remain compatible.
Inspect owned Pod status for startup problems, using the recorded exact UID:

```bash
kubectl -n "$controller_namespace" get pod "$worker" -o json |
  jq '{uid:.metadata.uid,phase:.status.phase,conditions:.status.conditions,containers:.status.containerStatuses}'
```

Installation `logLevel` is `info` (the default / normal) or `debug`. It is a
Helm value (`logLevel`) passed as `--log-level` on the controller. It is not a
BootcImage field. Changing the installation value does not rewrite an attempt
that already started. At `info`, high-frequency reconcile start/end lines are
suppressed; at `debug` they are emitted on the controller log.

`info` keeps the appliance serial allowlist. Allowlisted lines include
`bootc-appliance stage=builder-load` and the other closed stage names, plus
numeric resource measurements. Other guest serial text is dropped. Conversion
subprocess output stays off that console, so default logs do not require
registry credentials or repository authentication material.

`debug` turns the allowlist off and copies guest planner and builder stderr,
plus build output that is not captured for the manifest, onto the same serial
console. The appliance container stdout can then contain registry hostnames,
repository paths, and credential material. Enable it only when operators accept
that leakage. Review and redact debug logs before sharing them. Console text
never decides completion; success still requires the verified disk result and
the expected PV bound to the original PVC UID.

Collect the appliance container log from the Pod whose UID is the original
PVC `attempt` annotation. Administrator access to the controller namespace is
required. The frozen gate is `attempt.appliance.invocation.logLevel` in the
protected record:

```bash
uid=$(kubectl -n "$namespace" get pvc "$claim" -o jsonpath='{.metadata.annotations.bootc-volume-populator\.redhat-cop\.com/attempt}')
pod=$(kubectl -n "$controller_namespace" get pods -o json | jq -r --arg uid "$uid" '.items[] | select(.metadata.uid==$uid) | .metadata.name')
kubectl -n "$controller_namespace" logs "$pod" -c appliance
oc -n "$controller_namespace" logs "$pod" -c appliance
```

Raw platform diagnostics may contain arbitrary third-party text. Review and
redact them before sharing; the provider's fixed messages are the safe summary.

| Annotation | Interpretation |
| --- | --- |
| `phase` | `pending`, `in-progress`, `failed`, `succeeded` |
| `stage` | preflight, provisioning, scheduling, pulling, converting, verifying, binding, cleanup, complete |
| `reason` | Closed category below, also used as the provider event reason |
| `attempt-number` | Charged ordinal within the current retry cycle, starting at one |
| `attempt` | Fixture/appliance Pod UID; VM runtime VM UID (VMI and launcher UIDs remain in the protected record) |
| `retryable`, `next-retry-at` | Automatic retry eligibility and UTC deadline; absent deadline means no scheduled retry |
| `cleanup`, `cleanup-reason` | Independent resource obligations; never overrides verified output or primary failure |
| `capacity-volume`, `capacity-required-bytes`, `capacity-available-bytes` | Validated insufficient-capacity evidence where available |

All keys use `bootc-volume-populator.redhat-cop.com/`. Optional keys disappear
when no longer applicable. Unrelated annotations survive reconciliation.

| Reason | Action |
| --- | --- |
| Pending / Provisioning | Check source/selected credential configuration, scratch and output PVCs |
| Scheduling | Inspect placement, requested resources and PVC binding |
| Pulling | Inspect worker image availability and runtime imagePullSecrets; this startup wait is distinct from guest source credentials |
| Converting | Worker runtime is active; guest substage is unavailable until a validated outcome arrives |
| Verifying / Binding | Wait for independent output validation/library handoff; inspect original PVC and expected PV |
| InvalidSource | Correct the explicit registry/repository and tag or digest |
| CredentialUnavailable / CredentialRejected | Check selected Secret type/data, authorization and repository access; there is no fallback |
| UnsupportedConfiguration | Check supported source, storage mode/class, placement and pinned tooling |
| InsufficientCapacity | Inspect capacity annotations and provide space for the source disk layout |
| RegistryUnavailable / StorageUnavailable / WorkerInterrupted | Inspect registry, storage or node infrastructure; bounded retry policy applies |
| ConversionFailed / OutputVerificationFailed | Inspect source/build compatibility or the supported output/storage profile |
| RetryScheduled / RetryExhausted | Read the retained failure and deadline; exhaustion requires a corrective input change |
| ResultInvalid / StateRecoveryRequired | Administrator inspection is needed; preserve trusted records and retained resources |
| CleanupPending / CleanupRequired | Follow [cleanup recovery](cleanup-recovery.md); never remove library/storage finalizers to manufacture success |
| Succeeded | Verified output is bound to the expected original PVC |

Default retries occur after 30 seconds, 2 minutes and 5 minutes, allowing four
attempts total. Failed preflight consumes an attempt. Polling, scheduling and
image-startup waits do not. Deadlines and failure stage/category persist across
controller restarts. Relevant corrected source or selected-credential input can
reopen stopped requests; successful output never reopens. Cleanup retries do not
replace primary failure or success. Failed prime/PV/finalizer obligations may
need manual recovery because the unmodified library owns them.

Resource events wake the independent observer immediately. Its fallback checks
run every five seconds for active retries or pending cleanup, every minute for
terminal retry requests awaiting corrected inputs, and every five minutes for
other retained cleanup diagnostics. Selected Secrets are not watched, so a
credential-only correction relies on polling. These are reconciliation intervals,
not completion guarantees; API throttling and retained-request backlogs can add
delay. They do not change the persisted retry schedule or authorize cleanup.

Events are best-effort transition notifications, including stage, attempt and
retry-deadline changes. Repeated unchanged observations do not create provider
events. There is no durable event outbox: a failed event write after annotation
success may leave no event, and events expire. Read annotations and protected
records for retained state. The library emits its own separate events.

Before provider admission, source/storage prerequisites, WFFC node selection and
prime provisioning belong to the library; provider annotations may not exist.
Check ordinary PVC, StorageClass and library events then. After admission,
scheduling is reported only on an observed false PodScheduled condition and
image pulling waits only for stable ErrImagePull/ImagePullBackOff state. A
running runtime is represented as converting; this is not a live guest stage
feed. Guest pulling/converting/verifying failures become visible only after the
identity-checked structured result is read. No percentage or estimated completion
time is available. API uncertainty preserves state and retries observation.

`make test-diagnostics` runs real-controller kind tests with simulated bytes,
canary checks and a separate Pod reading the entire persisted fixture file.
`make test-story18` runs fresh representative preflight, guest pulling, conversion
and capacity failures on etl7 across VM and appliance modes. Set the documented
`BOOTC_STORY18_VALUES`, `BOOTC_STORY18_VM_VALUES`, `BOOTC_STORY18_PREFIX` and
`BOOTC_STORY18_EVIDENCE` variables to candidate values, a unique `story18-` name
and an unused evidence directory. Candidate controller images must be pinned;
current Helm configuration and protected Secret identities are restored/checked.
Passing kind does not establish target support. Retained negative requests and
output remain available for diagnosis and library-owned recovery.
