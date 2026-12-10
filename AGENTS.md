# graphify

- When the user types `/graphify`, load the installed graphify skill before doing anything else.
- Installed skill: `/home/rspazzol/.agents/skills/graphify/SKILL.md`.

<!-- bmad:context -->
<!-- Verified 2026-11-01 against the working tree; no Git commit exists.
Managed by bmad-project-context. -->

## Orientation

Bootc Volume Populator prepares a bootable raw-disk PVC from a bootc image.
Use Go, Kubebuilder, lib-volume-populator provider callbacks, and Helm.
Implementation and test tooling have not yet been scaffolded.
Planning lives under `_bmad-output/initiative-bootc-volume-populator/`.

## Policy

- Follow the PRD and adopted architecture decisions AD-1 through AD-18;
  preserve explicitly deferred decisions and prototype gates.
- Keep the product boundary at the populated PVC: do not manage consumer VM
  lifecycle, install virtualization, or publish user output disks externally.
  AD-18 adopts disposable worker VMs and Quay publication of their OS appliance.
- Privilege placement (AD-4, amended 2026-12-03): forbid privileged containers,
  host namespaces, hostPath mounts and node block-device access for tenant
  namespaces and for the long-lived controller. Operator-owned conversion
  workers in the protected controller namespace may use privileged execution,
  justified hostPath/devices and nested builder containers when the measured
  profile is recorded; never grant workers a controller API token. Root inside
  an isolated guest remains allowed. Require reviewed justification for each
  elevated capability beyond that scope.
- Never expose credentials through logs, events, annotations or disk output.
- Pin dependencies, toolchains and deployed artifacts; pin the worker image
  by digest. Treat architecture version baselines as unverified until tested.
- Run required checks before committing implementation changes; commit only
  after they pass. Report blocked or skipped checks explicitly.

## Where things are

- For requirements and acceptance criteria, read
  `_bmad-output/initiative-bootc-volume-populator/prd-bootc-volume-populator/prd-bootc-volume-populator.md`.
- For implementation, API, security, storage or chart changes, read
  `_bmad-output/initiative-bootc-volume-populator/architecture-bootc-volume-populator/architecture-bootc-volume-populator.md`
  and its sibling `technical-design-bootc-volume-populator.md`.
- Treat the architecture's structural seed as planned layout, not existing code.
- Resolve conflicts between adopted decisions and proposed implementation
  explicitly; do not silently alter the product contract.

## Running and verifying

### Standing authorization for development environment preparation

- Before baseline tests, agents may prepare the pinned Go toolchain, writable
  caches, and the dedicated `bootc-fixture-tracer` kind cluster and
  `bootc-fixture-registry` Podman registry, including fixture storage setup,
  image rebuilds and baseline reruns. This is standing user authorization;
  no separate confirmation is required for routine preparation.
- Source `hack/dev-env.sh` from the repository root for persistent fixture state
  and caches. Honor explicit environment overrides. Inspect existing resources
  before recovery; preserve credentials, installation identity and retained data.
- Ask before destructive recovery, deleting/replacing existing infrastructure,
  rotating credentials or modifying unrelated clusters. Sandbox controls still apply.
- Environment preparation does not waive the clean-start gate or any test gate.
  Actual baseline test failures still block story development; repairing product
  failures requires separate authorization.


- Test code is Go only (plus minimal shell for cluster/registry setup and
  image builds); do not add Python. Unit tests run via `make test`; kind
  integration logic lives in Go under `test/e2e` (build tag `e2e`).
  Verify targets before documenting their invocation; do not present
  nonexistent commands as working.
- Require unit tests for changed behavior, including validation, credential
  selection, retry budgets, attempt isolation and completion decisions.
- Require integration tests on kind using the real controller, worker test
  fixture and a storage provisioner that exercises PVC-prime/PV handoff.
  Cover success, failures, restarts, concurrency, cleanup and denied access.
- Use envtest where API-server behavior matters; it supplements unit and kind
  tests and does not prove scheduling, storage provisioning or worker execution.
- Use bounded waits and isolated test resources; collect diagnostics before
  cleanup. Distinguish simulated conversion from real converter validation.
- Require Helm lint/render checks with default and representative overrides,
  plus kind install, upgrade, uninstall and reinstall/adoption tests.
- Real conversion, storage compatibility and least privilege on the target
  cluster (etl7) are validated manually by the project owner, who accepts
  that risk. Keep no target-cluster test code in the repository; CI gates
  are Go unit tests, the Go kind suite and Helm checks. Passing kind tests
  does not establish target-platform support.

## Conventions that differ from defaults

