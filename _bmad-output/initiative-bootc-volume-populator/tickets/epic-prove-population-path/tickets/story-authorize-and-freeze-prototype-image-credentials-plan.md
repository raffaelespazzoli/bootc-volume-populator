---
title: Authorize and freeze prototype image credentials
type: feature
ticket: 3
created: '2026-11-09'
status: built
baseline_revision: '273d97e795f282048eaae8cba475b167514d7a64'
route: full
route_source: auto
risk: high
review: thorough
review_source: pinned
lenses_ran: [blind-hunter, edge-case-hunter, verification-gap, intent-alignment]
review_loop_iteration: 0
context:
  - /home/rspazzol/git/bootc-volume-populator/_bmad/custom/bmad-build.toml
  - /home/rspazzol/git/bootc-volume-populator/AGENTS.md
  - /home/rspazzol/git/bootc-volume-populator/_bmad-output/initiative-bootc-volume-populator/architecture-bootc-volume-populator/architecture-bootc-volume-populator.md
  - /home/rspazzol/git/bootc-volume-populator/_bmad-output/initiative-bootc-volume-populator/architecture-bootc-volume-populator/technical-design-bootc-volume-populator.md
  - /home/rspazzol/git/bootc-volume-populator/_bmad-output/initiative-bootc-volume-populator/architecture-bootc-volume-populator/shared-contracts-v1.md
---

<frozen-after-approval reason="human-owned intent — do not modify unless human renegotiates">

## Intent

Extend the real-controller fixture tracer with authorized explicit/default/anonymous registry credentials, frozen source digests, rotation-tolerant default credentials, keyed content observations and safe copy cleanup. Supply reusable prerequisites for private conversion and later corrective-input reopening.

## Boundaries & Constraints

Always preserve the two-field API, provider-owned handoff, trusted records, one writer, UID-checked ownership, token-free workers and read-only credential mounts. Explicit credentials use owned copies; defaults remain directly mounted and never copied/deleted. Keep keys controller-only and failures sanitized. Preserve verified/succeeded work on key loss.

Never implement VM integration, real private conversion, general retry/reopening or abandonment recovery here; those remain later stories. Keep retryLimit=0 and label fixture output simulated. No ambient registry credentials, namespace-wide source Secret reads, raw credential hashes, secret-bearing diagnostics or Git commits/pushes.

## User Decisions (2026-11-09)

- Approved: administrator-managed namespace Roles grant controller get on individually named explicit Secrets. All authorized datasource/PVC creators in that namespace may select granted Secrets; individual-creator authorization is outside this design.
- Required: selected source credentials may rotate out of band. Re-read the selected Secret for every newly created PVC; never require immutable source/default Secrets or reuse a process-wide credential cache. An immutable controller fingerprint key remains a separate existing requirement.
- Approved clarification: default credentials may rotate between preflight and startup or during use. Keep direct mounts; do not copy defaults, require a snapshot, or reject a content mismatch. Explicit request-owned copies remain isolated; no source-copy rotation synchronization is required.

</frozen-after-approval>

## Code Map

Reuse reservation, recovery and cleanup in `internal/provider`; extend strict schemas in `internal/state/record.go`. Preserve bounded resolution in `internal/source/reference.go`, exact mount checks in `internal/worker/pod.go`, and simulated output in `cmd/fixture-worker/main.go`. Controller startup currently discards the key and rejects defaults. Keep library RBAC unchanged.

## Tasks & Acceptance

- [x] `internal/credentials/*.go` and tests — selection, both formats, exact contract HMAC encoding/key checks and sanitized errors.
- [x] `internal/source/reference.go` and tests — scoped authenticated resolution without ambient fallback or credential redirects.
- [x] `internal/state/record.go` and tests — credential identity, copy reference and observations; reject malformed state and preserve legacy completed records.
- [x] `internal/provider/{provider,recovery}.go` and tests — authorization, frozen reservation/copy recovery, normal cleanup and key-loss guards.
- [x] `internal/worker/pod.go`, `cmd/fixture-worker/main.go` and tests — read-only selected mount, authenticated manifest verification and rotation-tolerant default consumption; preserve simulated output.
- [x] `cmd/controller/main.go`, `internal/provider/rbac.go`, chart templates/values/schema — key validation, selected default and narrow approved access; regenerate RBAC.
- [x] `test/integration/credentials.sh`, `Makefile`, existing integration/Helm scripts — real-controller credential matrix, negative access, rotation/restart, cleanup and canary leakage checks using isolated test credentials.
- [x] `docs/kind-fixture.md`, story Agent Record and sprint mirror — document grants, key retention/recovery, evidence and limitations.

