---
title: 'CI/CD pipeline: gates, docs site and semver release'
type: chore
ticket: ''
created: '2026-12-11'
status: built
baseline_revision: '780d77a0ff8ccb1771a4445e6b4191c7bab4a552'
route: full
route_source: pinned
risk: high
review: quick
review_source: pinned
lenses_ran: [quick]
review_loop_iteration: 0
context:
  - _bmad/custom/bmad-build.toml
  - AGENTS.md
  - docs/kind-fixture.md
---

<frozen-after-approval reason="human-owned intent — do not modify unless human renegotiates">

## Intent

**Problem:** CI runs only Go unit/static checks; Helm checks, the kind suite, docs publication and releases are manual, and nothing turns a semver tag into published artifacts.

**Approach:** Model github.com/raffaelespazzoli/soteria (`ci.yml`, `docs.yml`, `release.yml`): one reusable gates workflow (build+unit, Helm chart test, full kind e2e) called by CI on every PR/push to `master` and by the release on `v*` tags; MkDocs Material docs built strictly on PRs and deployed to `gh-pages`; the release pushes the amd64 controller image to quay, publishes a digest-pinned chart index and docs on `gh-pages`, and creates a GitHub Release.

**Success signal:** a PR runs gates green on GitHub; a `v0.1.0-rc1` tag produces a quay image, a chart in `https://raffaelespazzoli.github.io/bootc-volume-populator/index.yaml`, the docs site, and a prerelease.

**Decisions (user, 2026-12-10/11):** full kind suite on every PR and before release; MkDocs Material for all of `docs/`, pip only in CI; quay.io/raffaelespazzoli with `REGISTRY_USERNAME`/`REGISTRY_PASSWORD` secrets; chart via Helm repo index on `gh-pages`; one plan for all three goals. **Platforms: linux/amd64 only** (2026-12-11), because the default converter worker digest is amd64-only; no QEMU, no multi-arch builds. **Docker-path proof on GitHub** (2026-12-11): local evidence uses the Podman fixture; the first PR run on GitHub proves the Docker path, and any CI-only fix is a follow-up pass.

## Boundaries & Constraints

**Always:** pin every action by commit SHA (version in a trailing comment) and every tool by version + checksum; Go version from `go.mod`/`GOTOOLCHAIN`; least-privilege `permissions:` per job (`contents: read` default, `contents: write` only for gh-pages/release jobs); never echo, upload or annotate credentials or the kubeconfig; upload only `diagnostics-e2e-*` on failure; prerelease (`-suffix`) tags never move `latest`; local Podman workflow keeps working unchanged by default.

**Never:** no target-cluster (etl7) jobs; no Python in repo code (pip only installs MkDocs in CI); no changes to product controller/worker behavior; no publication of the fixture image; no agent commits or pushes; no custom CRD hooks; do not touch tickets 1.18–1.20 (worker/SCC work).

## I/O & Edge-Case Matrix

| ID | Scenario | Input / State | Expected Output / Behavior | Error Handling |
|----|----------|--------------|---------------------------|----------------|
| G-1 | PR touches Go/chart | pull_request to master | build-test, helm-chart, kind-e2e run; required to pass | failure uploads diagnostics artifact |
| G-2 | PR touches only docs | `docs/**`, `mkdocs.yml` | ci.yml skipped; docs.yml strict build | strict warning fails job |
| R-1 | Full release | tag `v1.2.3` | gates → image `:1.2.3` + `:latest` → chart 1.2.3 with controller digest → docs → Release | any gate failure stops all publication |
| R-2 | Prerelease | tag `v1.2.3-rc1` | image `:1.2.3-rc1` only, Release marked prerelease | — |
| R-3 | Bad tag | `v1.2` or `vfoo` | validate fails, nothing published | `::error::` with tag name |
| R-4 | Re-run same tag | release rerun | chart index merged, not duplicated | quay overwrite of same tag allowed |

</frozen-after-approval>

## Code Map

