---
id: 3
type: story
title: "Authorize and freeze prototype image credentials"
parent: epic-prove-population-path
covers: [R1, R2, R7, R8, R9, R10]
after: [2]
hitl: false
risk: high
---

# Authorize and freeze prototype image credentials

## Description

Extend the tracer controller/chart and worker adapter prerequisites with explicit/default/anonymous credential selection, both supported Secret formats and enforceable authorization before inward copying. Extend story 1 namespace protection with credential authorization and unrelated-resource denials, freeze accepted digest/credential consumption, mount only request credentials read-only and give workers no API token. Implement the approved controller-only keyed content fingerprint, immutable retained key validation and key-loss recovery behavior; never fall back from invalid selected credentials. Include normal credential-copy cleanup and safe credential diagnostics. Supply private-image inputs to story 4 and correction observations to story 6.

## Requirements

Verify: Run unit/API checks and a real-controller kind credential matrix: authorized selection succeeds, both formats work, invalid or unauthorized selection fails without fallback, unrelated Secret/PVC access and tenant workload mutation are denied, and no credential or fingerprint key bytes appear in logs/events/records/output. Metadata-only edits leave the content token unchanged; key replacement cannot reset state.

## References

- parent — _bmad-output/initiative-bootc-volume-populator/tickets/epic-prove-population-path/epic-prove-population-path.md

## Agent Record

### Identity and baseline

Codex primary agent with a context-free implementation subagent and four independent review lenses. Full canonical starting revision: `273d97e795f282048eaae8cba475b167514d7a64`; unchanged at final audit. User approved the plan and implementation.

### Implementation

Added explicit/default/anonymous selection, both Kubernetes Docker credential formats, named-Secret RBAC enforcement, bounded authenticated fixture manifest resolution, controller-only HMAC observations, immutable explicit copies, ownership-checked recovery and cleanup, and read-only selected-key worker mounts. New PVCs reread mutable credentials; defaults remain directly mounted and may rotate during use. No datasource API expansion.

### Decisions and deviations

User approved namespace/name RBAC grants for explicit Secrets and explicitly rejected immutable defaults and per-request default snapshots. Updated AD-8, technical design and shared contracts accordingly. Fingerprint key remains immutable and controller-only. Resolver remains the bounded Basic-auth fixture adapter; no token-service registry support or real private conversion claim. Temporary Go caches and Podman access were used for verification. Normal copy recovery retains fail-closed manual intervention when accepted bytes are lost before a copy is created.

### Baseline and final tests

Exact commands, ordering, failures/corrections and exit codes are in the sibling plan. Baseline passed after user-authorized cache relocation. Post-review full formatting, vet/lint, generation, build, 78 prototype tests, Go race tests and Helm render suite passed, exit 0. Rebuilt images passed, exit 0. Final API, real-controller kind population, Helm upgrade/uninstall/reinstall and strengthened credential matrix passed, exit 0. Actual password rotation and rejected-old-password no-fallback were tested. Final fixture configuration was restored and checked. No required automated suite was skipped. Final logs: `/tmp/bootc-story13-post-review-static.log`, `/tmp/bootc-story13-post-review-images.log`, `/tmp/bootc-story13-post-review-cluster.log`.

### Review findings and dispositions

Blind hunter, edge-case hunter, verification-gap and intent-alignment lenses completed. Every finding has an individual verdict/evidence row in the plan. Fixed transient Secret reads causing durable failures, copy-read error classification, excessive Secret projections and inconsistent accepted observations. Added executable worker rejection/no-output/leak tests, interrupted-copy save recovery, accepted-attempt reload and late-default-rotation tests. Focused tests and complete post-review verification passed. No deferred-work entry was introduced; broader retries, VM integration and production registry support remain previously deferred scope.

### Remaining risks and review

Output is simulated; retryLimit remains zero. Failed prime/finalizer retention and manual recovery remain the established library limitation. Namespace grants authorize all permitted datasource/PVC creators in that namespace, not an individual creator. The earlier generated-workflow hash blocker was repaired on 2026-11-09 by preserving and regenerating the cache. All generated hashes now verify. Human walkthrough is complete; the user explicitly accepted all eight blocks.

