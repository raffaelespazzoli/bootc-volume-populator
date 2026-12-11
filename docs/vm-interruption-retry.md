# VM worker interruption and fresh-storage retry

Experiment on etl7, 2026-11-08. All live stages below passed, completing Story 1.2's interruption/retry criterion for the fresh-storage strategy. It does not implement production controller retry or in-place prime reset.

## Procedure and observed evidence

1. Start a real conversion with the same pinned Fedora Cloud worker OS, Fedora bootc source and Image Builder worker used for the successful VM experiment. Allocate fresh 40Gi scratch/20Gi output ontap-san Block PVCs.
2. After raw conversion and GPT/hash verification, enable the explicit test-only partial-copy hook: write/fsync 64 MiB to output, read it back and compare its hash with the raw artifact prefix, emit an identity-bound fault marker, and pause before any remaining write or success record.
3. Observe the owned VM/VMI/launcher still running, then request Halted with an atomic VM UID check. Require terminal/absent old workers and a namespace-wide absence of active Pod/VMI users of both claims. API errors fail closed.
4. Run an offline read-only diagnostic against the retained partial disk. Require matching persisted prefix SHA256 and full-output verification rejection. The diagnostic must fail if the disk unexpectedly passes as a complete artifact.
5. Refresh old ownership/halted/claim-user checks. Retry with a new UUID and fresh VM, cloud-init Secret and PVC identities. Use identical source/tooling pins with the fault flag disabled. Require full conversion, GPT/hash verification, fsync copy/readback, a valid result and terminal success.
6. Independently attach the retry output read-only in another utility VM and verify GPT/SHA256 after the retry writer exits.

Interrupted run: `d5dd9939-3ca2-4289-9954-a21dd661d644`. Its raw intermediate was 10 GiB; exactly 67108864 bytes were copied/flushed to output. An independent observer captured the matching Running VMI/launcher before the UID-bound halt. No conversion success was accepted; old writer cessation was confirmed.

The fault process was already running when review added an extra fresh-running guard to the reusable harness. The independent observer executed that validation and saved `parent-pre-halt.json` for this live trial. The updated harness now retains `interruption-pre-halt.json` itself. This prevents a guest that already timed out from being mislabeled as a deliberate host interruption.

Partial diagnostic: `3e16d2ea-665f-4d90-a422-d8fac4c48192`. It confirmed the 64 MiB prefix checksum and rejected full output with `missing GPT header` (the backup header at the 10 GiB artifact boundary was not copied). Its result explicitly says `fullOutputAccepted: false`; diagnostic exit0 means rejection worked, never that the disk is ready. The diagnostic VMI/launcher completed and powered off.

Fresh retry: `ef1a7c38-c7c2-47ef-8c50-b206192d7ec3` succeeded with all resource names/UIDs distinct from the interrupted attempt. It produced and verified 10737418240 bytes, copied/fsynced all bytes to its new output PVC, matched the readback checksum, emitted a valid success record and powered off. VMI and launcher completed successfully.

Independent retry verifier `a102cb1b-b51b-4106-8d2d-1f715967dfd9` attached output PVC UID `c24ad8a2-1c10-41d3-bf8b-ff1098165908` read-only after writer exit. Primary/backup GPT checks and SHA256 matched `e56a15f2cda902ace3b438662721aea8a62fb137ba78dd6969c80c5615a9bd02` over exactly 10 GiB. It emitted a valid result, powered off, and its VMI/launcher reached Succeeded.

The interruption, negative diagnostic, retry and independent verifier host procedures all exited zero in their respective modes. The original successful output from `3567a01d` was not modified. The Helm lifecycle verification subsequently passed after the event-driven observer refactor (see [regression evidence](observer-helm-regression.md)); the minikube migration assessment is recorded separately in [VM test environment](vm-test-environment.md).

## Scope and limitations

This proves discard-and-retry with fresh storage, not resuming or resetting partial output in place. The interrupted claims remain retained and cannot become successful output. Only the fresh successful attempt can qualify for completion. Production one-writer coordination, versioned VM identity/result delivery and lib-volume-populator prime handoff remain implementation work under AD-18.

Generated disk checksums may differ between independent conversions because the disks contain generated filesystem/partition identities and installation metadata. Each attempt must match its own verified raw artifact, not a previous attempt's hash; both attempts use the same source digest.

The test uses the already proven Fedora Cloud OS image. It does not claim the adopted Fedora bootc-derived worker-appliance build pipeline has been implemented. No node security changes, new SCCs or image builds are needed for this test.

## Reproduction and review

Reproduction uses `--test-fault-after-partial-copy`, `render-partial.py --check-live`, a fresh retry and independent verification. The VM harness notes are at `hack/prototype/vm/README.md`. [Machine-readable evidence](vm-interruption-evidence.json) preserves identities, pre-halt running observations, cessation checks, partial rejection and retry linkage. Temporary full run directories are recorded there. Resources remain available for diagnosis; no commits or cleanup were performed.

Focused validation: 16 VM harness tests, 5 verifier tests, 4 partial-diagnostic tests and 19 prior prototype tests passed (44 total). Shell syntax, Python compilation and whitespace checks passed. Quick review identified the already-terminal-worker edge case; it was fixed and tested, with no further concrete findings reported.