Acceptance:
- Given each selection and Secret format, when a request runs, then authenticated resolution and worker access succeed only with valid authorized credentials.
- Given invalid or unauthorized credentials, when preflight runs, then no fallback/copy/worker occurs and diagnostics contain no canary secret.
- Given out-of-band rotation of the same Secret, when a new PVC is admitted, then it reads and uses the new credentials; a directly mounted default may also rotate before startup or during use without a content-mismatch rejection, attempt restart or budget reset. Actual authentication failures remain failures without fallback.
- Given metadata edits or changed key material including reused keyId, when observations run, then metadata leaves tokens unchanged and key mismatch preserves budget/state with recovery required.
- Given normal completion, when cleanup finishes, then only owned copies are deleted, the original PVC binds correctly, and unrelated access/mutation is denied.

## Implementation Notes

2026-11-09: propagated the user rotation clarification to AD-8, technical design and shared contracts. No implementation started at that checkpoint.

2026-11-09: user approved the complete plan and continued; implementation started.

## Plan Change Log

## Review Triage Log

### Thorough review, pass 1

All four lenses reported. Each finding is retained individually below. Verdicts: high 3, medium 4, low 4, false 8. No intent or plan loopback: accepted fixes are bounded guards/tests within approved contracts; no public surface change.

| ID | Verdict | Route | Evidence / disposition |
|---|---|---|---|
| B1 transient selected-Secret reads | high | patch | preflight converts every GET error to CredentialUnavailable; Populate then calls Fail. Preserve transient/auth-session API errors without saving failure/observation; NotFound/Forbidden remain selected-input failures. |
| B2 key loss blocks startup completion | false | reject | Mounted valid key was already a startup prerequisite before this change. Replacement with a valid projected key starts normally; Complete preserves trusted completion without comparing keys. Missing key preserves state until administrator restores it; no new promise of keyless startup is adopted. Clarify documentation. |
| B3 default mounts extra data keys | high | patch | SecretVolumeSource has no Items restriction. Project only the selected supported data key; test unrelated fields cannot enter the mount. |
| B4 crash before copy plus rotation | low | patch | Recovery-required is deliberate frozen-input protection, not a wrong result. Document restoration/abandonment for this specific gap; never silently re-resolve accepted inputs. |
| B5 empty explicit name observation | false | reject | API CRD rejects empty/missing names before storage. No reachable API object bypass was demonstrated. Schema-invalid fixtures do not establish a runtime bug. |
| B6 accepted input with non-present observation | medium | patch | Record.Validate compares source fields but not Source.State. Reject non-present accepted-input observations with a focused malformed-record test. |
| B7 transient recovery-copy reads | medium | patch | recoverResources converts copy GET errors to ErrRecovery while neighboring reads preserve API errors. Preserve internal error identity; external reconciliation still sanitizes. |
| B8 active explicit restart coverage | low | patch | Existing runtime restart is between requests. Add a focused provider reload test for accepted explicit copy/input rather than new cluster orchestration; no demonstrated runtime failure. |
| B9 default rotation after preflight coverage | low | patch | New-PVC rotation and helper tests pass, but add a focused accepted-default/pre-worker-consumption regression proving no content-equality gate. Real projection timing is not a promised instantaneous update. |
| B10 worker canary surfaces omitted | low | reject | Inspection shows Pod args/mounts carry identity only and worker result is a closed enum structure. Existing missing cluster scan is real, but adding capture orchestration for quickly deleted Pods is disproportionate without a demonstrated leak. Worker executable failure test below will inspect result/stdout/stderr for canaries. |
| E1 transient Secret GET | high | patch | Same demonstrated defect as B1; retain this row and group the fix with B1. |
| V1 worker rejection/output boundary | medium | patch | Pre-verified gap: existing failure integration stops before worker creation; helper-only unit tests cannot detect run bypass. Execute worker against rejection; require nonzero exit, fixed result and no output. |
| V2 interrupted credential-copy record write | medium | patch | Pre-verified gap: existing create/write-window tests cover scratch/worker only. Extend them for credential copy discovery, ownership, original preservation and unchanged budget. |
| I1 rotation surfaces | false | reject | Descriptive distinction is accurate; user allowed default rotation and required new-PVC freshness, not continuous reauthentication in a one-read fixture. B9 strengthens the accepted-input boundary. |
| I2 digest/restart surfaces | false | reject | Existing persisted digest and immutable invocation contracts remain; B8 covers credential-specific reload. No contrary behavior established. |
| I3 corrective observations | false | reject | Explicitly prerequisites for later reopening; retryLimit=0 and frozen observations are approved scope. |
| I4 authorization boundary | false | reject | Named namespace grants, not individual-creator identity, were explicitly approved. |
| I5 cleanup boundary | false | reject | Normal cleanup and safe copy recovery are this story; broader abandonment policy remains deferred. V2 covers the new recovery branch. |
| I6 private conversion boundary | false | reject | Intent is fixture tracer and prerequisites. Basic-auth manifest evidence is documented; no private conversion or token-service compatibility claim. |


## Verification

Policy: clean start, passing baseline, implementation, thorough review/walkthrough, final suites, records. Never commit or push. No built status until all required final checks pass. User separately authorized writable temporary Go caches.

