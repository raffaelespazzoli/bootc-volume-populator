---
title: 'Story 1.14 — Runtime packaging and external registry trust'
type: refactor
ticket: 14
created: '2026-11-26'
status: built
baseline_revision: e82eef8eb3133cf71585d3ecfdc99641d0d0b65d
route: full
route_source: auto
risk: high
review: quick
review_source: pinned
lenses_ran: [quick]
review_loop_iteration: 0
context:
  - /home/rspazzol/git/bootc-volume-populator/AGENTS.md
  - /home/rspazzol/git/bootc-volume-populator/_bmad/custom/bmad-build.toml
  - /home/rspazzol/git/bootc-volume-populator/docs/story-1.14-baseline/evidence.json
---

<frozen-after-approval reason="human-owned intent — do not modify unless human renegotiates">

## Intent

Deliver one controller/reset/verifier binary/image, complete external registry trust through controller and converter, and one maintainer appliance release entry point. Supply these contracts to Story 1.9.

## Boundaries & Constraints

Preserve library handoff, credentials, writer cessation, attempt identity, verified output, retry budgets and safe handling of legacy invocations. The user dropped KubeVirt worker support on 2026-11-16: the sole worker path is a normal Pod containing QEMU, required VM runtime and a customized Fedora Cloud guest disk. This explicitly supersedes the earlier AD-18 bootc worker-OS/containerDisk direction; customer inputs remain bootc images. Helpers remain separate workloads without controller clients/tokens; verification stays read-only. Never publish user output, manage consumer VMs, disable TLS, use ambient credentials or add unapproved privileges. Use one installation-wide complete CA bundle, preserving the two-field BootcImage API. Embed the digest-pinned image-builder dependency in the released appliance; no builder registry pull is required at population runtime. These choices were confirmed by the user on 2026-11-16. Decision 2026-11-26: customize the version-pinned official Fedora Cloud disk with `virt-customize` / libguestfs on the maintainer host (not osbuild bake or first-boot sealing). Decision 2026-11-26: embed image-builder as a digest-verified OCI archive on the guest disk and `podman load` it into each attempt's fresh scratch storage before conversion (no builder registry pull). Decision 2026-11-26: no guest RPM lock file; pin the official Cloud image plus explicit additions and treat the final guest/worker image digest as the reproducibility pin. Decision 2026-11-26: no KubeVirt/`SchemaVersion` 2 backward compatibility; remove VM/VMI code, RBAC and related live tooling; keep only schemas required for the current implementation (appliance production path plus kind fixture).

## I/O & Edge-Case Matrix

| Given / when | Then |
| --- | --- |
| A runtime subcommand starts | Only its role initializes with scoped access |
| Complete trust is missing, malformed, unreadable or rejects a peer | Safe failure without fallback |
| Trust rotates during an attempt/restart | Accepted attempt trust stays consistent; other requests/output remain isolated |
| An old invocation is adopted | Original images/arguments retain their interpretation |
| Maintainer release runs | Verified Fedora Cloud-derived guest disk, QEMU and launcher are published in one worker image; no KubeVirt or intermediate image publication |

</frozen-after-approval>

## Code Map

- `Dockerfile`, `Dockerfile.reset`, `Dockerfile.verifier`, `build/appliance/Containerfile.verifier` — merge into one multi-subcommand scratch image; remove duplicate verifier/reset definitions; keep role isolation.
- `Dockerfile.fixture` → `test/images/fixture/Containerfile`; update `hack/kind/build-images.sh` (today builds controller/fixture/reset only).
- `cmd/{controller,reset-worker,verifier}/main.go` — reuse `internal/{reset,verify,provider}`; isolate flag parsing so helpers never init controller clients/tokens.
- `internal/source/reference.go` — today Go default TLS + image-baked CA in controller `Dockerfile`; add file-backed RootCAs; preserve bearer/redirect/Insecure guards; keep fixture allowlist for schema 1.
- `internal/appliance/{config,launcher,guest}.go` — replace builder `podman pull` with archive `podman load` into fresh scratch; deliver read-only installation trust into guest/converter.
- `internal/state/`, `internal/provider/`, `internal/worker/vm.go`, chart RBAC — delete KubeVirt/`SchemaVersion` 2 paths; retain fixture schema 1 and appliance schema 3 only.
- `charts/bootc-volume-populator/` — installation-wide trust mount; drop image-baked CA reliance and `--builder-image` once embed lands; remove vm mode values/RBAC.
- `build/{worker-appliance,appliance}/`, `hack/worker-appliance/` — `virt-customize` on pinned Cloud disk; no `packages.lock`; embed builder OCI archive; one outer QEMU worker image; remove bootc/containerDisk/packager/composer paths; reuse GPT/hash/provenance guards.
- Do not change: library prime/PV handoff; `BootcImage` two-field API; credential copy/fingerprint; reset `ResetRuntime` v1; completed output retention.

