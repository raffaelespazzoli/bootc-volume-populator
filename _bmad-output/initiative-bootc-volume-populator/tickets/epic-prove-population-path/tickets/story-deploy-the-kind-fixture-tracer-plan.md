---
title: Deploy the kind fixture tracer
type: feature
ticket: 1
created: 2026-11-02
status: built
baseline_revision: 7ae42d1426d8bdb52f9481f2617d61c055057077
route: full
route_source: auto
risk: high
review: thorough
review_source: pinned
lenses_ran: [blind-hunter, edge-case-hunter, verification-gap, intent-alignment]
review_loop_iteration: 0
context:
  - '{project-root}/AGENTS.md'
  - '{project-root}/_bmad/custom/bmad-build.toml'
  - '{project-root}/_bmad-output/initiative-bootc-volume-populator/architecture-bootc-volume-populator/architecture-bootc-volume-populator.md'
  - '{project-root}/_bmad-output/initiative-bootc-volume-populator/architecture-bootc-volume-populator/technical-design-bootc-volume-populator.md'
  - '{project-root}/_bmad-output/initiative-bootc-volume-populator/architecture-bootc-volume-populator/shared-contracts-v1.md'
  - '{project-root}/_bmad-output/initiative-bootc-volume-populator/tickets/epic-prove-population-path/tickets/story-deploy-the-kind-fixture-tracer-evidence.md'
---

<frozen-after-approval reason="human-owned intent — do not modify unless human renegotiates">

## Intent

Deliver one reproducible, explicitly simulated source-to-PVC tracer using the real provider library, separate fixture worker and Helm deployment. Prove persisted bytes and trusted completion on kind before real conversion work.

## Boundaries & Constraints

Apply AD-1–AD-17 and shared v1 contracts. Keep the library unchanged. Accept one fixed anonymous fixture and one tested storage configuration, with explicit demo retryLimit=0; preserve chart default 3 but reject unsupported runtime configurations. No real conversion, VM management, private credentials, broader retry/storage matrices or support claims. No privileged product containers, root, added capabilities, host namespaces, hostPath or host devices. Isolate the test cluster from existing vco clusters. Administrator setup owns cluster/storage preparation, stable installation UUID and retained immutable controller-only key; document and wait for these prerequisites before deployment.

## I/O & Edge-Case Matrix

| Scenario | Expected behavior |
| --- | --- |
| Allowed anonymous fixture | Resolve/freeze digest; one worker; verified persisted bytes; expected PV bound to original UID before success. |
| Invalid reference, credentials, unsupported storage/config | Fail closed with safe reason; no successful handoff. |
| Forged annotations, wrong UID, malformed/oversized/duplicate-key outcome, nonzero exit | Never authorize completion. |
| Missing/conflicting record or prime witness | Recovery required; no fresh budget or writer. |
| Tenant attempts protected mutation | Denied before records/outcomes are trusted. |
| Handoff or cleanup interrupted | Preserve verified output; retain obligations; never falsely report cleanup. |

</frozen-after-approval>

## Code Map

No application scaffold exists. Architecture Structural Seed supplies directory roles; shared-contracts-v1.md supplies exact wire schemas and ownership rules. Reuse lib-volume-populator ProviderFunctionConfig callbacks; an independent observer handles final binding/reporting, not competing population. BMAD tooling and existing planning documents remain unchanged.

## Tasks & Acceptance

**Execution:**
- [x] `go.mod`, `go.sum`, `PROJECT`, `Makefile`, `.github/workflows/ci.yml`, `.golangci.yml`, `hack/tools.sh`: verify/pin toolchain, generators and dependencies, starting with documented Go/Kubebuilder/library baselines; establish reproducible checks. Resolve incompatibilities explicitly.
- [x] `api/v1alpha1/`, `config/`, `internal/source/`: generate two-field API/CRD/RBAC; implement canonical image parsing and anonymous registry digest preflight with safe errors.
- [x] `internal/protocol/`, `internal/state/`, `testdata/protocol/`: implement bounded v1 decoding, ownership, ConfigMap CAS transitions, prime witness and single charged attempt; fail closed on unsupported transitions.
- [x] `cmd/controller/`, `internal/provider/`, `internal/worker/`: wire library callbacks, protected mounts, frozen invocation, UID checks, durable completion before handoff, final binding observer and identity-checked success cleanup; retain library-owned failures.
- [x] `cmd/fixture-worker/`, `internal/fixture/`, `Dockerfile*`: write deterministic simulated bytes to prime, sync/close/reopen and verify length/hash before v1 success; scratch stays separate; build digest-pinned nonroot images.
- [x] `charts/bootc-volume-populator/`: typed values/schema, least-privilege identities, registration, standard CRD packaging, retained installation/key contract; no dynamic Deployment ownership.
- [x] `hack/kind/`, `test/integration/`, `test/helm/`: isolated pinned cluster/storage/registry recipe; API admission, actual handoff, persistence reader, tenant denial and negative completion checks; baseline install/upgrade/uninstall/reinstall retention smoke tests, bounded waits and diagnostics before cleanup.
- [x] `README.md`, `docs/kind-fixture.md`: human setup, exact tested pins/commands, permissions, simulation limits and retained-storage recovery; record full test/review evidence and synchronize story/board mirror.

