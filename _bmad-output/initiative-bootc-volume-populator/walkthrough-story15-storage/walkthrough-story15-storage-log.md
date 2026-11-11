# Review log: story15-storage

Target: [Story 1.5 storage walkthrough](walkthrough-story15-storage.md)

<!--
Append-only record of outcomes/decisions.
Main purpose: persisted context for resuming or analyzing
the review process. You're writing this log for consumption
by another LLM session.

Record decisions and their reasons, user constraints, unresolved
findings, and references needed to recover evidence. Link to large
results rather than copying them here.
This is NOT a transcript or internal deliberation.
The review narrative (the human-facing file) owns review blocks
and their statuses.
-->

## 1 — Review — initialized

Session: unavailable · Timestamp: 2026-11-10T15:38:48-03:00

- Action: Initialized human walkthrough at the uncommitted baseline after independent review fixes and final verification.
- Result: Full final local/kind checks and the four-positive/three-negative target matrix passed; human walkthrough is pending and no blocks are accepted.
- Evidence: [Final evidence](../../../docs/story-1.5-final-evidence.json); [Story 1.5 plan](../tickets/epic-prove-population-path/tickets/story-measure-and-enforce-the-candidate-storage-envelope-plan.md); baseline `98de389ce2fcde12c076152771af2ea03d0d075f`.
- Open: Human review of all seven blocks.

## 2 — Block 1 — accepted

Session: unavailable · Timestamp: 2026-11-10T15:45:12-03:00

- Action: Recorded user acceptance of Block 1 intent and advanced the walkthrough to Block 2.
- Result: Block 1 accepted; Block 2 current. No implementation changes, tests were not rerun, and no commits were made.
- Evidence: [Walkthrough narrative](walkthrough-story15-storage.md).
- Open: Continue human review from Block 2.

## 3 — Block 2 — accepted

Session: unavailable · Timestamp: 2026-11-10T15:49:34-03:00

- Action: Recorded user acceptance of Block 2 and advanced the walkthrough to Block 3.
- Result: Blocks 1–2 accepted; Block 3 current. No code changes, tests, or commits.
- Evidence: [Walkthrough narrative](walkthrough-story15-storage.md).
- Open: Continue human review from Block 3.


### 2026-11-10 — Block 3 correction authorized

The user rejected exact 20Gi output/10Gi raw admission and the measured-source allowlist: customized bootc images may have arbitrary sizes; manifest raw bytes must fit requested and usable capacity. User authorized implementation corrections and asked whether registry manifest retrieval enables controller-side pre-VM checking. Investigation distinguishes OCI metadata from generated osbuild planning, which currently needs local image content inside the isolated guest. Block 3 remains open; prior test results do not verify the corrected implementation.

## 4 — Block 3 — sizing correction

Session: unavailable · Timestamp: 2026-11-10T16:38:12-03:00

- Action: Updated the sizing narrative from the authorized plan amendment and correction evidence.
- Result: Implementation and independent review fixes are recorded complete; final live verification is running. The target matrix has not been reported as passed. No tests, code changes, or commits were made for this narrative update.
- Evidence: [Sizing correction plan](../tickets/epic-prove-population-path/tickets/story-measure-and-enforce-the-candidate-storage-envelope-plan.md); [sizing correction evidence](../../../docs/story-1.5-sizing-correction-evidence.json).
- Open: Complete final live verification and human review of Block 3.

## 5 — Final execution verification passed; walkthrough remains open

Timestamp: 2026-11-11T12:28:45.353362+00:00

- 2026-11-11 — Final dynamic-sizing execution verification passed: all four storage/binding cases, both negative cases, restored accepted settings and final state audit. The Filesystem/WFFC case was repeated with a fresh request because the earlier API outage lost measurement/verifier evidence; its original successful output was preserved. The repeat includes independent persisted verification, original PVC/PV handoff, bounded measurements and external consumer boot/shutdown. The final audit checked 12 retained legacy completions plus six matrix requests (18 total), with unchanged HEAD. No production code changed in this verification continuation. Human walkthrough Block 3 remains open; Blocks 4–7 remain unvisited; no commits or pushes.
- Evidence: [correction ledger](../../../docs/story-1.5-sizing-correction-evidence.json); resumed matrix and final audit exited 0.
- Next: Resume human walkthrough at Block 3; no additional acceptance is inferred.

## 6 — Block 3 — walkthrough resumed

Timestamp: 2026-11-11T12:30:08.789171+00:00

- Action: User requested the next block after successful final execution verification; resumed the current Block 3 sizing correction.
- Result: No new acceptance inferred. Blocks 1–2 remain accepted; Block 3 remains current; Blocks 4–7 remain unvisited. Narrative statuses and implementation are unchanged.
- Evidence: [Walkthrough narrative](walkthrough-story15-storage.md) and [correction ledger](../../../docs/story-1.5-sizing-correction-evidence.json).
- Open: Human review of Block 3.

## 7 — Block 3 accepted; Block 4 current

Timestamp: 2026-11-11T14:15:03.917484+00:00

- Action: Recorded explicit user acceptance of Block 3 and the request to continue with Block 4.
- Result: Blocks 1–3 are accepted; Block 4 placement and persisted verification is current; Blocks 5–7 remain unvisited. No implementation changes or commits.
- Evidence: [Walkthrough narrative](walkthrough-story15-storage.md).
- Open: Human review of Block 4.

## 8 — Block 4 accepted; Block 5 current

Timestamp: 2026-11-11T14:37:47.408135+00:00

- Action: Recorded explicit user acceptance of Block 4 and the request to continue with Block 5. Confirmed prior Block 3 acceptance remains recorded.
- Result: Blocks 1–4 are accepted; Block 5 compatibility and recovery is current; Blocks 6–7 remain unvisited. No implementation changes or commits.
- Evidence: [Walkthrough narrative](walkthrough-story15-storage.md).
- Open: Human review of Block 5.

## 9 — Block 5 accepted; Block 6 current

Timestamp: 2026-11-11T14:41:31.416319+00:00

- Action: Recorded explicit user acceptance of Block 5 and the request to continue with Block 6. Confirmed prior Block 4 acceptance remains recorded.
- Result: Blocks 1–5 are accepted; Block 6 acceptance harness is current; Block 7 remains unvisited. No implementation changes or commits.
- Evidence: [Walkthrough narrative](walkthrough-story15-storage.md).
- Open: Human review of Block 6.

## 10 — Block 6 accepted; Block 7 current

Timestamp: 2026-11-11T14:43:05.693908+00:00

- Action: Recorded explicit user acceptance of Block 6 and the request to continue with Block 7.
- Result: Blocks 1–6 are accepted; Block 7 periphery is current. No implementation changes or commits.
- Clarification: The original interrupted Filesystem/WFFC population succeeded, but its evidence was incomplete after cleanup. A fresh repeat fully passed all acceptance checks; nothing remains outstanding for that test.
- Evidence: [Walkthrough narrative](walkthrough-story15-storage.md) and [correction ledger](../../../docs/story-1.5-sizing-correction-evidence.json).
- Open: Human review of Block 7.

## 11 — Block 7 accepted; walkthrough complete

Timestamp: 2026-11-11T14:43:51.646750+00:00

- Action: Recorded explicit user acceptance of Block 7 and completion of the walkthrough.
- Result: All seven blocks are accepted; review is complete.
- Authorization: The user explicitly authorized committing everything. No commit was created by this background writer; the parent owns final verification and commit execution.
- Evidence: [Walkthrough narrative](walkthrough-story15-storage.md).
- Open: None within the walkthrough.
