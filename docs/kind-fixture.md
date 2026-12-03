# Simulated kind fixture

This is an experimental tracer, not supported bootc conversion. It writes 256
copies of `SIMULATED BOOTC VOLUME POPULATOR FIXTURE v1\n` to `/output/disk.raw`,
then syncs, closes, reopens and checks exact length/SHA-256. A separate reader
checks the same bytes after worker deletion and after Helm reinstall. The output
is intentionally not bootable. Scratch and output are separate PVC mounts.

## Pins and prerequisites

- Go 1.27.3; controller-tools/controller-gen v0.20.0; goimports v0.40.0.
- lib-volume-populator v3.2.0, Kubernetes Go modules v0.35.0; checksums in go.sum.
- Kubebuilder 4.16.0 Linux/amd64 CLI was downloaded and verified against release
  SHA-256 `539984e58832044f2326b1bb940c1eaf784f1849e65d06d3a4a4a8b5dfac7ca7`.
  Its version command passes, and isolated initialization accepts Go 1.27.3 and
  emits the same go/v4, PROJECT schema v3 layout. A bounded `edit --multigroup=false`
  against an isolated copy of this scaffold passed (exit 0). Its default scaffold chooses
  Kubernetes v0.37.0, controller-runtime v0.25.0 and controller-tools v0.22.0;
  this provider deliberately retains the library-aligned Kubernetes v0.35.0
  and controller-tools v0.20.0 pins, which pass our generation/build/test gates.
  Full default-scaffold dependency validation remains unproven: isolated init's
  dependency download exceeded its 90-second bound (exit 124), even with
  `--fetch-deps=false`. No default Kubebuilder scaffold compatibility is claimed.
- kind v0.31.0 with Kubernetes v1.35.0 node digest
  `sha256:452d707d4862f52530247495d180205e029056831160e22870e37e3f6c1ac31f`.
- Registry 3.0.0 digest
  `sha256:6c5666b861f3505b116bb9aa9b25175e71210414bd010d92035ff64018f9457e`.
- Rootless Podman, skopeo, jq, Python 3, curl, kubectl, Helm. Observed host
  clients: Helm 4.2.2, kubectl 1.36.5; deployment compatibility is unverified
  until the real cluster suites pass. Dockerfiles use scratch plus static
  binaries; generated controller/worker image digests go in local values.json.

The administrator owns cluster, registry, storage, namespace protection and key
setup. Agents have standing authorization in `AGENTS.md` for routine preparation
of this dedicated fixture. Review `hack/kind/setup.sh` before running it.
It never reuses existing `vco-*` clusters. It creates only the named
`bootc-fixture-tracer` cluster and `bootc-fixture-registry` container, binds the
registry host port to loopback, and refuses to replace an existing setup.
The kind node/runtime and the dedicated CSI storage fixture are administrator test
infrastructure; their privileges are not product workload permissions.

The fixture uses `bootc-fixture-csi`, a datasource-aware CSI hostpath class,
Filesystem/ReadWriteOnce, exactly 1Gi output and 1Gi scratch. These fixture sizes
are not real-image capacity guarantees. The reader triggers
WaitForFirstConsumer scheduling. Product workers use no privileged mode, root,
capabilities, host namespaces, host paths, host devices or API tokens.

Kind's default `standard` local-path provisioner is unsuitable: an actual test
showed it bound the original datasource claim to an independent empty PV before
population. That failed reader and the original claims were retained as diagnostic
evidence; no success was reported. `hack/kind/setup-storage.sh` installs the
separate `bootc-fixture-storage` namespace using the vendored digest-pinned
`storage.yaml`, adapted from CSI hostpath v1.19.0's Kubernetes-1.35 manifests
(hostpathplugin v1.18.0, registrar v2.18.0, provisioner v6.4.0, attacher v4.13.0,
livenessprobe v2.20.0). Snapshot/resizer components are omitted. This administrative
fixture requires upstream privileged containers and kubelet/plugin/data/device
mounts inside the disposable kind node; it is never installed by the product
chart and does not relax either product namespace's restricted policy.

## Explicit setup and commands

From the repository root:

```sh
source hack/dev-env.sh
./hack/kind/setup.sh
./hack/kind/build-images.sh
make fmt-check vet lint generate-check build test helm-check
make test-api test-integration helm-test
```


`hack/dev-env.sh` and the fixture scripts default to persistent locations:

- Fixture state: `${XDG_STATE_HOME:-$HOME/.local/state}/bootc-volume-populator/fixture`.
- Go workspace/toolchain/module downloads: `${XDG_CACHE_HOME:-$HOME/.cache}/bootc-volume-populator/go`.
- Go build cache: `${XDG_CACHE_HOME:-$HOME/.cache}/bootc-volume-populator/go-build`.

Explicit `BOOTC_FIXTURE_STATE_DIR`, `GOPATH`, `GOMODCACHE` and `GOCACHE`
overrides are preserved. Make targets use the same Go cache defaults and pin
`GOTOOLCHAIN=go1.27.3`; replacing Fedora's system Go is unnecessary when its
Go launcher can obtain and run that toolchain. The state directory contains
kubeconfig credentials and installation metadata: keep it private and retain it
across reboots. `/tmp` is suitable only for disposable output, not fixture identity.

For an existing fixture, inspect Podman resources before running setup. If the
old `/tmp/bootc-fixture-tracer` directory still exists, preserve its entire contents
in the persistent state directory (only if the destination is absent), or explicitly
set `BOOTC_FIXTURE_STATE_DIR` to the old location temporarily. Changing the path
does not migrate containers or restore missing files. If local state is missing
but the cluster remains, recover its kubeconfig and existing installation identity
and rebuild image values without replacing the immutable Secret. Never blindly
rerun setup against retained resources or rotate the key to repair missing files.
Destructive recovery requires user approval; baseline tests remain mandatory.

Setup creates a random stable installation UUID and an immutable Secret with a
32-byte random `key` and UUID `keyId`. The chart never creates, changes or deletes
this Secret. The controller alone mounts it read-only; the worker never receives
it. Keep its namespace and installation ID across reinstall; don't reuse an
installation ID for another controller namespace. Protect the system namespace
from all tenant workloads and metadata mutation. Anonymous operation does not consume credential fingerprints. Selected
credentials use the keyed observations described below; key migration remains deferred; the retry extension compares authorized correction projections.

The chart deliberately has incomplete default values: stable installation ID,
existing key, digest-pinned controller/worker images and fixture/storage settings
must be supplied. `retryLimit` defaults to 3 and accepts nonnegative administrator overrides.
New records snapshot that limit per cycle and use the version-1 retry extension;
retained records without it preserve their original single-attempt semantics.
`resetImage` is a required digest-pinned output-only worker. The kind build
publishes the unified `cmd/bootc-volume-populator` image for both the controller
and reset roles; `hack/kind/build-images.sh` supplies that digest.
Automatic retries persist 30s/2m/5m deadlines (5m thereafter), and corrected
readable source/selected-credential projections can reopen terminal requests.
Metadata changes and remote tag movement do not reopen requests. The controller
polls only named selected Secrets; it adds no user Secret list/watch permission.
A retry waits for exact cessation and provider cleanup before charging a fresh
reservation, then resets partial output before conversion. Verified output is
never reset. Missing cessation or interrupted reset requires recovery.

All network preflight is restricted to the exact administrator fixture reference,
with no ambient credentials or redirects. HTTP is permitted only with the explicit
fixture flag, for the isolated registry. The fixture reference identifies the
published worker image as a deterministic simulated source; it is not a bootc
compatibility test. Tags resolve to the actual registry manifest's SHA-256, which
is frozen for the one attempt. Worker image authentication is separate from
source credentials.

`make lint` runs vet and pinned goimports checks; `.golangci.yml` is available for
additional developer linting but is not an executed golangci-lint gate. Generated
CRD/deepcopy/RBAC inventories come from Go markers. Helm splits generated RBAC
requirements into cluster observation/handoff and namespaced mutation rules.
The generated inventory is not an installation manifest.

## Permissions and retention