**Acceptance Criteria:**
- Given a clean checkout and documented setup, when all scaffold checks run, then formatting, lint/vet, generation consistency, build and unit/API suites exit zero.
- Given the allowed request, when the real controller runs its fixture worker and handoff, then a separate reader verifies expected bytes after worker removal and only the matching original UID reports succeeded.
- Given every negative matrix case, when exercised through applicable unit/API/kind checks, then no false completion or unauthorized mutation occurs.
- Given a populated claim and retained identity/key, when Helm lifecycle smoke checks run, then output survives and reinstall neither resets trusted state nor starts another writer.

## Implementation Notes

- User approved the plan and separately authorized isolated administrator setup/tests. Startup gates passed once for this continuing run; implementation changes remain uncommitted.
- Go 1.27.3 and unchanged lib-volume-populator v3.2.0 verified. Kubebuilder 4.16.0 checksum/version and isolated project-edit passed; stock init dependency update timed out. Retained library-aligned Kubernetes .35/controller-gen .20 rather than adopting CLI defaults.
- Real storage testing rejected local-path because it bypassed the custom datasource. The isolated administrator fixture now uses pinned CSI hostpath, separate from restricted product workloads. Failed exploratory resources and diagnostics were preserved.
- Live status evidence exposed a termination/Pod-phase convergence race; completion now waits for terminal Pod phase. Harness recreates disposable readers and uses fresh request IDs per invocation.
- Four independent review lenses completed. Localized fixes preserve resource ownership through create/write gaps, freeze invocation configuration, validate scratch identity, retain verified output during cleanup, diagnose corrupt records safely, preserve worker failure categories and avoid unchanged record writes. Regression tests and stronger reinstall observation were added.
- Final local checks and rebuilt-image API, fresh-request integration and Helm lifecycle checks passed after all review fixes. See sibling evidence for exact command order and earlier failures.

## Plan Change Log

No approved intent or frozen acceptance boundary changed. Optional internal v1 invocation/failure-category extensions are documented in shared-contracts-v1.md; the two-field API and adopted lifecycle contracts remain intact.

## Review Triage Log

### Thorough pass 1 — 2026-11-02

All four lenses returned before triage. Findings are individually classified before grouping. Localized patches below address demonstrated states using existing internal contracts; they add no datasource field or broaden the supported fixture. Counts: high 7, medium 9, low 1, false 6, maybe-false 0 (including descriptive intent observations).

