---
title: 'Story 1.16 — Expose gated appliance conversion logs'
type: feature
ticket: 16
created: '2026-12-03'
status: built
baseline_revision: 932e891a71eece57ff3243ba3fdd9e9fe0eda360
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
  - /home/rspazzol/git/bootc-volume-populator/_bmad-output/initiative-bootc-volume-populator/tickets/epic-prove-population-path/tickets/story-expose-gated-appliance-conversion-logs.md
  - /home/rspazzol/git/bootc-volume-populator/docs/diagnostics.md
---

<frozen-after-approval reason="human-owned intent — do not modify unless human renegotiates">

## Intent

**Problem:** Appliance Pod serial logs hide the guest `builder-load` stage and all builder/planner failure text behind `diagnosticWriter`, so operators cannot diagnose conversion failures without a gated way to open raw guest output—and that gate must not live on BootcImage.

**Approach:** Add installation-scoped Helm `logLevel` (`info` default / `debug`) plumbed through the controller and frozen per attempt into appliance guest config. Default keeps today's safe serial allowlist and adds `builder-load`. `debug` disables the launcher filter and surfaces guest conversion subprocess stderr / non-captured build output on the serial path that already reaches appliance Pod stdout, accepting credential/registry leakage only in that mode. Document the risk and `oc`/`kubectl logs` collection.

## Boundaries & Constraints

**Always:** Freeze `logLevel` on the attempt with other `ApplianceInvocation` fields; default `info` must not require secret material in logs; completion authority stays on disk result / verifier, never console parsing; pin digests; preserve credentials, retry, handoff, and closed result schemas; update `docs/diagnostics.md` with debug risk and worker Pod log collection. Prove live appliance serial behavior on etl7 at both `info` and `debug`.

**Never:** Expose `logLevel` on BootcImage or other user request fields. Change library PVC-prime/PV handoff, credential copy rules, or promote serial markers to completion proof. Treat kind fixture-worker success as proof of guest builder/planner serial text. Implement backward-compatible decode for guest configs missing `logLevel`—fail closed instead. Commit or push.

**Decisions:**
- Guest Config requires `logLevel` (`info`|`debug`); no upgrade path for older `request.json` missing the field (fail closed). Bumping closed guest `schemaVersion` to 4 is preferred for clarity.
- Live conversion evidence is etl7 appliance at `info` and `debug`.
- Keep the full plan (~2700 tokens); single goal, accept context-rot risk.

## I/O & Edge-Case Matrix

| Scenario | Input / State | Expected Output / Behavior | Error Handling |
|----------|--------------|---------------------------|----------------|
| Default allowlist + builder-load | `logLevel=info`; serial line `bootc-appliance stage=builder-load` | Emitted to Pod stdout; arbitrary serial lines still dropped; no raw image-builder stderr | No error expected |
| Debug passthrough | `logLevel=debug`; representative planner/builder stderr or non-allowlisted guest text on serial | Passes through unfiltered to appliance container stdout (leak risk accepted) | No error expected |
| Invalid Helm / flag value | Controller started with unsupported `logLevel` | Fail closed at startup / chart validation | Reject deploy; do not default to debug |
| BootcImage cannot set level | Tenant BootcImage / request fields only | API remains `image` + optional `pullSecretRef`; no logLevel field | Validation unchanged |
| Frozen per attempt | Install `debug`, then Helm back to `info` mid-flight | In-flight attempt keeps frozen debug; new attempts use new install value | No live mutation of immutable request.json |
| Config missing logLevel | Guest/request.json without required `logLevel` (or wrong schemaVersion) | Decode fails closed | No missing→info fallback |

</frozen-after-approval>

## Code Map