- `.github/workflows/ci.yml` -- today one job `go` (`make fmt-check vet lint generate-check build test`); becomes a caller of the gates workflow.
- `hack/kind/setup.sh` -- hardcodes `KIND_EXPERIMENTAL_PROVIDER=podman` (l.4), `podman container exists` (l.11), `podman run/exec/inspect` (l.24-27); requires kind `v0.31.0` (l.12); fetches CRD with sha256 (l.37-38).
- `hack/kind/build-images.sh` -- `podman build`/`push --tls-verify=false --digestfile` (l.14-17); binaries built for host arch into `$state_dir/bin`.
- `hack/kind/registry-service.sh:10` -- `podman inspect` template already tool-neutral.
- `test/e2e/cleanup_test.go:182-188` -- `buildHoldImage` reads `BOOTC_CONTAINER_TOOL` but uses podman-only `--tls-verify`/`--digestfile`.
- `test/e2e/env_test.go:103-109`, `test/e2e/lifecycle_test.go:44-47` -- require Secret `bootc-revision-key`; retired (`internal/command/controller.go:72` flag "retired"; setup stopped creating it in b6a5d82). Fresh CI cluster fails here.
- `Dockerfile` -- `ubi-minimal:9.6` by tag (index digest `sha256:34880b64…48b7` covers amd64/arm64/ppc64le/s390x); copies prebuilt `bin/bootc-volume-populator`.
- `Makefile` -- `images` uses podman directly; `test-e2e`, `helm-check` targets exist.
- `charts/bootc-volume-populator/Chart.yaml` (version/appVersion 0.1.0), `values.yaml` (`controller.image: ""`; worker default `image-builder-cli@sha256:bbdd6df2…` is a single **amd64** manifest).
- `docs/` -- 17 md + 453 static files; strict blockers: out-of-tree links `vm-worker-feasibility.md:3,16`, `story-1.5-evidence.md:182`, `vm-interruption-retry.md:36` (two targets missing); stray `story-1.13-resume-evidence/__pycache__/*.pyc`; mermaid fence in `vm-worker-feasibility.md:20`.
- Action pins (latest releases): checkout v7.0.1 `3d3c42e5…`, setup-go v7.1.0 `d8cbb804…`, setup-python v7.1.0 `6d4fd22b…`, upload-artifact v7.0.2 `cf430e03…`, download-artifact v8.0.2 `90008…`, azure/setup-helm v5.1.0 `2f5e7bc6…`, setup-qemu v4.4.0 `99012661…`, setup-buildx v4.4.1 `f87e5991…`, login v4.8.0 `8aa5831f…`, build-push v7.4.0 `c3c9e263…`, peaceiris/actions-gh-pages v4.1.0 `84c30a85…`, softprops/action-gh-release v3.0.5 `88b78393…` (resolve full SHAs with `gh api repos/<r>/commits/<tag>`).

## Tasks & Acceptance

**Execution:**
- [x] `hack/kind/setup.sh`, `build-images.sh`, `registry-service.sh` -- route through `tool=${BOOTC_CONTAINER_TOOL:-podman}`; set kind podman provider only for podman; docker push path gets digest via `docker buildx build --push --metadata-file` (or registry API); keep podman behavior identical.
- [x] `test/e2e/cleanup_test.go` -- tool-specific build/push flags; digest via registry manifest HEAD on `localhost:5001` so it works for both tools.
- [x] `test/e2e/env_test.go`, `lifecycle_test.go`, `docs/kind-fixture.md` -- drop retired `bootc-revision-key` prerequisite and docs claim.
- [x] `Dockerfile`, `Makefile` -- pin ubi-minimal by index digest; `CONTAINER_TOOL ?= podman` in `images`; binaries stay `GOOS=linux GOARCH=amd64`.
- [x] `.github/workflows/gates.yml` (new, `workflow_call`) -- jobs `build-test`, `helm-chart` (pinned Helm v4.2.2), `kind-e2e` (needs both; installs kind v0.31.0 + kubectl by checksum; `BOOTC_CONTAINER_TOOL=docker`, state dir under `runner.temp`; `setup.sh` → `build-images.sh` → `make test-e2e`; upload diagnostics on failure; timeout 120m).
- [x] `.github/workflows/ci.yml` -- PR + push to `master`, `paths-ignore` docs; concurrency cancel-in-progress; calls gates; `images` job builds the linux/amd64 controller image with buildx (GHA cache), no push.
- [x] `mkdocs.yml`, `requirements-docs.txt` (exact pins + hashes via `uv pip compile --generate-hashes`), `docs/index.md`, docs link fixes, delete `.pyc` -- strict build passes locally.
- [x] `.github/workflows/docs.yml` -- strict build on PRs touching docs; deploy to `gh-pages` (`keep_files: true`, concurrency `gh-pages`) on push to master.
- [x] `.github/workflows/release.yml` -- `validate` → gates → `publish-image` (buildx push, capture digest, `latest` only for non-prerelease) → `helm` (stamp version/appVersion/`controller.image@digest`, lint + template with required values, package, merge index on gh-pages) → `docs` → `github-release` (generated notes, chart tgz, `image-digest.txt`).
- [x] `README.md`, `docs/kind-fixture.md` -- document Docker/Podman setup, CI lanes, release procedure and one-time prerequisites (quay repo + secrets, Pages from `gh-pages`).

