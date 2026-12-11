---
title: 'User docs: landing, architecture, installation and getting started'
type: chore
ticket: ''
created: '2026-12-11'
status: built
baseline_revision: '7c5881424d085343d693bee6c649a79dc4e7469a'
route: full
route_source: auto
risk: medium
review: quick
review_source: pinned
lenses_ran: [quick]
review_loop_iteration: 0
context:
  - _bmad/custom/bmad-build.toml
  - AGENTS.md
  - mkdocs.yml
  - /home/rspazzol/.claude/skills/archify/SKILL.md
---

<frozen-after-approval reason="human-owned intent — do not modify unless human renegotiates">

## Intent

**Problem:** The MkDocs site only republishes engineering notes and story evidence. A user cannot learn what the project is for, how it converts an image, how to install it, or how to boot a VM from its output.

**Approach:** Add four user-facing pages: landing, architecture (with an archify conversion-workflow diagram), installation (Helm), and getting started. Getting started covers (A) a VM whose root disk comes from a bootc image and (B) a golden base image in `openshift-virtualization-os-images`, modelled on `image-mode-fleet/platform/os-base-images/fedora`. Move experiments and story evidence under an "Engineering notes" nav section.

**Success signal:** `mkdocs build --strict` passes. A reader can install the chart from the Helm repo and apply the getting-started YAML for both use cases without reading the engineering notes.

**Decisions (user, 2026-12-11):** commit the CI/CD work first and run this as a separate build; keep experiments and evidence published under "Engineering notes". The Architecture page describes the implemented converter worker, with a short note that the formal adoption decision is pending as ticket 1.18. The getting-started examples carry no validation-status statement.

## Boundaries & Constraints

**Always:** describe the code as it is at HEAD: a converter worker running pinned `image-builder-cli` in a privileged, tokenless Pod in the controller namespace. Use `volumeMode: Block` in every VM example. Keep BootcImage and PVC in the same namespace. Use only values that exist in `values.schema.json`. Give no credentials and no `logLevel: debug` advice beyond its warning. Archify artifacts are committed as candidate JSON plus exported SVG and HTML.

**Never:** no product, chart, test or workflow changes; no Python in repo; no edits to `_bmad-output` architecture documents; no rewriting of existing engineering-note pages (move them in nav only); no target-cluster claims of validation beyond what is recorded; do not document `authorizedSourceSecrets`, the tenant credential directory, or Filesystem-mode VM boot; do not touch tickets 1.18–1.20.

## I/O & Edge-Case Matrix

| ID | Scenario | Input / State | Expected Output / Behavior | Error Handling |
|----|----------|--------------|---------------------------|----------------|
| D-1 | Strict build | `mkdocs build --strict` | exit 0; new pages in nav, diagram renders | broken link/anchor fails build |
| D-2 | Install from repo | reader follows installation page | `helm repo add` + `helm install` with `controller.image` digest default from released chart, `storageClassName`, `installationId` | page lists VolumePopulator CRD check and OpenShift privileged SCC |
| D-3 | Use case A | apply BootcImage + Block PVC + VM | VM boots once PVC binds | page tells how to read phase/stage/reason annotations when the PVC stays Pending |
| D-4 | Use case B | BootcImage + PVC + DataSource in `openshift-virtualization-os-images` | VMs clone via `sourceRef`; refresh pattern links image-mode-fleet script | page states DataImportCron cannot drive the populator |

</frozen-after-approval>

## Code Map

