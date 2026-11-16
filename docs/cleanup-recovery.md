# Cleanup and retained storage recovery

The provider cleans its worker, verifier, reset Pod, configuration/payload,
request-owned credential copy and scratch. It first validates exact identities
and frozen specs, requests ordinary termination, persists positive cessation,
and confirms each deletion. API failures retain obligations and retry. The
library exclusively owns prime provisioning, handoff, prime deletion and its
original-PVC finalizer. Completed output and original/default/key Secrets are
never provider cleanup targets.

The protected request ConfigMap remains while the original PVC UID exists,
even during deletion or after success/failure. After that UID disappears,
retirement requires fresh absence checks for provider resources, the prime and
linked PVs, followed by UID/resourceVersion-conditional deletion of the record.
Retain-policy storage can keep the record indefinitely. Storage-provider backend
reclamation is separate from disappearance of Kubernetes objects.

Inspect `data["request.json"]` in the exact request ConfigMap in the protected
controller namespace. `cleanupDiagnostic` has version 1, a fixed reason, an
optional namespace/name/UID resource identity and observation time. The original
PVC projects `cleanup` and `cleanup-reason`; population `phase`, `reason`, failure
and accepted result remain independent. When the original is gone, the record
is the diagnostic anchor. Unresolved obligations are observed every five seconds,
including PVs discovered from claimRef rather than an already recorded PV name.
Restart-discovered records use FIFO scheduling so recurring live events cannot
indefinitely starve retained-resource adoption. API limits and existing backoff
still bound reconciliation; no ownership or cessation guard is relaxed.

| Diagnostic | Operator action |
| --- | --- |
| CleanupPending | Check controller API permissions/availability and workload termination; restore access and allow retries. |
| WriterCessationRequired | Check the retained writer identity, finalizer and terminal container evidence. Never infer cessation from disappearance or force deletion. API failures can conservatively produce this diagnosis when evidence is unavailable. |
| ResourceIdentityMismatch | Compare current and recorded UIDs/specs. Preserve replacements and investigate the original resource's disposition. |
| LibraryPrimeRetained | Inspect the exact prime and original datasource/storage prerequisites; restore those prerequisites when appropriate so the library can finish. |
| LibraryVolumeRetained | Inspect exact PV UID, claimRef, reclaim policy and backend retention. Successful disks require a deliberate data-retention decision. |
| LibraryFinalizerRetained | Inspect original UID and deletion timestamp and the library's prerequisites; provider completion alone does not remove the library finalizer. |

New fixture writers use a versioned retain-writer finalizer. Legacy fixture
writers remain readable and retain their original spec. A nonterminal legacy
writer without retention protection requires intervention; a terminal exact
writer can safely establish cessation. Never remove a provider writer finalizer
before the controller has persisted cessation. A pre-extension fixture record
whose worker is already gone and has no durable cessation timestamp stays
retained, even when old cleanup flags say complete; neither disappearance nor
those flags is upgraded into cessation proof. Its accepted result remains intact.
Appliance and VM contracts retain
their runtime-specific stop, VMI/launcher and verification evidence.

For a failed, isolated request that an administrator has explicitly decided to
abandon, use this procedure. It is **not** an automatic controller operation.
The kind cleanup suite exercises these steps only on its unique failed fixture.

1. Save the trusted record and exact original/prime/PV identities, phase, failure,
   cleanup statuses, reclaim policy and finalizers. Do not export Secret payloads.
   Check `result` is absent and the storage is not a completed/verified disk.
2. Confirm the original PVC is terminating or absent, all provider cleanup fields
   are `complete`/`not-created`, and every recorded writer/reset has durable
   cessation. Independently check there are no active Pods/VMIs referencing the
   prime or scratch. If any identity is ambiguous, stop and preserve evidence.
3. Prefer restoring the datasource and storage preconditions for the unmodified
   library. Source deletion alone does not cancel an admitted attempt; do not
   edit the record to make a failed request appear successful.
