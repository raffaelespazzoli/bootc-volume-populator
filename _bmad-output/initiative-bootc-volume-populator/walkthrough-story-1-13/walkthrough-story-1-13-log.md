# Review log: Story 1.13

Target: uncommitted Story 1.13 diff against `89663ee35c6fd81521526a1c23c629a8311630af`.

<!-- Append-only review record. The narrative owns block status. -->

## 1 — Story 1.13 — walkthrough setup

Session: unavailable · Timestamp: 2026-11-13T12:01:44-05:00

- Action: Read the rendered walkthrough log template, the Story 1.13 ticket and plan context, and representative contract, provider, worker, launcher, guest, verifier, architecture, and evidence files; created the walkthrough narrative and this log.
- Result: Walkthrough initialized with eight unchecked blocks. Block 1 is current; blocks 2–8 are unvisited. No block has been accepted. No implementation, status, or commit files were changed; no tests were run and no acceptance occurred.
- Evidence: [walkthrough narrative](walkthrough-story-1-13.md); [Story 1.13 ticket](../tickets/epic-prove-population-path/tickets/story-run-conversion-in-a-pod-hosted-appliance-with-a-go-worker.md); baseline `89663ee35c6fd81521526a1c23c629a8311630af`.
- Open: User walkthrough and explicit acceptance of each block.

## 2 — Narrative authoring — correction

Session: unavailable · Timestamp: 2026-11-13T12:03:16-05:00

- Action: Corrected repository-relative links in the narrative, removed the paraphrase preceding the verbatim story description, and revised the broad-strokes block to use the five specified entrypoints.
- Result: Authoring correction only; all eight blocks remain unchecked, with block 1 current. No human acceptance occurred.
- Evidence: [walkthrough narrative](walkthrough-story-1-13.md).

## 3 — Scope clarification

Session: unavailable · Timestamp: 2026-11-14T07:08:00-05:00

- Action: Recorded the requested concise clarification after confirming acceptance-index post-acceptance review status is built with full verification passed.
- Result: The appliance is intended to work across all prior use cases, but independence from OpenShift Virtualization is not established. Chart values still request and limit `devices.kubevirt.io/kvm`; [`cmd/controller/main.go`](../../../cmd/controller/main.go#L108-L114) always configures `VMClient`; and [`internal/provider/appliance.go`](../../../internal/provider/appliance.go#L355) lists VMIs when that client is present, propagating API errors. The new worker uses a direct QEMU Pod and creates no VM, but KVM provisioning and KubeVirt API coexistence remain dependencies. No operator-free test proved independence.
- Evidence: [acceptance index](../tickets/epic-prove-population-path/acceptance-index.md); [controller setup](../../../cmd/controller/main.go#L108-L114); [appliance provider](../../../internal/provider/appliance.go#L355).
- Scope: Clarification only; no implementation changes or tests executed. No blocks accepted.

## 4 — User-authorized appliance API discovery improvement

Session: unavailable · Timestamp: 2026-11-14T07:17:10-05:00

- Action: Updated the block 6 explanation to describe fresh KubeVirt API discovery, conditional VMI inspection, fail-closed discovery/list handling, preserved Pod checks and legacy VM recovery, and the remaining external KVM provisioning requirement.
- Result: The provider skips VMI inspection only when served KubeVirt APIs are absent; unsupported-only VMI versions and discovery/list errors fail closed. Block 6 is marked changed during review, remains unchecked, and block 1 remains current. No block was accepted.
- Evidence: [walkthrough narrative](walkthrough-story-1-13.md); [appliance provider](../../../internal/provider/appliance.go); [API discovery tests](../../../internal/provider/appliance_discovery_test.go).
- Validation: In progress. Go 1.27.3 caches are being restored after reboot; initial setup failures are not passing test results. No tests have passed or been reported as executed in this entry.

## 5 — Optional KubeVirt validation outcome

Session: unavailable · Timestamp: 2026-11-14T07:23:39-05:00

- Action: Recorded the focused optional-KubeVirt discovery tests and full local validation outcome from the acceptance index.
- Result: The focused race-enabled test passed all 14 table cases plus the late-installation regression. Full `make test fmt-check vet lint generate-check build helm-check` passed with exit 0, covering the complete Go race and Python suites, formatting, vet/lint, generation consistency, build, and Helm lint/render. Toolchain and read-only cache setup failures were resolved and were not product failures. The plan-in-review mirror is synced; HEAD is unchanged.
- Evidence: [acceptance index](../../../docs/story-1.13-acceptance-index.json#L2419); [focused and full-run log](../../../bin/story113-optional-kubevirt-local.log).
- Boundary: No image was republished or deployed. Validation of an updated controller deployment remains outstanding. No block was accepted.
