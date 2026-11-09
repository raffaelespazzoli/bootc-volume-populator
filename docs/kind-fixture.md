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
setup. Review `hack/kind/setup.sh` and execute it explicitly before deployment.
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

From the repository root, after administrator approval/setup ownership is
settled:

```sh
export BOOTC_FIXTURE_STATE_DIR=/tmp/bootc-fixture-tracer
# Optional writable cache locations for a restricted workstation:
export GOPATH=/tmp/bootc-go GOMODCACHE=/tmp/bootc-gomod GOCACHE=/tmp/bootc-gocache
./hack/kind/setup.sh
./hack/kind/build-images.sh
make fmt-check vet lint generate-check build test helm-check
make test-api test-integration helm-test
```

Setup creates a random stable installation UUID and an immutable Secret with a
32-byte random `key` and UUID `keyId`. The chart never creates, changes or deletes
this Secret. The controller alone mounts it read-only; the worker never receives
it. Keep its namespace and installation ID across reinstall; don't reuse an
installation ID for another controller namespace. Protect the system namespace
from all tenant workloads and metadata mutation. Anonymous operation does not consume credential fingerprints. Selected
credentials use the keyed observations described below; key migration and
corrective-input reopening remain deferred.

The chart deliberately has incomplete default values: stable installation ID,
existing key, digest-pinned controller/worker images and fixture/storage settings
must be supplied. `retryLimit` remains 3 by default for the shared configuration
contract; this tracer requires an explicit value of 0 and rejects other values
at startup. No automatic retry or corrective-input reopening is implemented;
failed requests retain their consumed reservation and require intervention.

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
namespace. No user-namespace Secret list/watch access is required. For example,
adapt the namespace, name and controller service account to the installation:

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
