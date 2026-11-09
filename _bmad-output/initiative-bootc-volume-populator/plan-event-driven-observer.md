---
title: Event-driven request observer and Helm regression repair
type: bugfix
created: 2026-11-08
status: built
baseline_revision: 7d8125be669e2b793423ff7acfc0de880114673b
route: full
route_source: auto
risk: high
review: quick
review_source: pinned
lenses_ran: [quick]
context:
  - /home/rspazzol/git/bootc-volume-populator/_bmad/custom/bmad-build.toml
  - /home/rspazzol/git/bootc-volume-populator/AGENTS.md
  - /home/rspazzol/git/bootc-volume-populator/_bmad-output/initiative-bootc-volume-populator/architecture-bootc-volume-populator/architecture-bootc-volume-populator.md
  - /home/rspazzol/git/bootc-volume-populator/_bmad-output/initiative-bootc-volume-populator/architecture-bootc-volume-populator/technical-design-bootc-volume-populator.md
---

<frozen-after-approval>
## Intent
Replace the global polling observer with event-driven, request-scoped reconciliation, then pass the actual Helm lifecycle test. The user explicitly approved this design and implementation on 2026-11-08, including continuation with existing uncommitted changes and repair of the failed baseline. Do not request those approvals again.

## Boundaries
Use controller-runtime with a compatible pinned version for Kubernetes/client-go v0.35.0. Keep lib-volume-populator unchanged and solely responsible for prime provisioning and PV handoff. Observe request ConfigMaps, original/prime PVCs, PVs and current Pod worker resources; do not implement the pending VM controller migration here. Preserve CAS, immutable identities, trusted completion, diagnostic repair, restart adoption and cleanup behavior. Keep watches scoped where practical and grant ConfigMap watch only within the protected namespace. No source Secret watch/read expansion. Watches trigger reconciliation, never authorize mutation. Event loss/reconnect and retryable API errors must converge safely. Do not simply increase timeouts, API QPS or delete old requests to hide contention. No commits or Git pushes. All newly built images must be published to quay.io/raffaelespazzoli/<image-name>; no direct cluster image loading. Parent owns publishing and live Helm execution.

## Scenarios
| State/event | Expected behavior |
| --- | --- |
| Existing requests at startup | Initial watch/cache synchronization schedules reconciliation and adoption |
| PVC/PV/worker or record changes | Only mapped requests are queued; changed original UID cannot authorize deletion or success |
| Many retained terminal requests | No periodic whole-store scan; unrelated callbacks are not blocked by a global scan |
| API read failure or cleanup pending | Bounded backoff/requeue, no fabricated durable failure |
| Forged annotation, corrupt record, stale worker | Existing diagnostic repair and trust checks remain effective |
| Shutdown or lost leadership | Observer exits under leader context; no competing library controller |
</frozen-after-approval>

## Authorization and baseline evidence
User instruction: "proceed with refactoring with the proposed better design. then rerun the helmchart test" follows the explicit request for authorization to continue with dirty files. This overrides clean-start and baseline-success gates for this repair only. Startup git status succeeded and was saved at /tmp/observer-start-status; pre-existing changes must be preserved. HEAD is the canonical baseline above. Previously recorded full code/unit/render checks passed; latest API and kind integration passed, Helm lifecycle exited 2 on fixture-e84892a1c577-output population timeout. Read-only investigation confirmed its attempt began 264 seconds after PVC creation, after the roughly 240-second test deadline, and its reader later exited 0. No new baseline success is claimed. Final required gates remain mandatory.