- Go: use gofmt/goimports, idiomatic names, documented exported APIs,
  context propagation, explicit error handling and small consumer-owned
  interfaces. Keep business decisions independently testable.
- Go errors: every non-nil error must be logged with `diag.Error` /
  `diag.Note` (or `klog.ErrorS`) before mapping to a closed reason,
  returning, retrying, or continuing. Prefer `diag.Error(err, msg, keys...)`
  (logs, returns `err` unchanged). Use `diag.Note` when inventing a closed
  reason with no underlying error. `RetryScheduled` / `CleanupPending` may
  skip a second library-boundary log after the failure was already logged
  and persisted. Never log credentials, tokens, Secret bodies, or auth
  headers. See `.cursor/rules/go-error-logging.mdc`.
- Kubebuilder: edit API types and markers, then regenerate deepcopy, CRD and
  RBAC artifacts; do not hand-edit generated output. Keep reconciliation
  idempotent, restart-safe and conflict-aware.
- Use lib-volume-populator ProviderFunctionConfig with PopulateFn,
  PopulateCompleteFn and PopulateCleanupFn. Verify APIs against the pinned
  release; let the library own prime provisioning and PV handoff.
  Do not add a competing population controller.
- Use Forklift's vsphere-copy-offload-populator as a controller/worker
  separation reference; do not import its VMware/XCOPY-specific contracts.
- Preserve BootcImage v1alpha1 in group
  bootc-volume-populator.redhat-cop.com, plural bootcimages.
  V1 spec has only required image. Registry auth uses install-default
  sourcePullSecretName, or anonymous when unset (no tenant pullSecretRef).
- Keep datasource and original PVC in the same user namespace, outside the
  library's controller/working namespace. Place worker, output prime and
  request-owned scratch PVC in the controller namespace.
- Current product path follows AD-18 / appliance contracts unless a later AD
  adopts Story 1.17's spike: run conversion in the request-scoped worker, not
  the controller process. Story 1.17 may evaluate a privileged controller-ns
  nested `bootc-image-builder` Pod writing raw to the PVC prime; do not treat
  that spike as the default until architecture adopts it.
- Use the configured local default Secret (sourcePullSecretName), or
  anonymous access if none is configured. Re-read the default Secret on
  every preflight; invalid defaults fail without falling back to anonymous.
  Separate source authentication from imagePullSecrets.
- Give workers no controller identity or API token. Mount only authorized
  scratch, output and read-only credentials; protect the controller namespace
  against tenant workload creation or mutation.
- Bind requests to original PVC namespace/UID and attempts to fresh worker
  UIDs. Freeze resolved digest and credential consumption per attempt;
  permit one writer and reject stale results or cleanup.
- Controller preflight authenticates, resolves the digest and validates
  supported storage/capacity policy. Respect WaitForFirstConsumer scheduling;
  do not assume compressed image size proves sufficient capacity.
- Report phase, stage, reason, retryability and attempt through original-PVC
  annotations/events. Preserve unrelated metadata; do not write PVC binding
  status or shared datasource population status.
- Verify persisted raw output before provider completion. Report succeeded
  only after the original PVC binds to the expected PV and matching claim UID.
  Retain trusted completion evidence through handoff and final reporting;
  user-editable annotations alone are not proof.
- Apply AD-13: three retries after the initial attempt, delayed 30 seconds,
  2 minutes and 5 minutes. Persist budget and timing across restarts; failed
  preflight consumes budget. Apply specified corrective-input reopening
  rules; never reopen successful requests.
- Clean owned temporary trust copies and scratch on normal completion and
  abandonment, with retries after API errors; do not depend solely on the
  library's successful cleanup callback. Preserve original/default Secrets
  and completed output.
- Apply AD-11 uninstall retention to dynamic workers, scratch, primes and
  request-owned trust copies. Use stable installation/request/attempt markers
  with ownership validation, not Deployment ownership that triggers deletion.
  Resume adoption and cleanup after reinstall.
- Helm: use standard chart structure, documented typed lowerCamelCase values,
  values.schema.json, release-aware names, standard labels, stable selectors,
  configurable resources and explicit least-privilege RBAC/service accounts.
- Keep generated CRDs consistent with Go APIs. Follow selected Helm packaging
  defaults for CRD lifecycle; document and test upgrade/removal behavior.
  Do not introduce custom CRD preservation/deletion hooks.
- Resolve deferred R2-3 before independent recovery/worker implementation and
  R2-4 before cancellation/failure cleanup implementation. Do not invent
  trusted state storage or failed-prime/PV/finalizer ownership.
- Converter support rests on the owner's manual target-cluster validation;
  reopen the adopted converter direction if it cannot satisfy the security gate.

<!-- /bmad:context -->