The controller needs cluster PVC/PV reads and patch/update for the library's
handoff, cluster pod/source/storage reads for its unmodified informers, and event
writes. It creates/deletes pods/PVCs and creates/updates request ConfigMaps only
inside its protected namespace, plus a leadership Lease. Explicit source Secret
reads require administrator-managed named grants; local Secret access supports
owned copies, the selected default and immutable-key validation. The worker service account has no RoleBinding. The controller
validates UID, namespace, installation, invocation and volume relationships
before trusting or deleting provider resources. A Lease, process mutex and
resourceVersion CAS protect serialized transitions.

Dynamic workers, scratch, primes and records have no Deployment ownerReference.
Helm uninstall leaves them, the immutable key, source CRD and populated PVCs.
Standard Helm `crds/` packaging installs the CRD but does not upgrade or delete
it; administrators must review/apply schema upgrades separately. No custom CRD
cleanup hooks are installed. Explicit namespace/cluster deletion is destructive
and is outside retention guarantees.

On terminal failure, the provider cleans identity-checked worker/scratch
resources but never deletes library-owned primes/PVs or removes library/storage
finalizers. Retained obligations are not reported as complete. Missing/conflicting
records or witnesses stop new writers; do not delete state to reset a budget.
Preserve verified output while binding is uncertain. Reinstall uses the same
values, installation ID and key. Inspect retained UIDs and actual PVC/PV claimRef
before any administrator recovery; this scaffold supplies no automatic migration
or key-rotation/reset procedure.

Tests retain the cluster/resources and collect bounded sanitized diagnostics in
`$BOOTC_FIXTURE_STATE_DIR/diagnostics` before any cleanup on failure. The baseline
Helm test covers install, upgrade, uninstall, existing output and record/key
retention, reinstall and a reader after reinstall. Active-attempt uninstall,
interrupted handoff, API-error integration and the full negative matrix remain
required broader evidence; unit checks alone do not prove those cluster paths.

## Verification status

On 2026-11-02, `make test-api test-integration helm-test` passed against the
isolated kind 1.35.0 CSI fixture: API rejection, real provider handoff, exact
persisted bytes after worker deletion, protected mutation denial, forged-success
repair on a failed request, Helm upgrade/uninstall/reinstall, retained key/state
and a post-reinstall reader. The final local formatting, vet/lint, generation,
build, race-unit and Helm-render gates also passed. See the story evidence file
for ordered commands/exits, thorough-review dispositions and remaining human acceptance.

The live test exposed and fixed a status race: a valid successful container
termination can arrive while the aggregate Pod phase is still Pending. The
controller now waits for terminal Pod phase before classifying the outcome.
Failed exploratory claims/primes remain retained for diagnosis; their budgets
were not reset to make the test pass. The successful claim is
`bootc-fixture-tenant/fixture-f876f37416d3-output` from the final post-review run.

Tested controller image digest:
`sha256:41a5999b29bf45c343b312ccb7b853c30b45f3fd28f9df060d6cdc00695a7a88`;
worker image digest:
`sha256:f11ba1993665e7e03f560d0c46259891027c59fb9ed344d2664f476f10fe0e23`.
These are local registry artifacts, not published release images. CI currently
runs local Go/generation checks only; cluster tests were administrator-run.
Unit fault injection does not substitute for every cluster recovery permutation.
No target-platform, real converter or VM boot evidence exists.

### Registry transport boundary

Only the isolated HTTP fixture registry is tested. The scratch-based controller
image has no CA certificate bundle; this tracer does not claim public HTTPS
registry support. Pod imagePullSecrets authenticate worker/controller image pulls
independently of application-level source credentials. Both authenticated fixture
resolution and worker verification are tested against the isolated Basic-auth
fixture endpoint; public token-service registries remain unsupported.

### Internal record compatibility extension

New reservations freeze optional `attempt.invocation = {image, serviceAccount,
storageClass, insecureRegistry?}` before creating resources. The optional transport
flag freezes the administrator-approved fixture HTTP setting. Credential-enabled
records also retain `input.credential.type`, selecting the expected mounted Docker
data key without storing credential bytes. This v1 internal extension changes no
BootcImage fields, budgets, UIDs or completion rules. Adoption and cleanup use
these accepted values even if controller configuration changes. Older verified
records remain valid completion evidence; an existing recorded worker may supply
its prior image/SA only after UID and full invocation/security checks. A legacy
unverified attempt lacking the extension requires recovery instead of guessing
an invocation or resetting its budget. Optional `failure.category` preserves a
validated worker failure category when its public reason maps to intervention.
Each integration invocation now creates uniquely named requests; lifecycle tests
reuse only their immediately preceding invocation's identities and tamper public
phase while uninstalled to prove the new observer repairs it.

