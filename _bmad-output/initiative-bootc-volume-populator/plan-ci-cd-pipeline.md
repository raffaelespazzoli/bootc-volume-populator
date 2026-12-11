---
title: 'CI/CD pipeline: gates, docs site and semver release'
type: chore
ticket: ''
created: '2026-12-11'
status: ready-for-dev
baseline_revision: '780d77a0ff8ccb1771a4445e6b4191c7bab4a552'
route: full
route_source: pinned
risk: high
review: ''
review_source: ''
lenses_ran: []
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
- [ ] `hack/kind/setup.sh`, `build-images.sh`, `registry-service.sh` -- route through `tool=${BOOTC_CONTAINER_TOOL:-podman}`; set kind podman provider only for podman; docker push path gets digest via `docker buildx build --push --metadata-file` (or registry API); keep podman behavior identical.
- [ ] `test/e2e/cleanup_test.go` -- tool-specific build/push flags; digest via registry manifest HEAD on `localhost:5001` so it works for both tools.
- [ ] `test/e2e/env_test.go`, `lifecycle_test.go`, `docs/kind-fixture.md` -- drop retired `bootc-revision-key` prerequisite and docs claim.
- [ ] `Dockerfile`, `Makefile` -- pin ubi-minimal by index digest; `CONTAINER_TOOL ?= podman` in `images`; binaries stay `GOOS=linux GOARCH=amd64`.
- [ ] `.github/workflows/gates.yml` (new, `workflow_call`) -- jobs `build-test`, `helm-chart` (pinned Helm v4.2.2), `kind-e2e` (needs both; installs kind v0.31.0 + kubectl by checksum; `BOOTC_CONTAINER_TOOL=docker`, state dir under `runner.temp`; `setup.sh` → `build-images.sh` → `make test-e2e`; upload diagnostics on failure; timeout 120m).
- [ ] `.github/workflows/ci.yml` -- PR + push to `master`, `paths-ignore` docs; concurrency cancel-in-progress; calls gates; `images` job builds the linux/amd64 controller image with buildx (GHA cache), no push.
- [ ] `mkdocs.yml`, `requirements-docs.txt` (exact pins + hashes via `uv pip compile --generate-hashes`), `docs/index.md`, docs link fixes, delete `.pyc` -- strict build passes locally.
- [ ] `.github/workflows/docs.yml` -- strict build on PRs touching docs; deploy to `gh-pages` (`keep_files: true`, concurrency `gh-pages`) on push to master.
- [ ] `.github/workflows/release.yml` -- `validate` → gates → `publish-image` (buildx push, capture digest, `latest` only for non-prerelease) → `helm` (stamp version/appVersion/`controller.image@digest`, lint + template with required values, package, merge index on gh-pages) → `docs` → `github-release` (generated notes, chart tgz, `image-digest.txt`).
- [ ] `README.md`, `docs/kind-fixture.md` -- document Docker/Podman setup, CI lanes, release procedure and one-time prerequisites (quay repo + secrets, Pages from `gh-pages`).

**Acceptance Criteria:**
- G-1: WHEN the gates workflow runs on a GitHub ubuntu-24.04 runner with `BOOTC_CONTAINER_TOOL=docker`, `setup.sh`, `build-images.sh` and `make test-e2e` shall pass (proven by the first PR run, not locally).
- G-1: WHEN the tool is unset, the existing Podman fixture shall keep passing `make test-e2e`.
- G-2: WHEN `mkdocs build --strict` runs, it shall exit 0 with all of `docs/` published.
- R-1: WHEN the release completes, the chart's `controller.image` shall equal the pushed image's digest reference.
- R-3: WHEN the tag is not `v<major>.<minor>.<patch>[-suffix]`, the release shall publish nothing.
- WHEN `actionlint` runs over `.github/workflows`, it shall report no errors, and every `uses:` shall be a 40-char SHA.

## Implementation Notes

## Plan Change Log

## Review Triage Log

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

**Baseline (2026-12-11, cwd repo root):**
- `make fmt-check vet lint generate-check build test helm-check` -- exit 0 (07:45:07–07:45:25)
- `make test-e2e` -- running at plan time; result recorded before approval