4. If normal library cleanup cannot finish and the administrator accepts disposal,
   fetch the exact failed prime afresh and issue a conditional DELETE containing
   both its current UID and resourceVersion. Wait for confirmed disappearance.
   Do not force-delete or strip storage protection finalizers. Example API body:

   ```json
   {"apiVersion":"v1","kind":"DeleteOptions","preconditions":{"uid":"EXACT_PRIME_UID","resourceVersion":"FRESH_RESOURCE_VERSION"}}
   ```

   Send this to `/api/v1/namespaces/CONTROLLER_NAMESPACE/persistentvolumeclaims/PRIME_NAME`
   with `kubectl delete --raw PATH -f delete-options.json`. A conflict requires
   fresh inspection, never dropping the preconditions.
5. Only after provider cleanup and prime disappearance, if the exact original is
   still terminating solely because library cleanup cannot run, remove **only**
   `bootc-volume-populator.redhat-cop.com/populate-target-protection` using a JSON
   patch that tests `/metadata/uid` and `/metadata/resourceVersion` first and
   preserves every other finalizer. The test harness performs this explicit
   administrator action; the provider never does it.
6. Observe PV/backend cleanup according to reclaim policy. A retained PV is not
   proof that its data is disposable. Preserve it until the administrator has
   resolved retention through the storage system's documented procedure. The
   controller never deletes a PV or claims backend disposal.
7. Once the original UID, prime and linked PV obligations are gone, the observer
   rechecks and retires its record automatically. Do not delete the record to
   reset a live request's retry budget. Confirm selected source/default/key Secret
   identities and unrelated resources are unchanged.

Verification commands are `make test-cleanup` for simulated kind bytes and
`make test-story17` with `BOOTC_STORY17_VALUES`, `BOOTC_STORY17_VM_VALUES`,
`BOOTC_STORY17_PREFIX` and
`BOOTC_STORY17_EVIDENCE` for isolated live etl7 appliance/VM/reset cleanup and
independent successful-disk readback. Candidate values must pin the tested
controller and preserve the existing installation and worker/reset pins.
Harness presence is not passing evidence; consult the Story 1.7 command ledger
for actual results and remaining gaps.

A fixture stop request does not prove cessation. Once deletion is acknowledged,
a never-scheduled Pod or terminal Pod without the exact terminated-container
evidence reports `WriterCessationRequired`; other unresolved stops reach that
bounded diagnosis after two minutes. The writer finalizer and dependencies stay
retained. Missing, never-started or empty status is never upgraded into cessation.

For an explicit VM stop, the provider first retains the validated, recorded
launcher Pod with its `retain-writer` finalizer before changing the VM from
Once to Halted. The Pod update carries the observed UID and resourceVersion;
KubeVirt ownership and unrelated finalizers remain unchanged. This preserves
terminal launcher evidence across controller downtime. Only after the existing
positive VM/VMI and terminal-launcher checks are saved as `writersStoppedAt`
does cleanup release that finalizer. A failed save retains the evidence and
dependencies. Missing legacy launchers or already-deleting launchers without
this finalizer still require recovery; disappearance does not prove cessation.

To validate in an additional dedicated fixture, set `BOOTC_FIXTURE_CLUSTER_NAME`
and `BOOTC_FIXTURE_STATE_DIR` before sourcing `hack/dev-env.sh` and preparing the
fixture. Integration checks require the actual `kind-<cluster-name>` context;
they do not alias another cluster to bypass the guard. Existing fixtures and
retained request data need not be removed to run an isolated regression.

The live harness compares protected source/default/key/user Secret identities
and payloads in memory. OpenShift may rotate its own service-account pull
credentials: only `.dockercfg` changes on exactly verified, initially and finally
SA-owned platform credentials are exempt. Owner identity, binding annotations,
live references and field-manager evidence must match; selected source/default
credentials remain strictly checked. Evidence contains metadata and mismatch
categories, never credential payloads or their hashes.