## Tasks & Acceptance

**Execution:**
- [x] Architecture/docs + `internal/state/` — document trust freeze/rotation without BootcImage field adds; drop schema 2 contracts; regenerate only approved artifacts.
- [x] `cmd/`, root Dockerfiles, `hack/kind/build-images.sh`, `internal/worker/`, `internal/provider/reset.go` — one binary/image with controller/reset/verify; relocate fixture Containerfile; preserve helper isolation.
- [x] `internal/{source,appliance,worker,provider}/`, chart mounts — validate/freeze/deliver complete read-only installation CA end-to-end; fail closed.
- [x] `build/worker-appliance/`, `build/appliance/Containerfile`, `hack/worker-appliance/` — pin/verify Cloud disk; `virt-customize` packages/binary/service + embedded builder archive path; sole `cloud-release.py` entry; no RPM lock file. Full `virt-customize` + Quay publication executed (appliance `@sha256:97fa00f289b84a579858f7355fea38f090f43044fd22ab1dae1a518d335031b4`).
- [x] Remove KubeVirt mode, VM/VMI clients/RBAC/tests/tooling; update chart/docs/pins; preserve historical evidence docs.
- [x] Kind tests — dispatch isolation, trust rejection, rotation/restart freeze, fixture+appliance schemas, retries/cleanup; kind simulated.
- [x] Required target conversion/handoff/boot on etl7 — request `story114-8b49c52c`; population succeeded with embedded builder archive; external consumer reached Multi-User System. Evidence `/tmp/bootc-story114-target/evidence-story114-8b49c52c/`.

**Acceptance Criteria:**
- Given trusted and untrusted registries, when controller and converter pull, then only explicitly trusted peers succeed with scoped credentials and no TLS disable/fallback.
- Given fixture or appliance attempts and a controller restart with rotated trust, when reconciliation continues, then frozen attempt trust/images/args are honored, no second writer starts, and completed output is not deleted.
- Given a clean checkout and the sole maintainer release entry, when it completes, then one digest-pinned worker image embeds the verified Fedora Cloud guest, QEMU/runtime and builder archive without package lock, containerDisk or cluster packager publication.
- Given kind fixture suites, when they pass, then they remain simulated evidence; target conversion, matching-PV handoff and external boot remain required and reported honestly if blocked.

## Implementation Notes

2026-11-26 Decision 4D close-out. Changes are uncommitted. HEAD remains `e82eef8eb3133cf71585d3ecfdc99641d0d0b65d`.

Schema 2 / KubeVirt execution is no longer reachable from populate, complete, cleanup, the observer, diagnostics, or invocation selection. A retained schema 2 record returns `StateRecoveryRequired`, retained output is not deleted, and no Pod or VM writer is started. The controller no longer constructs a VM client. `ensureVM`, `completeVM`, `cleanupVM`, `expireVM`, and the Go tests that only drove that mode are gone. Fixture schema 1 and appliance schema 3 still run. State and protocol types still decode a retained schema 2 record so it is refused rather than reinterpreted. A VirtualMachine already running in a cluster is not stopped, because the API client and RBAC are gone.

Official Fedora Cloud pin, fetched 2026-11-26 from the published CHECKSUM file: Fedora 45 Cloud Base Generic 45-1.4, `Fedora-Cloud-Base-Generic-45-1.4.x86_64.qcow2`, SHA256 `50bdc5e70f6a24f540932d15411c1c6ae9fcfa40fb990d876d83c5cc823b2ad0`, CHECKSUM `https://download.fedoraproject.org/pub/fedora/linux/releases/45/Cloud/x86_64/images/Fedora-Cloud-45-1.4-x86_64-CHECKSUM`. Recorded in `hack/worker-appliance/cloud-release.py` and `docs/runtime-packaging.md`. The all-zero checksum still refuses to plan. With the real checksum the entry still exits before `virt-customize` or publication. No appliance image was built.