Reinstall testing also exposed temporary API/authentication reads being mistaken
for invalid protected state. The observer now waits on transient read errors and
reports recovery-required only for validated state errors; regression tests and
the unchanged strict reinstall assertion passed with the final image above.

### Selected registry credentials (Story 1.3)

The fixture now authenticates both controller manifest resolution and worker
verification of the frozen manifest. Output remains simulated; this does not
prove private bootc conversion or target-platform support. The bounded fixture
adapter supports exact registry-authority Docker config entries with Basic auth
(`auth` or matching `username`/`password`) in either Kubernetes Docker Secret
format. Registry aliases, credential helpers, identity tokens and token-service
challenge flows are unsupported and fail safely. No ambient auth files or
credential redirects are used. HTTP is limited to explicitly configured fixture
registries; use TLS for any real credentials.

Administrators grant `get` on individually named explicit Secrets in the user
namespace. No user-namespace Secret list/watch access is required. The chart
does not create those grants by default, so uninstall/reinstall cannot repair
tenant RoleBindings that still name a previous controller ServiceAccount. Set
`authorizedSourceSecrets` to have the release own equivalent Role/RoleBindings
that always bind the current release ServiceAccount, or adapt the example below:

```yaml
apiVersion: rbac.authorization.k8s.io/v1
kind: Role
metadata:
  name: bootc-selected-credentials
  namespace: tenant
rules:
- apiGroups: [""]
  resources: [secrets]
  resourceNames: [registry-auth]
  verbs: [get]
---
apiVersion: rbac.authorization.k8s.io/v1
kind: RoleBinding
metadata:
  name: bootc-selected-credentials
  namespace: tenant
roleRef:
  apiGroup: rbac.authorization.k8s.io
  kind: Role
  name: bootc-selected-credentials
subjects:
- kind: ServiceAccount
  name: fixture-bootc
  namespace: bootc-fixture-system
```

All authorized datasource/PVC creators in that namespace may select the granted
Secrets. This is namespace authorization, not individual-creator authorization.
Tenant identities must have no workload or Secret mutation access in the
controller namespace. The chart's local Secret get/create/delete permissions
support selected defaults, key validation and request copies; no Secret
list/watch/update/patch permission or cluster-wide Secret permission is added.

`sourcePullSecretName` selects an optional mutable local default. Explicit
selection takes precedence and invalid selections never fall back. Every new
PVC reads the selected Secret afresh. Explicit credentials become an immutable,
request/attempt-owned copy of supported keys; later source rotation does not
change that copy. The default stays directly mounted read-only and is never
copied or deleted. Default rotation before startup or during use does not require
matching preflight content, replace the writer or reset the attempt budget.
Kubelet projection updates are asynchronous; actual authentication failures
still fail safely. Worker mounts contain no controller API token or fingerprint
key. Copy ownership is tied to the worker through the trusted record's attempt,
copy UID and worker UID; markers alone never authorize deletion.

Retain the administrator's immutable `credentialRevisionKeySecretName` Secret
across reinstall, including its UUID `keyId` and at least 32 random key bytes.
Startup verifies immutability and the mounted key against that named Secret.
Never put key bytes in chart values or command-line arguments. Keyed observations
use the shared v1 length-prefixed HMAC encoding, including absent versus empty
supported fields and Secret type, while excluding metadata. The key check detects
replacement even if the UUID is reused. Changed/missing key material requires
administrative restoration of the original key; do not delete records, remove
prime witnesses or reset budgets to recover. Running and verified evidence is
preserved. Controller startup still requires the retained key; an already-running
controller preserves accepted completion evidence even when a key mismatch is
detected. This does not permit keyless startup. Copy deletion may remain pending
until the original key is restored. Automated key migration and general
corrective-input reopening remain deferred; this fixture still requires
`retryLimit=0`.

