---
id: 1
type: story
title: "Deploy the kind fixture tracer"
parent: epic-prove-population-path
covers: [R1, R3, R5, R7, R8, R9, R11]
after: []
hitl: true
risk: high
---

# Deploy the kind fixture tracer

## Description

Create the pinned Go/Kubebuilder and unchanged lib-volume-populator baseline, generated two-field BootcImage API, minimal Helm chart and deterministic separate fixture worker. Own initial kind/storage setup, stable installation identity and administrator-provided retained fingerprint-key provisioning (human setup). Bound this tracer to one fixed anonymous image fixture, one known kind storage configuration and one attempt (explicit demo retryLimit=0); other paths fail closed. Establish exclusive controller-namespace access and deny tenant workload/record mutation before trusting records, witnesses or outcomes. Implement the shared v1 record/result/ownership contracts needed for that successful request, registry digest preflight, scratch/prime isolation, trusted verified fixture output, library handoff, expected PV/claim-UID binding and success cleanup. The demo shows a user-namespace source/PVC populated by controller-namespace resources; all output is explicitly simulated. Reject unsupported paths safely. Establish reproducible formatting, vet/lint, generation, build, unit, kind and Helm lint/render checks and only the protocol fixtures required by this path and its negative completion checks. Story 3 owns credential/content-fingerprint matrices, story 5 storage variations, story 6 retry/recovery transitions, story 8 full diagnostic vocabulary and story 9 full chart configuration/lifecycle matrices; the closing suite consolidates their protocol coverage. No unsupported path is reported as supported.

## Requirements

Verify: From a clean checkout run the documented baseline checks and kind demo: the real controller launches a separate fixture worker, persisted fixture bytes survive worker exit, and only the matching original claim becomes succeeded after handoff. Tenant attempts to mutate protected workloads/records are denied; invalid references, forged success annotations, wrong worker identity and malformed outcomes never authorize completion. Record commands and exits; provision setup through the documented human steps.

## References

- parent — _bmad-output/initiative-bootc-volume-populator/tickets/epic-prove-population-path/epic-prove-population-path.md

## Agent Record

### Agent and baseline
Codex (GPT-6 family; exact deployment identifier unavailable), with delegated implementation and four independent review lenses. Canonical baseline and final HEAD: `7ae42d1426d8bdb52f9481f2617d61c055057077`. User separately authorized only the earlier workflow-snapshot commit. No implementation commit or push occurred.

### Implementation summary
Delivered the bounded anonymous simulated fixture tracer: generated BootcImage API/CRD/RBAC, digest preflight, protected request records and prime witness, strict outcomes, separate nonroot worker, unchanged provider library handoff, matching-PV/claim-UID success, ownership-checked cleanup, Helm chart, pinned tooling and isolated kind harness. Fresh requests prove persisted bytes after worker removal; reinstall repairs public phase from retained trusted evidence without a new attempt.

### Files changed
Inventory relative to the canonical baseline (A = added, M = modified). No deleted files.

- A: `.dockerignore`
- A: `.github/workflows/ci.yml`
- A: `.golangci.yml`
- A: `Dockerfile`
- A: `Dockerfile.fixture`
- A: `Makefile`
- A: `PROJECT`
- A: `README.md`
- A: `_bmad-output/initiative-bootc-volume-populator/sprint-status.yaml`
- A: `_bmad-output/initiative-bootc-volume-populator/tickets/epic-prove-population-path/tickets/story-deploy-the-kind-fixture-tracer-evidence.md`
- A: `_bmad-output/initiative-bootc-volume-populator/tickets/epic-prove-population-path/tickets/story-deploy-the-kind-fixture-tracer-plan.md`
- A: `_bmad-output/initiative-bootc-volume-populator/tickets/epic-prove-population-path/tickets/story-deploy-the-kind-fixture-tracer.md`
- A: `api/v1alpha1/bootcimage_types.go`
- A: `api/v1alpha1/doc.go`
- A: `api/v1alpha1/zz_generated.deepcopy.go`
- A: `charts/bootc-volume-populator/Chart.yaml`
- A: `charts/bootc-volume-populator/crds/bootc-volume-populator.redhat-cop.com_bootcimages.yaml`
- A: `charts/bootc-volume-populator/templates/_helpers.tpl`
- A: `charts/bootc-volume-populator/templates/controller.yaml`
- A: `charts/bootc-volume-populator/templates/populator.yaml`
- A: `charts/bootc-volume-populator/templates/rbac.yaml`
- A: `charts/bootc-volume-populator/values.schema.json`
- A: `charts/bootc-volume-populator/values.yaml`
- A: `cmd/controller/main.go`
- A: `cmd/fixture-worker/main.go`
- A: `config/crd/bases/bootc-volume-populator.redhat-cop.com_bootcimages.yaml`
- A: `config/rbac/role.yaml`
- A: `docs/kind-fixture.md`
- A: `go.mod`
- A: `go.sum`
- A: `hack/generate-check.sh`
- A: `hack/kind/build-images.sh`
- A: `hack/kind/setup-storage.sh`
- A: `hack/kind/setup.sh`
- A: `hack/kind/storage.yaml`
- A: `hack/test-format-gates.sh`
- A: `hack/tools.sh`
- A: `internal/fixture/output.go`
- A: `internal/fixture/output_test.go`
- A: `internal/protocol/outcome.go`
- A: `internal/protocol/outcome_test.go`
- A: `internal/provider/observer.go`
- A: `internal/provider/provider.go`
- A: `internal/provider/provider_test.go`
- A: `internal/provider/rbac.go`
- A: `internal/provider/recovery.go`
- A: `internal/provider/review_test.go`
- A: `internal/source/digest.go`
- A: `internal/source/reference.go`
- A: `internal/source/reference_test.go`
- A: `internal/state/record.go`
- A: `internal/state/record_test.go`
- A: `internal/state/store.go`
- A: `internal/state/store_test.go`
- A: `internal/worker/pod.go`
- A: `internal/worker/pod_test.go`
- A: `test/helm/lifecycle.sh`
- A: `test/helm/render.sh`
- A: `test/integration/api.sh`
- A: `test/integration/common.sh`
- A: `test/integration/run.sh`
- A: `testdata/protocol/category.invalid.json`
- A: `testdata/protocol/duplicate.invalid.json`
- A: `testdata/protocol/failure-ConversionFailed.json`
- A: `testdata/protocol/failure-CredentialRejected.json`
- A: `testdata/protocol/failure-InsufficientCapacity.json`
- A: `testdata/protocol/failure-InternalError.json`
- A: `testdata/protocol/failure-OutputVerificationFailed.json`
- A: `testdata/protocol/failure-RegistryUnavailable.json`
- A: `testdata/protocol/failure-StorageUnavailable.json`
- A: `testdata/protocol/failure-UnsupportedConfiguration.json`
- A: `testdata/protocol/oversized.invalid.json`
- A: `testdata/protocol/stage.invalid.json`
- A: `testdata/protocol/success.json`
- A: `testdata/protocol/truncated.invalid.json`
- A: `testdata/protocol/version.invalid.json`
- M: `_bmad-output/initiative-bootc-volume-populator/architecture-bootc-volume-populator/shared-contracts-v1.md`