- `internal/appliance/diagnostics.go` — Hub: add `builder-load` to `diagnosticPattern`; make `diagnosticWriter` (or RunFiles wiring) respect frozen `logLevel` so `debug` bypasses the allowlist (still keep measurement size/UTF-8 safety if already present—do not invent new completion parsing).
- `internal/appliance/process.go` (`RunFiles` / `runFiles`) — Today always wraps QEMU stdout with `diagnosticWriter`; `debug` must pass through. Guest `Run` still omits stderr by design for callers; debug guest path must redirect conversion child stderr (and non-captured build output) onto serial so QEMU serial carries it.
- `internal/appliance/guest.go` — Already emits `reportStage("builder-load")` (~351); planner uses bounded `Run(..., 2MiB)` (stdout not on serial); build `run("podman", ...)` inherits guest stdio. Wire debug teeing for planner/build failure detail without putting secrets into `ErrCommand`.
- `internal/appliance/config.go` (+ tests) — Bump closed guest Config to `schemaVersion: 4` requiring `logLevel` enum `info`|`debug` on both exactFields sets; reject configs missing the field (no legacy fallback).
- `internal/state/appliance.go` (`ApplianceInvocation`) — Freeze `LogLevel` with other invocation pins in `selectInvocation`.
- `internal/worker/appliance.go` (`ApplianceConfig`) — Marshal frozen level into guest `appliance.Config` with schemaVersion 4.
- `internal/command/controller.go` (+ chart) — New `--log-level` (or equivalent) from Helm; reject unknown values at startup; seed `Provider.ApplianceConfig`.
- `charts/bootc-volume-populator/{values.yaml,values.schema.json,templates/controller.yaml}` + `test/helm/render.sh` — Top-level typed `logLevel` default `info`, schema enum, flag wiring (mirror `retryLimit` installation scope).
- `internal/appliance/diagnostics_test.go` (+ guest/process/config tests as needed) — Prove default drops arbitrary lines, emits stages including `builder-load`; debug passes representative builder/planner text; BootcImage types unchanged; missing logLevel fails decode.
- `docs/diagnostics.md` — Document debug credential/registry leak risk and how to collect appliance worker Pod logs (`kubectl`/`oc logs` on the recorded worker UID).
- `test/prototype/story113` (or live appliance matrix used on etl7) — One etl7 conversion at info and one at debug (or controlled failure) capturing appliance container logs for builder-load vs raw builder detail.
- Do **not** change: `api/v1alpha1` BootcImage fields; `protocol.ApplianceResult` / completion; credential selection; kind fixture worker semantics; product storage policy from Story 1.15.

Continuity from Story 1.15 (ticket `after: [15]`): keep config-driven storage/RWX admission and measured PV checks unchanged; this story only adds logging knobs beside existing Helm/controller appliance pins.

## Tasks & Acceptance

**Execution:**
- [x] `internal/appliance/{diagnostics,process,guest,config}.go` (+ unit tests) -- Allowlist `builder-load`; gate filter/stderr serial on frozen `logLevel`; schemaVersion 4 requires logLevel -- Core default vs debug contract.
- [x] `internal/state/appliance.go`, `internal/worker/appliance.go`, `internal/command/controller.go` (+ tests) -- Freeze and marshal installation `logLevel` per attempt -- Attempt isolation.
- [x] `charts/bootc-volume-populator/{values.yaml,values.schema.json,templates/controller.yaml}` + Helm render check -- Typed install default `info`, enum validation, flag wire -- Operator surface.
- [x] `api` / BootcImage assertion in tests -- Confirm no request-field logLevel -- Tenant boundary.
- [x] `docs/diagnostics.md` -- Debug risk + worker Pod log collection -- Operator guidance.
- [x] Unit matrix coverage for I/O rows -- Offline proof of filter/debug/invalid/missing logLevel -- Required by story Verify.
- [x] etl7 appliance evidence -- default shows `builder-load` without raw builder stderr; debug shows planner/builder failure detail in appliance container log -- Story Verify live clause.

**Acceptance Criteria:**
- Given default `logLevel=info`, when guest emits stages including `builder-load` and arbitrary serial noise, then unit tests show allowlisted stages (incl. `builder-load`) pass and noise is dropped without requiring credentials in logs.
- Given `logLevel=debug`, when representative planner/builder failure text hits the serial path, then it appears on appliance container stdout in unit tests and etl7 evidence.
- Given BootcImage create/update, when inspecting API/CRD/schema, then no `logLevel` (or equivalent) request field exists.
- Given Helm values, when `logLevel` is omitted, then deploy uses `info`; unsupported values fail validation/startup rather than silently enabling debug.
- Given etl7 appliance conversions at info then debug, when inspecting appliance worker Pod logs, then info shows `builder-load` without raw image-builder stderr and debug shows planner/builder failure detail.

## Implementation Notes

Baseline gates already passed this run (cwd repo root, `source hack/dev-env.sh`): clean HEAD `932e891a71eece57ff3243ba3fdd9e9fe0eda360`; `make fmt-check vet lint generate-check build test helm-check` → 0 (`/tmp/bootc-story116-baseline-20261202T195839Z/local.log`); images rebuilt; `BOOTC_FIXTURE_CLUSTER_NAME=bootc-story115-baseline` `BOOTC_FIXTURE_STATE_DIR=$HOME/.local/state/bootc-volume-populator/story115-baseline` `make test-api test-integration test-credentials test-retries test-cleanup test-diagnostics helm-test` → 0 (`…/cluster.log`). USER POLICY: no agent commits/pushes.