Attempt-owned trust Secrets are deleted after the writer stops, on fixture cleanup (completion and abandonment share that path) and appliance cleanup, with identity checks and UID/resourceVersion preconditions. A mismatch is kept and returns `StateRecoveryRequired`. Installation and default Secrets stay. Covered by `TestOwnedTrustSecretIsDeletedAndMismatchIsKept`.

Verification, repository root after `source hack/dev-env.sh`:

- `make fmt-check vet lint generate-check build test helm-check` — exit 0. Log `/tmp/bootc-story114-4d-20261126/local.log`. The same command after deleting an unreachable schema 2 diagnostic branch — exit 0. Log `/tmp/bootc-story114-4d-20261126/local-after-diagnostic.log`.
- `./hack/kind/build-images.sh` with `BOOTC_FIXTURE_CLUSTER_NAME=bootc-story114-baseline` and `BOOTC_FIXTURE_STATE_DIR=/home/rspazzol/.local/state/bootc-volume-populator/story114-baseline` — exit 0. Log `/tmp/bootc-story114-4d-20261126/images.log`. That image predates only the unreachable diagnostic-branch deletion. The deleted branch already returned `StateRecoveryRequired` before any Pod read.
- Isolated suite, `BOOTC_FIXTURE_WAIT_SECONDS=600` `BOOTC_CREDENTIAL_TIMEOUT_SECONDS=600` `BOOTC_RETRY_WAIT_SECONDS=1800`: `test-api` 0, `test-integration` 0, `test-credentials` 0, `test-retries` 0, `test-cleanup` 0, `test-diagnostics` 0, `helm-test` 0. Log `/tmp/bootc-story114-4d-20261126/cluster.log`. Exits `/tmp/bootc-story114-4d-20261126/exits.txt`.

Target proof and appliance publication completed 2026-11-29 (see Verification). Historical prototype Python VM modules remain for local tests only. Status `built`. Uncommitted; no push.

## Plan Change Log

2026-11-16: User selected Fedora Cloud customization and dropped KubeVirt. One Pod-hosted QEMU worker image replaces dual execution/packaging paths. Plan remains draft; these decisions do not represent completed implementation or validation.

2026-11-26: Resumed planning at `e82eef8` after committing observer baseline repair. Refreshed Code Map from current tree; local baseline passed; cluster baseline blocked on `test-credentials`.

2026-11-26: User selected 1A (`virt-customize`), 3A (OCI archive + `podman load`), 2C (no RPM lock; digest pin), 4D (no KubeVirt schema-2 compatibility; remove VM/VMI code). Open Questions cleared.

2026-11-26: User approved plan and chose continue; kept full plan despite ~2270-token size. Status set `ready-for-dev`. Implementation not started: cluster baseline still blocked on `test-credentials`.

2026-11-26: User authorized baseline investigation/repair. Isolated clean cluster suite passed; status `in-progress`; implementation handoff started.

2026-11-27: Final kind verification completed on `bootc-story114-baseline` after fixture cleanup and retries Conflict harness patch. Target conversion/boot and full appliance publication remain open; status stays `in-review` (not `built`).

2026-11-29: User authorized Quay publish + etl7 deploy. Published Fedora Cloud appliance with embedded builder archive; fixed SelectAppliance embedded admission and Fedora 45 whole-disk FD hold across mkfs; schema-3 story14 observe/consumer checks. Target conversion + PV handoff (`story114-8b49c52c`) and external multi-user boot succeeded. Status `built`.

## Review Triage Log

Baseline repair: no actionable findings.

2026-11-26 quick lens (iteration 0):
- false — fixture worker lacks trust mount — kind/fixture uses explicit insecure allowlist; TrustedClient(insecure) skips TLS roots; AC targets controller/converter, not simulated fixture HTTPS.
- high → patch — guest/converter ambient roots — SSL_CERT_FILE alone still allows default certDirectories; exclusive RootCAs required.
- medium → patch — TrustPEM read once at process start — Secret file rotation without restart freezes stale bytes for new attempts; re-read path on freeze.
- high → patch — cloud-release passes raw path as GUEST_IMAGE — Containerfile expects image with /disk/disk.img; build scratch guest image first.
- medium → patch — virt-customize does not enable appliance-worker / disable cloud-init — guest unit never starts.
- medium → patch — archive basename not forced to builder.oci — guest loads only /appliance/builder.oci.
- medium → patch — build-go.py/packager/composer/containerDisk callers remain — sole entry is cloud-release; retire or hard-fail old publication path.

## Design Notes