Baseline (2026-11-09), repository-root cwd: clean status; HEAD above. `make test` exited 2 (read-only cache); partial cache relocation also exited 2. Authorized retry with `GOPATH=/tmp/bootc-story13-gopath GOMODCACHE=/tmp/bootc-story13-gomod GOCACHE=/tmp/bootc-story13-gocache make test` exited 0 (78 prototype tests, format gates, Go race tests). Log: `/tmp/bootc-story13-baseline-test.log`. `make test-api test-integration helm-test` exited 0 before this retry; unchanged code.
Final: use those cache variables for `make fmt-check vet lint generate-check build test helm-check`, then `make test-api test-integration helm-test` and the new credential matrix. Record commands, ordering and exit codes. Final audit requires unchanged HEAD and complete Agent Record; changes remain uncommitted for user review.

### Post-review verification (ordered)

- Implementer fixed B1/B3/B4/B6/B7/B8/B9/E1/V1/V2; focused edited-package tests passed, exit 0 (`/tmp/bootc-story13-review-fixes-tests.log`). B10 receives worker executable canary assertions through V1 without extra cluster capture orchestration.
- Parent inspected fixes. Initial `make fmt-check vet lint generate-check build test helm-check` stopped at formatting, exit 2; `make fmt fmt-check vet lint generate-check build test helm-check` then passed, exit 0 (`/tmp/bootc-story13-post-review-static.log`).
- `./hack/kind/build-images.sh` passed with required Podman sandbox access, exit 0 (`/tmp/bootc-story13-post-review-images.log`).
- `make test-api test-integration helm-test test-credentials` is running against these rebuilt images (`/tmp/bootc-story13-post-review-cluster.log`); no final exit claimed yet.
- Commands run from repository root with `GOPATH=/tmp/bootc-story13-gopath GOMODCACHE=/tmp/bootc-story13-gomod GOCACHE=/tmp/bootc-story13-gocache`. All production fixes precede these checks.

### Final verification and walkthrough blocker

The parent post-review `make test-api test-integration helm-test test-credentials` completed with exit 0. Every strengthened credential case passed, including actual registry-password rotation, controller restart, new explicit/default PVCs, old-password rejection without fallback, both formats, copy cleanup and canary assertions. The earlier pending entry is superseded by this terminal result. A subsequent read-only Helm-values comparison verified ordinary fixture source/default settings and the rebuilt controller/worker digests were restored. `git diff --check` passed and HEAD remains `273d97e795f282048eaae8cba475b167514d7a64`.

Implementation and automated thorough review are complete. Human walkthrough remains unperformed: invoking `uv run --no-cache /home/rspazzol/git/bootc-volume-populator/_bmad/scripts/render_skill.py --project-root /home/rspazzol/git/bootc-volume-populator --skill /home/rspazzol/.agents/skills/bmad-walkthrough` returned `HALT: generation output hash mismatch: /home/rspazzol/git/bootc-volume-populator/_bmad/render/bmad-walkthrough/bootc-volume-populator-57989513a7d0/0f68e38a718208730592/step-03-walkthrough.md`. The skill mandates stopping on HALT; no workflow source was bypassed or repaired. Plan remains blocked rather than built pending this approved review gate.

All changes are uncommitted; awaiting user review and commit. No Git commit or push occurred.

### Walkthrough tooling repaired, 2026-11-09

User authorized repair and walkthrough. The cached generated step-03 differed only in trailing whitespace; the renderer code and installed skill were correct. Preserved the previous generation at `/tmp/bootc-walkthrough-cache-backup-4s1j5cv9/0f68e38a718208730592`, regenerated through the skill entrypoint successfully, and independently verified all five output hashes against the manifest. No renderer or product source changed. Previous blocker is resolved; status is in-review while human walkthrough blocks await acceptance. Existing final product test evidence remains valid.

Repair audit: the restored generated step-03 is tracked. Its canonical installed template ends in a trailing space, so `git diff --check` reports that one generated-file whitespace warning. Retained the canonical bytes so all manifest hashes remain valid; trimming generated output without regenerating its manifest recreates the original failure. No product file changed during this repair.

### Human walkthrough accepted and build finalized, 2026-11-09

User explicitly accepted all eight walkthrough blocks and wrapped up the review. Narrative/log: [walkthrough](../../../walkthrough-story-1-3-credentials/walkthrough-story-1-3-credentials.md). No product code changed during the walkthrough; the passing post-review product verification remains current. Generated-cache repair restored manifest-valid bytes, retaining the documented single canonical trailing-space warning. All build/review/verification/record gates are satisfied. Status is built, not done; initiative/epic closure remains user-owned. All implementation and documentation remain uncommitted; awaiting user review and commit.

### Subsequent commit authorization, 2026-11-09

After the build and all walkthrough blocks were accepted, the user explicitly instructed “commit everything”. That instruction authorizes this separate commit operation and supersedes the build workflow’s no-agent-commit restriction for this operation only. Earlier uncommitted/unchanged-HEAD statements describe the completed build audit before this authorization. No push requested.