Rebuild fixture images before testing changed binaries, then run:

```sh
make test-credentials
```

The isolated matrix uses generated test credentials and a bounded fixture
registry, rotates the actual registry password after observing its projected update,
and exercises both formats, explicit/default/anonymous selection, denied,
missing and invalid references, source rotation, controller restart, PV handoff,
owned-copy cleanup and canary checks. It restores the ordinary fixture controller
configuration on exit and retains isolated resources for inspection. Required
unit tests cover exact HMAC vectors, metadata exclusion, key replacement, copy
recovery/ownership and reading rotated mounted defaults. Failure diagnostics must
never include Secret JSON or raw registry errors.

If the controller stops after accepting explicit input but before creating its
credential copy, and the source Secret then rotates, recovery cannot reconstruct
the accepted bytes. Restore the accepted contents on the same source Secret UID
(or restore the original retained identity); recreating a same-named Secret with
a new UID does not recover that identity. Otherwise abandon the request under
the existing retained-storage rules. Do not reset its budget or delete trusted
records or retained prime/PV evidence to force a retry.

## Story 1.6 verification

`make test-retries` exercises the real dedicated kind controller with a transient
registry refusal, persisted backoff across restart, four-attempt exhaustion,
metadata-only events and one corrected-input cycle. It restores fixture values
and retains scoped evidence and failure diagnostics. Fake-clock unit tests cover
zero/above-three limits without shortening the production schedule.

`make test-story16` requires `BOOTC_STORY16_VALUES`, a fresh
`BOOTC_STORY16_PREFIX` and `BOOTC_STORY16_EVIDENCE`. Upgrade the reviewed controller
and reset image values first. The etl7 harness deliberately interrupts fresh
appliance requests, waits for positive cessation and cleanup, seeds recognizable
partial prefix/tail bytes in that same retained test prime, corrects the source
to the smaller image, and checks reset evidence, independent verification, exact
handoff, cleared tail and external consumer boot for Block/Filesystem and
Immediate/WFFC. Seeded bytes are explicit test fixtures, not converter-produced
artifacts. Target results remain unverified until this suite actually passes.

Credential matrix waits default to 300 seconds. On a retained fixture with a large reconciliation backlog, set `BOOTC_CREDENTIAL_TIMEOUT_SECONDS=900` (allowed range 30–1800) for `make test-credentials` or `make test-retries`. This changes only the bounded observation deadline; all identity, result, credential and cleanup assertions remain required. Registry projection retains its separate 150-second deadline.

The shared handoff/phase wait defaults to 240 seconds and accepts `BOOTC_FIXTURE_WAIT_SECONDS=900` for the same retained-fixture backlog (range 30–1800). It uses an elapsed-time deadline and retains all result assertions and failure diagnostics.

Story 1.6 target runs default to all five cases. Set `BOOTC_STORY16_CASES`
to a comma-separated subset of `block-immediate`, `filesystem-immediate`,
`block-wffc`, `filesystem-wffc`, and `interrupted-reset` to run selected fresh
cases. `result.json` records the selected names/count and reports `matrixPassed`
only when all five cases pass in that run; partial runs require separately retained
evidence for omitted cases. The tail probe checks Filesystem backing-file length
against trusted verified `outputBytes`, then scans every byte after the verified
artifact through output capacity for zeros in both modes, preserving the artifact's
backup GPT.

The retry harness also uses `BOOTC_FIXTURE_WAIT_SECONDS` for initial admission (default 120 seconds). Its exhaustion observation defaults to 900 seconds and accepts `BOOTC_RETRY_WAIT_SECONDS=1800` (range 30–3600). These are harness observation bounds; persisted retry delays and attempt-count assertions do not change.

## Safe diagnostic regression

See [diagnostics](diagnostics.md) for original-PVC annotations/events, remediation,
retry timing and runtime observability limits. After rebuilding fixture images,
`make test-diagnostics` runs preflight failure, forged-readiness repair, stale-field
removal, event idempotency, verified handoff, credential canary checks and a
separate restricted Pod reading all persisted simulated bytes. Evidence is kept
under `$BOOTC_FIXTURE_STATE_DIR/diagnostics-*`. This is simulated conversion only.