### Changed files

- `Makefile`
- `_bmad-output/initiative-bootc-volume-populator/architecture-bootc-volume-populator/architecture-bootc-volume-populator.md`
- `_bmad-output/initiative-bootc-volume-populator/architecture-bootc-volume-populator/shared-contracts-v1.md`
- `_bmad-output/initiative-bootc-volume-populator/architecture-bootc-volume-populator/technical-design-bootc-volume-populator.md`
- `_bmad-output/initiative-bootc-volume-populator/sprint-status.yaml`
- `_bmad-output/initiative-bootc-volume-populator/tickets/epic-prove-population-path/tickets/story-authorize-and-freeze-prototype-image-credentials-plan.md`
- `_bmad-output/initiative-bootc-volume-populator/tickets/epic-prove-population-path/tickets/story-authorize-and-freeze-prototype-image-credentials.md`
- `charts/bootc-volume-populator/templates/rbac.yaml`
- `charts/bootc-volume-populator/values.schema.json`
- `charts/bootc-volume-populator/values.yaml`
- `cmd/controller/main.go`
- `cmd/fixture-worker/main.go`
- `cmd/fixture-worker/main_test.go`
- `cmd/fixture-worker/registry.go`
- `config/rbac/role.yaml`
- `docs/kind-fixture.md`
- `internal/credentials/credentials.go`
- `internal/credentials/credentials_test.go`
- `internal/provider/credentials.go`
- `internal/provider/credentials_test.go`
- `internal/provider/provider.go`
- `internal/provider/rbac.go`
- `internal/provider/recovery.go`
- `internal/source/reference.go`
- `internal/source/reference_test.go`
- `internal/state/observation.go`
- `internal/state/record.go`
- `internal/state/record_test.go`
- `internal/state/store.go`
- `internal/worker/pod.go`
- `internal/worker/pod_test.go`
- `test/integration/credentials.py`
- `test/integration/credentials.sh`

Additional walkthrough artifacts:
- `_bmad-output/initiative-bootc-volume-populator/walkthrough-story-1-3-credentials/walkthrough-story-1-3-credentials.md`
- `_bmad-output/initiative-bootc-volume-populator/walkthrough-story-1-3-credentials/walkthrough-story-1-3-credentials-log.md`

No files deleted.

### Completion notes

Implementation, automated review and post-review verification complete; human walkthrough accepted in full after verified generated-cache repair. Status authority is the plan; sprint-status.yaml is its derived mirror. All changes remain uncommitted; awaiting user review and commit. No commits or pushes performed.

### Walkthrough repair

Only cached generated output required repair: trailing-whitespace drift in step-03. Original preserved under `/tmp/bootc-walkthrough-cache-backup-4s1j5cv9/0f68e38a718208730592`; regeneration and all five manifest-hash checks passed. No renderer/product code changes and no repeated product tests needed. Added walkthrough narrative/log under `walkthrough-story-1-3-credentials/`; all eight blocks were subsequently accepted by the user.

Repair changed-file addition: `_bmad/render/bmad-walkthrough/bootc-volume-populator-57989513a7d0/0f68e38a718208730592/step-03-walkthrough.md` was restored to canonical template bytes. This retains one template trailing-space warning from `git diff --check`; all generated manifest hashes verify.

### Final acceptance

User accepted blocks 1–8 and wrapped up the walkthrough. Plan is built; no epic closure or done status was inferred. Required post-review automated checks passed; no product files changed during the walkthrough. HEAD remains `273d97e795f282048eaae8cba475b167514d7a64`. No commits or pushes; uncommitted; awaiting user review and commit.

### Subsequent commit authorization, 2026-11-09

After the build and all walkthrough blocks were accepted, the user explicitly instructed “commit everything”. That instruction authorizes this separate commit operation and supersedes the build workflow’s no-agent-commit restriction for this operation only. Earlier uncommitted/unchanged-HEAD statements describe the completed build audit before this authorization. No push requested.