- `docs/index.md` -- current short landing; rewrite. `mkdocs.yml` -- nav: Home, Architecture, Installation, Getting started, Guides (kind fixture, diagnostics, cleanup, packaging), Engineering notes (all experiment + story pages, unchanged files).
- Flow facts (cite in prose, not code dumps): `api/v1alpha1/bootcimage_types.go` (`spec.image` only); `internal/provider/provider.go` `Callbacks()` → `Populate`/`Complete`/`Cleanup`; preflight in `populateLocked`: `internal/provider/credentials.go` + `internal/credentials` (default Secret or anonymous), `internal/source` (digest), `internal/provider/storage.go` + `internal/storage/profile.go`; worker `internal/worker/converter.go` `ConverterPod` (privileged, no SA token, amd64, 3600s deadline, scratch PVC, output on prime `/var/block/output` in Block); entrypoint `charts/bootc-volume-populator/files/entrypoint.sh` stages starting → pulling → converting (`image-builder build --bootc-ref … raw`) → writing → verifying (size + GPT `EFI PART`) → termination JSON; completion `completeLocked` then library PV rebind, `observer.go` sets `phase=succeeded stage=complete`; retries `internal/state/retry.go` 30s/2m/5m, `retryLimit` 3; state in request ConfigMap.
- Annotations under `bootc-volume-populator.redhat-cop.com/`: `phase`, `stage`, `reason`, `retryable`, `next-retry-at`, `attempt-number`; Events on the PVC. Capacity annotations never fire today (`internal/state/admission.go` returns nil); do not document them.
- Chart: `values.yaml`/`values.schema.json` (schema rejects unknown keys). Must set `storageClassName`; `controller.image` is stamped in released charts; set a unique `installationId` (UUID) and keep it across reinstall. Worker defaults: `mode: converter`, pinned image, `bindPrivilegedSCC: true` (OpenShift ClusterRoleBinding to `system:openshift:scc:privileged`), 2 CPU/8Gi req, 16Gi limit. `sourcePullSecretName` → Secret in the release namespace, `kubernetes.io/dockerconfigjson`, exact host `auths`, no helpers; invalid Secret fails, no anonymous fallback. `trustBundleSecretName` → key `ca.crt`. `source.allowedImage`, `retryLimit`, `logLevel` (`debug` leaks creds warning).
- Prereqs: VolumePopulator CRD (`volume-data-source-validator` v1.0.0, URL/sha in `hack/kind/setup.sh` l.37-38) when `oc get crd volumepopulators.populator.storage.k8s.io` is absent; StorageClass with one access mode (RWO/RWX), no `allowedTopologies`/`mountOptions`; scratch needs Immediate binding. Retention: `docs/cleanup-recovery.md`, `docs/kind-fixture.md` "Permissions and retention".
- Owner example: `hack/manual/etl7-values.yaml` (install into `bootc-volume-upload`), `hack/manual/fedora-image-test.yaml` (`quay.io/fedora/fedora-bootc:46`, Block, RWX, 20Gi). Sizing: Fedora ≈13.5Gi raw (`docs/story-1.5-evidence.md`); recommend 20Gi.
- Use case B reference: `/home/rspazzol/git/image-mode-fleet/platform/os-base-images/fedora/{golden-image.yaml,refresh-golden-image.sh,README.md}`. DataSource `spec.source.pvc` → per-digest PVC; CronJob repoints after `Bound`, keeps 2. Link to the fleet repo on GitHub (`raffaelespazzoli/image-mode-fleet`); excerpt only short YAML.
- Archify: `/home/rspazzol/.claude/skills/archify/bin/archify.mjs` (`finalize workflow … --repo-root . --quality showcase`), `bin/export-svg.mjs` (Chrome at `/usr/bin/google-chrome`), node v22.

## Tasks & Acceptance

**Execution:**
- [x] `docs/index.md` -- landing: problem (bootc image → bootable raw-disk PVC for KubeVirt/OpenShift Virtualization), how it fits (volume populator, `dataSourceRef`), scope boundary (stops at the populated PVC), links to the four pages -- user entry point.
- [x] `docs/assets/diagrams/conversion-workflow.workflow.json`, `.html`, `.svg` -- archify workflow diagram of user → preflight → worker stages → verify → PV handoff → status/retry, repository-backed via `finalize --repo-root .`; export light SVG -- required diagram.
- [x] `docs/architecture.md` -- components (CRD, controller + lib-volume-populator, worker Pod, scratch/prime PVCs, request ConfigMap), embedded SVG + link to interactive HTML, stage walkthrough, status annotations, retries, cleanup/retention, security model, and a short note that the formal adoption decision for the converter worker is pending as ticket 1.18.
- [x] `docs/installation.md` -- prerequisites, `helm repo add bootc-volume-populator https://raffaelespazzoli.github.io/bootc-volume-populator`, values example, optional pull Secret and trust bundle, verify install, upgrade/uninstall retention.
- [x] `docs/getting-started.md` -- use case A (BootcImage + Block PVC + VirtualMachine, watch annotations); use case B (BootcImage + PVC + DataSource in `openshift-virtualization-os-images`, optional instancetype/preference labels marked as console convenience, VM `dataVolumeTemplates.sourceRef`, refresh pattern linking the fleet script and why not DataImportCron).
- [x] `mkdocs.yml` -- nav per Code Map; add nothing that needs new pip packages unless `requirements-docs.*` are relocked with hashes.
- [x] `README.md` -- link the published site.