Trust is installation-wide (Helm Secret/ConfigMap → controller file args + appliance mount → guest virtiofs → nested converter). Freeze accepted attempt trust at reservation. Production worker schema is appliance only; kind keeps fixture schema 1; schema 2 is deleted without migration. Story 1.9 owns full Helm lifecycle matrix; Story 1.12 owns closing target acceptance.

## Verification

**Baseline (this run, cwd repo root after `source hack/dev-env.sh`):**
- `git status --porcelain=v1 --untracked-files=all` — empty; HEAD `e82eef8eb3133cf71585d3ecfdc99641d0d0b65d`
- `make fmt-check vet lint generate-check build test helm-check` — exit 0; log `/tmp/bootc-story114-baseline-20261126/local.log`
- Original-fixture cluster suite: images rebuilt; `test-api`/`test-integration` passed; `test-credentials` failed (`default-json did not finish` within 600s); later targets not run (`CLUSTER_EXIT:2`). Log `/tmp/bootc-story114-baseline-20261126/cluster-rerun.log`. **Diagnosis (user-authorized):** ~161 retained Pending failed credential/rejection PVCs keep the library populator requeueing; `credentials-6fb89faf9a-default-json` later Bound and its request record reached `succeeded` after the harness timeout — backlog latency, not credential-selection logic. **Repair:** non-destructive new isolated kind cluster `bootc-story114-baseline` (state `/home/rspazzol/.local/state/bootc-volume-populator/story114-baseline`) reusing `bootc-fixture-registry`; original fixture preserved. Isolated suite (`BOOTC_FIXTURE_CLUSTER_NAME=bootc-story114-baseline`, waits 600/600/1800): `IMAGES_EXIT:0`, `CLUSTER_EXIT:0` for `test-api test-integration test-credentials test-retries test-cleanup test-diagnostics helm-test`. Log `/tmp/bootc-story114-baseline-20261126/isolated-cluster.log`. **Baseline gate passed** on the isolated fixture. Prior evidence: `docs/story-1.14-baseline/evidence.json`.

**Final (after implementation; cwd repo root after `source hack/dev-env.sh`; cluster `bootc-story114-baseline`):**
- Local: `make fmt-check vet lint generate-check build test helm-check` — `LOCAL_EXIT:0`. Log `/tmp/bootc-story114-impl-20261126/final-local.log`.
- Images: `./hack/kind/build-images.sh` — `IMAGES_EXIT:0`. Log `/tmp/bootc-story114-impl-20261126/final-images.log`.
- Cluster (first pass): `test-api`/`test-integration`/`test-credentials` exit 0; `test-retries` failed once on ConfigMap RV Conflict during protected-state delete (`CLUSTER_EXIT:2`). Log `/tmp/bootc-story114-impl-20261126/final-cluster.log`.
- Harness patch: `test/integration/retries.sh` retries Conflict-only on the exact UID+RV delete. Resume: `test-retries`/`test-cleanup`/`test-diagnostics`/`helm-test` all exit 0. Log `/tmp/bootc-story114-impl-20261126/final-cluster-resume.log`.
- Earlier false `UnsupportedConfiguration` on `explicit-legacy` was environmental: concurrent Helm upgrades plus session-keyring quota from retained credential-registry pods; after cleanup the full credential matrix passed alone and inside the suite.
- Target (etl7, 2026-11-29, values `/tmp/bootc-story114-target/story114-values.json`):
  - Appliance publish: `quay.io/raffaelespazzoli/bootc-volume-upload-worker@sha256:97fa00f289b84a579858f7355fea38f090f43044fd22ab1dae1a518d335031b4` (builder archive `0976bc79…`, runtime `95cbbe49…`).
  - Controller/reset/verify image: `@sha256:9068e578d470822c7ed57d05de0a52fe46b4038117bcfb323209706abbbb8573` (includes SelectAppliance embedded-archive fix).
  - Population request `story114-8b49c52c`: schema 3 succeeded; converter/verifier exit 0; original PVC/PV UID handoff verified. Log `/tmp/bootc-story114-target/acceptance3.log`; evidence `/tmp/bootc-story114-target/evidence-story114-8b49c52c/population/`.
  - External consumer boot: Multi-User System on same claim; `CONSUMER_EXIT:0`. Log `/tmp/bootc-story114-target/consumer3.log`; evidence `…/consumer/result.json`.
  - Follow-up fixes in-tree: `SelectAppliance` staged MeasuredBuilder before archive fingerprint; guest closes whole-disk FD before partition mkfs; story14 `consumer.py` schema 3/`appliance` checks; guest stderr to journal+console.
- No agent commits.