2026-12-03 implementer ([Implement story 1.16](9cc6ae92-a9a0-4287-ad04-e08c8d2458f7)): Guest Config schemaVersion 4 requires `logLevel`; durable request record stays schema 3 with omitempty LogLevel. Diff `/tmp/bootc-story116-impl-final.diff`. Kind: first combined suite `CLUSTER_EXIT:2` at `test-retries` under default 120s wait (backlog); with `BOOTC_FIXTURE_WAIT_SECONDS=600`, retries/cleanup/diagnostics/helm-test → 0. etl7 controller `@sha256:ef3b07e59949fb94d79c352e67e0a6835fb34ba48b79087295a2fcdb16b2d605`, appliance `@sha256:59c469c19729c66868124aa6e1ac1bb3ed3afe659d0be197a5dd62896102cef1`; info `story116-info` allowlist stages incl. `builder-load` (`/tmp/bootc-story116-etl7/info-during-build.log`); debug `story116-debug2` planner failure detail (`…/debug-appliance.log`); install restored to `logLevel=info` (Helm rev 74). Info conversion not waited to handoff (log AC met mid-convert). Matrix audit: unit tests cover all six I/O rows; etl7 covers default+debug live rows and freeze.

2026-12-03 review patch: `validateAppliance` requires `logLevel` `info`|`debug`. Post-patch local `make fmt-check vet lint generate-check build test helm-check` → 0.

2026-12-03 resume after host reboot: kind/registry restarted; registry IP refreshed `10.89.0.7`→`10.89.0.2` (preflight `RegistryUnavailable` on stale IP). Final local → 0 (`/tmp/bootc-story116-final-resume-local.log`). Final kind `BOOTC_FIXTURE_WAIT_SECONDS=600` `make test-api test-integration test-credentials test-retries test-cleanup test-diagnostics helm-test` → 0 (`/tmp/bootc-story116-final-resume2-*/cluster.log`).

## Plan Change Log

## Review Triage Log

- 2026-12-03 quick [Quick review Story 1.16](19dd9eb3-b78d-45c5-9d3c-e32014991cc5)
  - false — `diagnosticWriter` debug raw Write skips 4096/64/`safeMeasurement` bounds — verified: frozen Intent/AC require unfiltered debug passthrough; caps would re-filter; unbounded kernel noise is the accepted debug leak surface
  - false — AGENTS/architecture “no credentials in logs” vs intentional debug leakage — verified: epic 2026-12-01 decision + frozen Intent accept credential leak only in debug; `docs/diagnostics.md` documents the exception; not a silent contract change
  - medium → patch — `validateAppliance` allows empty `LogLevel` (`!= "" && …`) so durable attempts can persist without a frozen level until `ApplianceConfig` — verified: condition at `internal/state/appliance.go` permits empty; Always requires freeze with other pins — patch: require `info`|`debug`

## Design Notes

Mirror top-level Helm knobs like `retryLimit`: `logLevel: info` with schema enum `info`|`debug`. Plumb Helm → controller flag → `ApplianceInvocation.LogLevel` → immutable `request.json` → fw_cfg guest `Config` (same chain as other appliance pins; not cloud-init). Launcher reads frozen config before QEMU `RunFiles` so the filter mode matches the guest. Guest Config bumps to schemaVersion 4 with required `logLevel`; older configs fail closed. Kind fixture path does not run the appliance guest converter—live builder-load / image-builder stderr proof is etl7.

## Verification

**Commands:**
- `make fmt-check vet lint generate-check build test helm-check` -- exit 0; includes new diagnostics/config/Helm cases
- `BOOTC_FIXTURE_CLUSTER_NAME=bootc-story115-baseline BOOTC_FIXTURE_STATE_DIR=$HOME/.local/state/bootc-volume-populator/story115-baseline make test-api test-integration test-credentials test-retries test-cleanup test-diagnostics helm-test` -- exit 0 (kind regression; not appliance serial proof)
- etl7 appliance at `info` and `debug` -- default builder-load without raw builder stderr; debug failure detail in appliance container log
- Confirm BootcImage / CRD still only `image` + optional `pullSecretRef`

**Manual checks (if no CLI):**
- `docs/diagnostics.md` states debug leak risk and exact log collection for the appliance worker Pod UID