**Acceptance Criteria:**
- WHEN `mkdocs build --strict` runs, it shall exit 0 and the site shall contain index, architecture, installation and getting-started pages plus the diagram SVG.
- WHEN archify `finalize` runs on the candidate, it shall pass.
- WHEN a values example appears, every key shall exist in `values.schema.json`.

## Implementation Notes

- Implementer subagent, 2026-12-11. HEAD unchanged at `7c5881424d085343d693bee6c649a79dc4e7469a`; no commits or pushes. All changes uncommitted.
- Added `docs/architecture.md`, `docs/installation.md`, `docs/getting-started.md`, `docs/assets/diagrams/conversion-workflow.{workflow.json,html,svg}` (archify's `conversion-workflow.delivery.json` receipt was deleted after review because it held absolute home paths). Rewrote `docs/index.md`; `mkdocs.yml` nav adds Architecture/Installation/Getting started and nests Experiments and Story evidence under "Engineering notes" (no page files changed); `README.md` gains a link to the site.
- Deviation from Code Map: the docs do not state "scratch needs Immediate binding" or "no `allowedTopologies`/`mountOptions`". At HEAD `StorageAdmission()` returns nil, so those checks never run, and the kind fixture StorageClass is `WaitForFirstConsumer`. Docs instead say scratch is a 40Gi RWO PVC in the same StorageClass, and that use case B needs `Immediate` binding because lib-volume-populator v3.2.0 waits for `volume.kubernetes.io/selected-node` under WFFC (`populator-machinery/controller.go:695-699`).
- Facts added beyond the Code Map, verified in source: with `sourcePullSecretName` set, every image registry needs an exact `auths` entry (username/password only; identity/registry tokens rejected); with `trustBundleSecretName` set, only that bundle is trusted; automatic retries apply only to `RegistryUnavailable`/`StorageUnavailable`/`WorkerInterrupted` (`internal/state/retry.go:57-66`); on non-OpenShift PSA clusters the release namespace needs `enforce=privileged`.
- Use case B states that OpenShift Virtualization grants clone access to `openshift-virtualization-os-images` to authenticated users by default; this is platform behavior, not verified on etl7 in this run.

**Final verification (cwd repo root, `source hack/dev-env.sh`; logs `/tmp/bootc-docs-final-20261211/`):**
- archify `node ~/.claude/skills/archify/bin/archify.mjs finalize workflow docs/assets/diagrams/conversion-workflow.workflow.json docs/assets/diagrams/conversion-workflow.html --repo-root . --quality showcase --out-dir /tmp/bootc-docs-archify/review-1 --json` -- exit 0; validate/deliver/check/browser-check pass; 23 repository references verified at the pinned revision. `export-svg.mjs … light` -- exit 0.
- `mkdocs build --strict --site-dir /tmp/bootc-docs-site` in venv `/tmp/bootc-docs-venv` (`pip install --require-hashes -r requirements-docs.txt`) -- exit 0 (11:54:01–11:54:02); site contains architecture, installation, getting-started and `assets/diagrams/conversion-workflow.svg`.
- `helm lint charts/bootc-volume-populator -f /tmp/bootc-docs-final-20261211/docs-values.yaml` (docs values example plus optional Secrets and a placeholder digest `controller.image`) -- exit 0.
- `make fmt-check vet lint generate-check build test helm-check` -- exit 0 (11:58:45–11:59:04).
- `make test-e2e` on Podman `bootc-fixture-tracer` -- exit 0 (11:59:28–12:31:00, `ok` 1890.985s; no `--- FAIL`).
- Manual: every values key in docs (`installationId`, `storageClassName`, `sourcePullSecretName`, `trustBundleSecretName`, `retryLimit`, `source.allowedImage`, `worker.resources`, `worker.bindPrivilegedSCC`, `logLevel`, `controller.image`) exists in `values.schema.json`; all VM examples use `volumeMode: Block`.

## Plan Change Log

## Review Triage Log

Quick lens ([Quick review of user docs diff](0230975f-dca3-4ba1-83f1-ee16c7829591)), iteration 0:

| # | Finding | Verdict | Evidence | Route |
|---|---------|---------|----------|-------|
| 1 | `installation.md` says `source.allowedImage` restricts images | medium | `internal/command/controller.go:133-135` sets `ArbitrarySource: true` in converter mode; `reference.go:74` skips the allowlist | patch |
| 2 | `installation.md` labels the namespace and creates Secrets before `kubectl create namespace` | medium | Namespace creation only happens under "Install", and `helm install` has no `--create-namespace` | patch |
| 3 | Use case B tells the reader to pick an Immediate StorageClass, but PVCs must use the chart's single `storageClassName` | medium | `provider.go` `storageAllowed` requires PVC, prime and chart class to be equal | patch |
| 4 | README body still says a simulated, nonroot worker with no retries | medium | Text predates this change; HEAD defaults to the privileged converter with retries | defer |
| 5 | `index.md` claims the disk is one KubeVirt can boot | low | The worker checks size and the GPT `EFI PART` signature only. Rewording is a direct correction | patch |
| 6 | `conversion-workflow.delivery.json` publishes absolute home paths | low | Not in the planned artifact set; MkDocs copies it to the site. Deletion is a direct correction | patch |

## Design Notes

- Diagram type `workflow`: the reader's question is "what happens after I create the PVC", which is a staged process with a retry loop. Embed SVG via Markdown image, so MkDocs needs no plugin. The HTML is linked for the interactive view.
- Status is shown with a `kubectl get pvc -o jsonpath` example that prints the phase, stage and reason annotations. There is no CLI.

## Verification

**Commands:**
- `mkdocs build --strict` in a throwaway venv with `requirements-docs.txt` -- expected: exit 0
- archify `finalize workflow … --repo-root . --quality showcase --json` -- expected: pass
- `make fmt-check vet lint generate-check build test helm-check` and `make test-e2e` -- expected: exit 0 (final gates; docs-only change)

**Baseline (2026-12-11, cwd repo root, `source hack/dev-env.sh`; clean tree at `7c5881424d085343d693bee6c649a79dc4e7469a`; log `/tmp/bootc-docs-baseline-20261211/baseline.log`):**
- `make fmt-check vet lint generate-check build test helm-check` -- exit 0 (11:07:48–11:08:07)
- `make test-e2e` on Podman `bootc-fixture-tracer` -- exit 0 (11:08:07–11:40:19, `ok` 1930.896s; includes Helm upgrade/uninstall/reinstall)
- Policies (`_bmad/custom/bmad-build.toml`): no agent commits or pushes; final suites before `built`; no ticket, so no story Agent Record; sprint mirror updated at the end.

**Manual checks:**
- Every values key in docs exists in `charts/bootc-volume-populator/values.schema.json`; the VM YAML uses `volumeMode: Block`.

**Final (parent, after review patches; log `/tmp/bootc-docs-final-20261211/parent-final.log`):**
- `make fmt-check vet lint generate-check build test helm-check` -- exit 0 (12:36:51–12:37:09).
- Fresh venv, `pip install --require-hashes -r requirements-docs.txt`, `mkdocs build --strict` -- exit 0. The site has index, architecture, installation, getting-started and `assets/diagrams/conversion-workflow.{svg,html,workflow.json}`.
- `make test-e2e` -- exit 0 (11:59:28–12:31:00, implementer run on the docs tree). The review patches only touched Markdown and deleted the archify receipt, so tested behavior is unchanged.
- HEAD `7c5881424d085343d693bee6c649a79dc4e7469a` unchanged; all changes uncommitted, awaiting user review and commit. No ticket, so no story Agent Record. Deferred: README body rewrite (see `deferred-work.md`).

**Follow-up (user, 2026-12-11):** guides and engineering notes are internal only. `mkdocs.yml` now publishes only `index`, `architecture`, `installation`, `getting-started` and `assets/`; the other `docs/` files stay in the repo unpublished. Links from the public pages to diagnostics and cleanup now point at Architecture's Retries section or were removed. The README body was rewritten for the converter path (the deferred README entry is done), and `.gitignore` covers `/.venv-docs/` and `/site/`. `mkdocs build --strict` -- exit 0.