### Decisions and deviations
Approved intent is unchanged. Apply adopted AD-14–AD-17 and shared v1 contracts; optional internal invocation/failure-category extensions freeze accepted worker configuration and preserve diagnostics without adding API fields. Explicit demo retryLimit=0; chart default 3 remains unsupported at runtime until later stories. Only one anonymous HTTP registry fixture and 1Gi/RWO CSI configuration are supported. Lint uses vet and pinned goimports; no golangci-lint execution is claimed.

Go 1.27.3 and unchanged library v3.2.0 verified. Kubebuilder 4.16.0 checksum/version and isolated project-edit passed; stock-init dependency update timed out. Library-aligned Kubernetes .35/controller-gen .20 were retained explicitly. Local-path storage bypassed the datasource, so authorized isolated setup uses pinned CSI hostpath administrator infrastructure in a separate namespace. Its privileges are not granted to product workloads. Live tests exposed Pod-phase convergence and temporary API-read diagnostic errors; focused regressions cover the corrections.

### Baseline and final verification
Exact commands, ordering, exits and prior failures are retained in the sibling evidence file. Baseline BMAD tooling passed 243 tests and 87 subtests; product suites were not present at baseline. After the last review fix, `make fmt-check vet lint generate-check build test helm-check` passed (including all six race-enabled package suites, formatter-failure regression, generation consistency and chart checks). Images were then rebuilt and `make test-api test-integration helm-test` passed against the isolated kind cluster: API admission, real library/controller/worker/storage handoff, persisted-byte readers after worker removal, denied tenant mutations, forged-success repair on invalid requests, install/upgrade/uninstall/reinstall, retained identity/state/output and restored success with one attempt. No target-platform conversion or boot validation is claimed. CI currently runs local checks; deployment tests were run through this authorized session.

### Review findings and dispositions
All four requested lenses ran on the actual implementation diff: blind hunter, edge-case hunter, verification gap and intent alignment. The plan retains individual verdicts/routes for 23 observations, including duplicates. Localized fixes address worker pull credentials, scratch replacement, resource create/record-write gaps, verified deletion cleanup, no-op state writes, failure classification, invalid-record diagnostics, frozen invocation, digest verification, disappeared workers and stronger reinstall proof. A final live failure drove a regression distinguishing temporary API-read failures from corrupt trusted state. All fixes passed final checks. The HTTP-only trust-store limitation is documented; broader active-uninstall/retry matrices remain explicit later-story scope. No unresolved in-scope finding remains.

### Risks, blockers and deferred work
No remaining gate blocks this bounded tracer. It emits simulated deterministic bytes, not a bootable converted disk. Public HTTPS registry support, private credentials, broader storage/retry/recovery/lifecycle matrices, real converter feasibility, OpenShift/Virtualization least-privilege and VM-boot evidence remain deferred. Unit-injected API/ownership failures do not prove every cluster failure permutation. The isolated cluster, registry, retained key/identity, successful outputs and failed exploratory resources remain available for inspection; existing vco clusters were not modified.

### Completion notes
Built and verified for user acceptance; not marked done and the epic remains open. All implementation, test and planning changes are **uncommitted; awaiting user review and commit**. No push. Plan status is authoritative; sprint-status.yaml is a validated derived mirror. Review the sibling plan/evidence and `docs/kind-fixture.md` before committing.