**Acceptance Criteria:**
- G-1: WHEN the gates workflow runs on a GitHub ubuntu-24.04 runner with `BOOTC_CONTAINER_TOOL=docker`, `setup.sh`, `build-images.sh` and `make test-e2e` shall pass (proven by the first PR run, not locally).
- G-1: WHEN the tool is unset, the existing Podman fixture shall keep passing `make test-e2e`.
- G-2: WHEN `mkdocs build --strict` runs, it shall exit 0 with all of `docs/` published.
- R-1: WHEN the release completes, the chart's `controller.image` shall equal the pushed image's digest reference.
- R-3: WHEN the tag is not `v<major>.<minor>.<patch>[-suffix]`, the release shall publish nothing.
- WHEN `actionlint` runs over `.github/workflows`, it shall report no errors, and every `uses:` shall be a 40-char SHA.

## Implementation Notes

Build run 2026-12-11. Starting revision `6308298cf1d1eb5832710d85e3b45883f419dd24` (clean `git status --porcelain=v1 --untracked-files=all`). Plan `baseline_revision` stays `780d77a0ff8ccb1771a4445e6b4191c7bab4a552`; the only delta is this plan and the sprint mirror. Policies in `_bmad/custom/bmad-build.toml`: no agent commits or pushes; ordered gates; final unit, kind, and Helm deployment suites before `built`; story Agent Record not applicable (no ticket); sprint-status.yaml updated at the end of the attempt.

Fixture inspected, not recreated: cluster `bootc-fixture-tracer` Ready (kindest node v1.35.0), registry `bootc-fixture-registry` up, kubeconfig and installation id retained. Local `kind` CLI is v0.33.0; `hack/kind/setup.sh` still requires v0.31.0 and was not rerun. Controller/Dockerfile last changed before the 2026-12-10 19:11 image build, so images were not rebuilt for this baseline. `make helm-check` is the chart render suite. There is no separate `helm-test` target; chart install/upgrade/uninstall/reinstall is `TestHelmUpgradeUninstallReinstallAdopts` inside `make test-e2e`.

Implementation ([Implement CI/CD pipeline](fe829a8c-f84d-49a7-9600-f47cc8166c30), 2026-12-11): all nine Execution tasks done. Implementer evidence (cwd repo root): `bash -n` on the three kind scripts exit 0; `make fmt-check vet lint generate-check build test helm-check` exit 0 (09:01:33–09:01:52); `make test-e2e` on the Podman fixture exit 0 (09:02:10–09:34:38, `ok` 1947.510s); `mkdocs build --strict` in a Python 3.12.16 venv exit 0; `actionlint@v1.7.12` exit 0; temp-copy chart stamp plus `helm repo index --merge` kept one entry per version and left git `controller.image: ""`. Diff `/tmp/bootc-cicd-impl-20261211.diff`.

Parent follow-up: removed `actions: write` from the CI, gates, kind and publish-image jobs because artifact upload and the Buildx GHA cache use the runner token, so only `contents: read`/`write` remain. After that edit, `actionlint@v1.7.12` exit 0 and the pin scan found no `uses:` without a 40-char SHA.

Matrix audit: G-1 local Podman path covered by `make test-e2e` (pass). The Docker path for G-1, the G-2 path filters, the R-1/R-2 publication and the R-4 rerun run only on GitHub; static coverage is actionlint plus the temp-copy index merge. Proof is the first PR run and the `v0.1.0-rc1` manual check. R-1 to R-3 tag validation uses the exact `release.yml` regex: `v1.2.3` is accepted as a release; `v1.2.3-rc1` and `v0.1.0-rc1` are accepted as prereleases; `v1.2`, `vfoo`, `v01.2.3`, `1.2.3` and `v1.2.3-` are rejected.

## Plan Change Log

## Review Triage Log

Quick lens ([Quick review of CI/CD diff](5b784515-b586-4cde-a313-864e061ae0f4)), iteration 0:

| # | Finding | Verdict | Evidence | Route |
|---|---------|---------|----------|-------|
| 1 | `build-images.sh` runs `docker buildx create --driver docker` on a fresh runner | high | Buildx cannot create `docker`-driver builders, and `kind-e2e` sets up no named builder, so G-1 on GitHub fails at image build | patch |
| 2 | Docker metadata digest may be a config or image digest | maybe-false | Classic-store `containerimage.digest` semantics are unverified. Fix #1 always uses the registry `Docker-Content-Digest`, so the question no longer matters | patch (folded into #1) |
| 3 | Shared repo-wide `gh-pages` concurrency group lets a docs push cancel a pending release `docs` job, skipping `github-release` | medium | GitHub keeps one pending job per group and cancels older pending jobs. Release `helm`→`docs` are already serialized by `needs` | patch |
| 4 | `docs/kind-fixture.md` still claims immutable-key validation, retention and Helm-test key coverage (l.222, 228, 239, 246) | medium | Task requires dropping the retired-key claim, and the diff removed the key assertion from `lifecycle_test.go` | patch |
| 5 | sprint-status mirror says `ready-for-dev`; plan line says "Status stays in-progress" | false | Mirror sync is the parent's end-of-attempt step under PROGRESS RECORDS. The plan line is a hand-off note with no code defect | reject |
| 6 | `test/e2e/registrydigest.go` returns errors without `diag`/`klog`, and the untagged non-test file is in the default build | low | The helper is used only by tests. Renaming it to a `_test.go` file is a direct correction that keeps it out of the build and inside the test exemption | patch |
| 7a | Helm checksum is only a comment; `azure/setup-helm` checks the upstream checksum file | medium | Boundaries require every tool by version + repo-pinned checksum. kind and kubectl already follow that pattern | patch |
| 7b | `setup-python` uses floating `3.12` | low | Only the patch version floats, and hashed pip requirements pin MkDocs. Pinning a patch the runner manifest may lack adds risk | reject |
| 8 | Docs-only PRs never satisfy required `ci` checks if branch protection requires them | low | Real GitHub `paths-ignore` behavior. A one-sentence note in the one-time prerequisites is a direct correction | patch |
| 9 | Docs list of CI-ignored paths omits `requirements-docs.in` and `docs.yml` | low | Mismatch against the `ci.yml` filter. Direct text correction | patch |
| 10 | Release lint/template pass `--set controller.image`, so they do not prove the packaged chart carries the digest | medium | R-1 proof depends only on a grep. Rendering without the override proves the stamp | patch |

## Design Notes

- One reusable `gates.yml` prevents CI/release drift; release jobs `needs:` the gates job.
- Docker provider: kind's default; the registry container, `kind` network and `certs.d` rewrite work identically, so only the CLI name and push/digest flags differ.
- amd64 only: release and CI images use `--platform linux/amd64`; no QEMU. Widening platforms is a later decision tied to the worker image.
- Release chart stamping only edits the packaged copy; repo `values.yaml` keeps `controller.image: ""`.

## Verification

**Commands:**
- `make fmt-check vet lint generate-check build test helm-check` -- expected: exit 0
- `make test-e2e` (Podman fixture) -- expected: exit 0
- `bash -n` on every changed script, plus the Docker branch reviewed line by line -- expected: no syntax errors (Docker execution is proven on GitHub)
- `mkdocs build --strict` in a throwaway venv -- expected: exit 0
- `go run github.com/rhysd/actionlint/cmd/actionlint@<pinned version>` -- expected: no findings

**Manual checks (if no CLI):**
- After merge: a PR run is green on GitHub; push `v0.1.0-rc1` and inspect quay tag, `index.yaml`, Pages site and the prerelease.

**Baseline (2026-12-11, cwd repo root, `source hack/dev-env.sh`, `GOTOOLCHAIN=go1.27.3`):**
- Planning local gate: `make fmt-check vet lint generate-check build test helm-check` -- exit 0 (07:45:07–07:45:25)
- This run local gate: same command -- exit 0 (08:15:03–08:17:09). Log `/tmp/bootc-cicd-baseline-20261211/local.log`. First sandboxed attempt failed on GOCACHE permission and was rerun outside the sandbox.
- `make test-e2e` on `bootc-fixture-tracer` -- exit 0 (07:45:27–08:17:19, `ok` 1910.916s). Includes `TestHelmUpgradeUninstallReinstallAdopts` PASS. Log `/tmp/baseline-e2e.log`. Product tree matches HEAD; only this plan and the sprint mirror landed during the run.
- Distinct `make helm-test` / `make test-api` / `make test-integration` -- not present at baseline. Lifecycle coverage is `make test-e2e`; render coverage is `make helm-check`.