| ID | Verdict | Route | Verified evidence / disposition |
| --- | --- | --- | --- |
| B1 TLS roots | low | reject | Scratch image lacks CA roots, but the only supported/tested fixed fixture is the explicit isolated HTTP registry. General HTTPS-registry support is outside this one fixture; adding a trust-store supply chain is more than a direct correction. Document the limitation. |
| B2 worker image pulls | medium | patch | Chart exposes imagePullSecrets but worker ServiceAccount does not receive them; wire the existing value to that identity, independently of source auth. |
| B3 replaced scratch | high | patch | Populate uses recorded scratch name without a current UID check before worker creation. Re-fetch and validate existing recorded scratch against identity/spec. |
| B4 create/write window | high | patch | Create succeeds before Save, so deletion cleanup can miss a deterministic worker/scratch whose UID was never saved. Recover owned deterministic objects before cleanup; never delete scratch while an unresolved writer may exist. |
| B5 verified deletion cleanup | high | patch | Observer skips provider cleanup whenever Result exists and original disappears. Keep output but clean provider-owned finished worker/scratch. |
| B6 unchanged records | medium | patch | Observer and cleanup Save every scan; retained successes generate endless writes. Skip unchanged transitions and already-complete cleanup. |
| B7 failure category | medium | patch | Complete collapses valid failed outcomes into ResultInvalid. Decode and preserve supported failure stage/category with bounded controller mapping. |
| B8 malformed-state diagnostic | medium | patch | Observer silently skips invalid records, leaving false projection visible. Report StateRecoveryRequired only when record metadata and current original UID safely establish identity; never create budget/success. |
| B9 reinstall proof | medium | patch | Existing succeeded annotation survives uninstall, so current wait does not prove replacement observation. Tamper while uninstalled and require restoration with same record/budget. |
| B10 readiness | false | reject | Helm wait alone proves Pod readiness, not reconciliation, but this story's deployment gate immediately requires actual handoff/record observations. No service readiness endpoint is claimed; the stated gap in overall installation acceptance is disproved by live integration. |
| B11 broad active lifecycle | false | reject | Intent is one bounded successful tracer; accepted story assigns wider retry/recovery and chart lifecycle matrices to 1.6/1.9. This story tests interrupted binding/cleanup decisions locally and completed retention live, explicitly not full active-uninstall support. |
| E1 Failed without termination | medium | patch | Complete returns pending on nil termination even for Failed Pod. Persist terminal intervention/known interruption without guessed retry. |
| E2 creation window | high | patch | Same demonstrated window as B4, including possible scratch deletion before unknown writer is stopped. Group with B4. |
| E3 changed worker config | high | patch | Matching against current image/SA rejects an existing accepted invocation after config changes. Freeze internal invocation at reservation and validate/adopt against it; preserve compatibility with existing verified records. |
| E4 verified deletion | high | patch | Same branch and consequence as B5; grouped with B5. |
| V1 digest verification | medium | patch | Pre-verified gap: tests only assert digest substring; add exact hash and digest mismatch rejection. |
| V2 disappeared writer | high | patch | Pre-verified gap: missing recorded-worker guard has no exercised Populate path; add repeated-callback no-replacement/budget assertions. |
| V3 reinstall observation | medium | patch | Pre-verified gap duplicates B9; strengthen lifecycle observation. |
| I1 source-content reading | false | reject | Approved intent explicitly uses a deterministic simulated fixture; source resolution/frozen invocation plus constant bytes are intentional, not real content transformation. |
| I2 absent proof in diff | medium | patch | Review snapshot predated the final evidence append. Completed live commands 25–39 now exist; synchronize records before completion. |
| I3 trust-test breadth | false | reject | Matrix accepts appropriate unit/API/cluster surfaces. Fake-client limits are explicit; no claim that all injected failures were cluster tested. |
| I4 bounded reproducibility | false | reject | Descriptive alignment with one fixed anonymous CSI/1Gi/RWO/one-attempt fixture, not a defect. |
| I5 simulation boundary | false | reject | Descriptive alignment: no bootability/platform support claim. |


### Resolution evidence

Every patch-routed row above is fixed and verified by focused regressions plus the final complete suite; I2 is resolved by the completed evidence/Agent Record. B1 is documented as HTTP-only support. Rejected rows retain their explicit scope rationale. No unresolved in-scope finding remains.

### Final gate follow-up

The first post-review deployment run caught a false failed projection during reinstall despite intact succeeded trusted state. Temporary API-read errors are now distinguished from corrupt state, with focused regression coverage. The strict lifecycle assertion was preserved. Full local checks, image rebuild and complete API/integration/Helm gates then passed; see final evidence.


## Verification

Ordered policy: clean start → baseline → approved implementation → thorough review/fixes → all final checks → records. Never commit/push implementation. Baseline command evidence is in the sibling evidence file: clean tree at the revision above; tooling suite 243 passed/87 subtests; product unit, integration and Helm deployment suites **not present at baseline**. Podman works with elevated runtime access; Kubebuilder is absent and host Go differs from the planned baseline.

Proposed targets, to implement and verify before documenting as working: `make fmt-check vet lint generate-check build test test-api test-integration helm-check helm-test`. Final integration must run real controller/worker/storage; helm-test must deploy and exercise lifecycle, not merely render. Run existing BMAD tooling tests again if affected. Keep exact commands, cwd, ordered exits and sanitized logs. Missing/failing final suites block built status. Thorough review uses the rendered review workflow; final audit must preserve this run's HEAD. Complete Agent Record and validate sprint-status.yaml against fresh tickets.py status. The user approved this plan and continued on 2026-11-02. All final gates passed after the last fix. Agent Record and derived board mirror are complete. HEAD remains the recorded baseline; all delivery changes are uncommitted for user acceptance.