## Code Map
- internal/provider/observer.go: Observe polls every two seconds; observeOnce holds p.mu across all records and repeated live reads.
- internal/provider/provider.go: Populate, Complete, Cleanup share that mutex; project repairs untrusted annotations; cleanup validates UID/resourceVersion before deletion.
- internal/provider/recovery.go and internal/state/store.go: identity checks, CAS and crash recovery must survive.
- cmd/controller/main.go: client construction and leader callback start observer plus unchanged library controller.
- internal/provider/*test.go: existing observeOnce tests cover corrupt state, retries and reporting. Adapt test helper if needed without retaining production polling.
- charts/bootc-volume-populator/templates/rbac.yaml: ConfigMap permissions currently lack watch.
- test/helm/lifecycle.sh: invokes fresh integration run, upgrade, uninstall retention, reinstall/adoption and reader verification.

## Tasks and acceptance
- [x] Refactor observer and wiring using controller-runtime request reconciliation and indexed event mapping; avoid a global scan lock, including callback contention across requests.
- [x] Pin compatible dependencies and narrow RBAC changes; preserve chart schema/render behavior.
- [x] Add meaningful tests for mapping/update/delete, startup, retry/error recovery, shutdown and retained-request contention; run race tests and retain existing security/recovery tests.
- [x] Parent publishes a digest-pinned controller image to Quay and updates isolated /tmp fixture values, then runs actual integration and Helm lifecycle against the existing kind fixture with old records retained.
- Given retained requests, when a fresh fixture claim is requested, then it completes under the unchanged deadline and Helm install/upgrade/uninstall/reinstall checks pass.
- Given transient reads, identity changes or untrusted annotations, when reconciliation occurs, then durable results remain trusted and only owned resources are affected.

## Verification
From repository root, use GOPATH=/tmp/bootc-go GOMODCACHE=/tmp/bootc-gomod GOCACHE=/tmp/bootc-gocache. Run make fmt-check vet lint generate-check build test helm-check, then bounded make test-api test-integration helm-test. Run focused prototype tests if touched. Parent records exact command outputs and exits, reviews diff, updates Story 1.2 records and derived sprint status. Any failed gate remains blocked.

## Implementation Notes

## Plan Change Log

## Review Triage Log

- Medium / patch: returning immediately on PVC projection failure prevented independent terminal cleanup. Verified against previous observer and ownership-safe cleanup implementation. Repair must attempt both projection and cleanup and retain retry errors; implementer adding regression.

### Final verification, ordered after review fix
- Reviewer confirmed the terminal cleanup fix and regression test; no introduced bug found by inspection.
- Repository root: `GOPATH=/tmp/bootc-go GOMODCACHE=/tmp/bootc-gomod GOCACHE=/tmp/bootc-observer-gocache timeout 600 make fmt-check vet lint generate-check build test helm-check` EXIT 0. Log: /tmp/bootc-observer-refactor/final-local.log. Full race suite and actual HTTP watch lifecycle test included.
- Direct static image build initially selected ambient Go 1.26.10 and failed version check; rerun with `GOTOOLCHAIN=go1.27.3` EXIT 0. No source workaround for toolchain/cache failures.
- Production controller image built for Quay; publication and anonymous access verification pending. Live Helm gate remains unpassed until its rerun completes.

- Image publication EXIT 0: quay.io/raffaelespazzoli/bootc-volume-upload-controller@sha256:85b6f126d4b2cc87c400512e7849fd4c24d632f586632498e6dbc3390e03f79c. User made repository public; anonymous digest inspection EXIT 0. No direct cluster image load. Existing fixture worker/source images were reused, not rebuilt.
- `timeout 120 make test-api` EXIT 0.
- `timeout 900 make test-integration helm-test` running with the published controller digest and unchanged timeouts; retained records were not deleted.

### Completed live verification
- Repository root: `timeout 900 make test-integration helm-test` EXIT 0 after final reviewed code; /tmp/bootc-observer-refactor/final-cluster.log. Fresh integration request verified in 92 seconds including leader startup/adoption; Helm request verified in 32 seconds. Population deadline unchanged at approximately 240 seconds.
- Actual Helm upgrade, uninstall retention, reinstall/adoption, trusted-record identity, one-attempt preservation and independent remount verification passed. All 22 baseline record UIDs remain present. No old-request cleanup hid the contention.
- Portable summary: docs/observer-helm-evidence.json and docs/observer-helm-regression.md. This is simulated fixture evidence, not additional VM conversion/platform support proof.
- Final review: one medium cleanup regression fixed; follow-up inspection found no introduced bug. Full local/race and live gates passed after fix.
- Canonical HEAD unchanged; no commits or Git pushes. Uncommitted; awaiting user review and commit.