**Final (implementation, 2026-12-11, cwd repo root, `source hack/dev-env.sh` for Go gates):**
- `bash -n hack/kind/setup.sh && bash -n hack/kind/build-images.sh && bash -n hack/kind/registry-service.sh` -- exit 0, including after the buildx inspect fix.
- `uv pip compile requirements-docs.in --python-version 3.12 --generate-hashes -o requirements-docs.txt` -- exit 0. Pins include mkdocs==1.6.1 and mkdocs-material==9.8.2.
- Throwaway venv `/tmp/bootc-docs-venv` (CPython 3.12.16), `uv pip install --require-hashes -r requirements-docs.txt`, then `mkdocs build --strict --site-dir /tmp/bootc-docs-site` -- exit 0. Material prints an end-of-life notice for 2027-05-05; strict mode still exits 0.
- `go run github.com/rhysd/actionlint/cmd/actionlint@v1.7.12` -- exit 0. Every `uses:` is a 40-character SHA or the local `./.github/workflows/gates.yml` call.
- `make fmt-check vet lint generate-check build test helm-check` -- exit 0 (09:01:33–09:01:52 -05:00). Includes `ok` for `test/e2e` digest tests and `test/helm`.
- `make test-e2e` with `KIND_EXPERIMENTAL_PROVIDER=podman` on existing `bootc-fixture-tracer` (registry `bootc-fixture-registry` running) -- exit 0 (09:02:10–09:34:38 -05:00, `ok` 1947.510s). `TestAbandonedRunningWriterIsStopped` and `TestHelmUpgradeUninstallReinstallAdopts` PASS. Setup was not rerun; local kind CLI remains v0.33.0.
- Local release-script check (temp copy only): tag regex accepts `v1.2.3` and `v1.2.3-rc1` and rejects `v1.2` and `vfoo`; stamped chart lint/template contains the digest image; `helm repo index --merge` keeps one entry each for `1.2.3-rc1` and `0.9.0` after a second merge. Git `values.yaml` still has `controller.image: ""`.
- Docker client is absent, so the Docker branch was reviewed and not executed. `docker buildx inspect` has no `--format` flag; the script reads the `Driver:` line. Job-level `runner` context is invalid, so kind state is `BOOTC_FIXTURE_STATE_DIR=${RUNNER_TEMP}/fixture` via `GITHUB_ENV`.
- Implementer hand-off: HEAD remained `6308298cf1d1eb5832710d85e3b45883f419dd24` and changes were left uncommitted for parent review.

**Final verification after review patches (2026-12-11, cwd repo root, `source hack/dev-env.sh`; log `/tmp/bootc-cicd-final-20261211/final.log`):**
- Review patches: the Docker fixture path uses `docker build`/`push` plus a registry digest; Helm installs from the repo-pinned sha256; release `helm`/`docs` no longer share the `gh-pages` group; release lint/template no longer override `controller.image`; registry digest helpers are test-only; kind-fixture docs drop retired-key claims and match the CI path filters. Implementer ran targeted `bash -n`, `go vet -tags e2e`, `go test ./test/e2e/...`, actionlint and mkdocs, all with exit 0.
- `make fmt-check vet lint generate-check build test helm-check` -- exit 0 (09:44:29–09:44:47).
- `bash -n` on the three kind scripts -- exit 0. `actionlint@v1.7.12` -- exit 0.
- Fresh venv, `pip install --require-hashes -r requirements-docs.txt`, `mkdocs build --strict` -- exit 0.
- `make test-e2e` on Podman `bootc-fixture-tracer` -- exit 0 (09:44:58–10:17:12, `ok` 1931.430s; includes `TestHelmUpgradeUninstallReinstallAdopts`).
- Not executable here: Docker kind path (no Docker client), GitHub path filters, quay/gh-pages publication and the rerun-merge on a real tag. These are proven by the first PR run and the `v0.1.0-rc1` manual check.
- HEAD `6308298cf1d1eb5832710d85e3b45883f419dd24` unchanged; all changes uncommitted, awaiting user review and commit. No story Agent Record applies because this plan has no ticket. No deferred work was filed; rejected findings are in the triage log.
