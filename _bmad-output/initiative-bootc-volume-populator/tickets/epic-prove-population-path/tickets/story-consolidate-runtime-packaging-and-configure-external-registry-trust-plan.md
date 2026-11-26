---
title: 'Story 1.14 — Runtime packaging and external registry trust'
type: refactor
ticket: 14
created: '2026-11-16'
status: draft
baseline_revision: af4df20787acf952a77c6599683f0973e324a60c
route: full
route_source: auto
risk: high
review: thorough
review_source: pinned
lenses_ran: []
review_loop_iteration: 0
context:
  - /home/rspazzol/git/bootc-volume-populator/AGENTS.md
  - /home/rspazzol/git/bootc-volume-populator/_bmad/custom/bmad-build.toml
  - /home/rspazzol/git/bootc-volume-populator/docs/story-1.14-baseline/evidence.json
---


<frozen-after-approval reason="human-owned intent — draft awaiting decisions and approval">

## Intent

Deliver one controller/reset/verifier binary/image, complete external registry trust through controller and converter, and one maintainer appliance release entry point. Supply these contracts to Story 1.9.

## Boundaries & Constraints

Preserve library handoff, credentials, writer cessation, attempt identity, verified output, retry budgets and safe handling of legacy invocations. The user dropped KubeVirt worker support on 2026-11-16: the sole worker path is a normal Pod containing QEMU, required VM runtime and a customized Fedora Cloud guest disk. This explicitly supersedes the earlier AD-18 bootc worker-OS/containerDisk direction; customer inputs remain bootc images. Helpers remain separate workloads without controller clients/tokens; verification stays read-only. Never publish user output, manage consumer VMs, disable TLS, use ambient credentials or add unapproved privileges. Use one installation-wide complete CA bundle, preserving the two-field BootcImage API. Embed the digest-pinned image-builder dependency in the released appliance; no builder registry pull is required at population runtime. These choices were confirmed by the user on 2026-11-16.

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

- `cmd/{controller,reset-worker,verifier}/`: isolate global flag parsing; reuse `internal/reset` and `internal/verify`.
- `internal/worker/{reset,vm,appliance}.go`, `internal/provider/reset.go`, `internal/state/`: rendering/matching must honor persisted invocation versions.
- `internal/source/reference.go`: isolate registry CA transport from global HTTP/Kubernetes trust; preserve bearer/redirect guards.
- `internal/appliance/{config,launcher,guest}.go`: read-only transport can carry distinct trust; fresh scratch currently pulls source and builder.
- `hack/worker-appliance/build-go.py`, `build/{worker-appliance,appliance}/`: local branch still converts on etl7 and publishes intermediate containerDisk; reuse identity/provenance/GPT/hash guards.

## Tasks & Acceptance

- [ ] `api/v1alpha1/bootcimage_types.go`, architecture runtime contracts, `internal/state/`: specify approved trust/rotation/reopening and invocation versions; regenerate approved API changes.
- [ ] `cmd/`, `Dockerfile`, `internal/worker/`, `internal/provider/reset.go`, `hack/kind/build-images.sh`: combine dispatch/image preserving old arguments; move fixture to `test/images/fixture/Containerfile`; remove both verifier definitions and standalone reset definition.
- [ ] `internal/{source,appliance,worker,provider}/`: validate/freeze/deliver complete read-only trust to both workers and nested converter; clean only owned copies.
- [ ] `build/worker-appliance/`, `build/appliance/Containerfile`, `hack/worker-appliance/`: pin and verify an official Fedora Cloud disk and package closure; customize with guest binary/service and embedded builder archive, import builder into fresh scratch storage, and embed tested guest disk directly. Retain only startup configuration needed by Pod-hosted QEMU.
- [ ] `.github/workflows/`, `.dockerignore`, release scripts: expose one local/CI entry; remove cluster publication and its images/callers, bootc guest build/conversion and containerDisk packaging; retain build provenance. Remove KubeVirt mode, chart options, API watches/RBAC and live tooling; preserve historical evidence and define safe legacy-attempt retirement without competing writers or output deletion.
- [ ] `charts/bootc-volume-populator/`, `docs/`, affected tests: align values/schema, pins, mounts and callers; preserve historical evidence.
- [ ] Command/provider/worker tests and `test/{integration,helm,prototype}/`: prove dispatch isolation, trust rejection, rotation/restart, legacy adoption, retries/cleanup and real target conversion/handoff/boot across supported storage paths.

Acceptance: Given trusted/untrusted registries, when controller and converter pull, then only explicitly trusted peers succeed with scoped credentials. Given old/new attempts, when upgraded or restarted, then no argument reinterpretation, second writer or premature handoff occurs. Given clean checkout and selected backend, when the sole release command runs, then immutable verified artifacts support matching-PV handoff and external boot. Fixture evidence remains simulated.

## Open Questions

No remaining product-direction question. Refine the pinned Fedora Cloud customization toolchain, package/kernel requirements, embedded-builder import and safe retirement of retained KubeVirt attempts before implementation. No KubeVirt build cluster is required.

## Implementation Notes

Only the authorized observer baseline repair is implemented and independently reviewed. Story 1.14 implementation has not started. Resolve choices and concrete contracts, then request plan approval.

## Plan Change Log

2026-11-16: User selected Fedora Cloud customization and dropped KubeVirt. One Pod-hosted QEMU worker image replaces dual execution/packaging paths. Plan remains draft; these decisions do not represent completed implementation or validation.

## Review Triage Log

Baseline repair: no actionable findings. Story implementation review pending; thorough selected.

## Verification

Clean start passed at the canonical revision above. User authorized baseline repair after timeout. Ordered commands/exits and retained logs: `docs/story-1.14-baseline/evidence.json`.

Passed: complete local formatting/vet/lint/generation/build/race/Helm-render gates; all API/integration/credential/retry/cleanup/diagnostic/Helm lifecycle suites on the existing regression fixture with documented bounded waits; original fixture integration with 1800s wait. Its default 240s still fails: eventual progress is proven, large-backlog latency remains limited. No target conversion/boot rerun for this observer-only repair.

No commits/pushes. After implementation and last review fix, rerun all applicable local/cluster/Helm suites, new trust/release tests and required target conversion/boot acceptance. Failed/skipped gates block built status. Complete story Agent Record and derived sprint mirror; user owns acceptance. Changes remain uncommitted; awaiting user review and commit.
