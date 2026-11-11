# Story 1.5 storage walkthrough

Review status: complete. All seven blocks are accepted by the user.

## Block 1 — Intent and scope [x] (accepted)

> Extend the integrated path with measured scratch/output sizing and supported-candidate checks for volume/access modes, storage classes, selected-node propagation and two-volume topology including WaitForFirstConsumer. Measure representative conversion duration, CPU, memory and temporary storage; implement diagnostic rejection of undersized/incompatible combinations based on evidence, not compressed image size. Human platform/storage owners supply candidate classes and images. Untested combinations remain unsupported; publish candidate limitations consumed by epic 2, not an epic 4 release-support claim. Story 1.4 deliberately starts with real Block/RWO (20Gi output, 40Gi scratch); this story must investigate and validate real Filesystem conversion, verifier mapping and provider handoff rather than infer support from the retained simulated Filesystem fixture. See [../../architecture-bootc-volume-populator/vm-contracts-v2.md](../architecture-bootc-volume-populator/vm-contracts-v2.md) for the approved boundary.

Source: [Story 1.5 — Measure and enforce the candidate storage envelope](../tickets/epic-prove-population-path/tickets/story-measure-and-enforce-the-candidate-storage-envelope.md).

## Block 2 — Broad strokes [x] (accepted)

- [Storage profile](../../../internal/storage/profile.go): frozen request and supported-storage admission.
- [Provider storage path](../../../internal/provider/storage.go): live claim, class and PV identity gates.
- [Guest sizing payload](../../../internal/worker/payload/sizing.py): bounded guest manifest geometry planning.
- [Verifier entry point](../../../cmd/verifier/main.go): read-only persisted disk checks.

## Block 3 — Sizing [x] (accepted)

The [storage profile](../../../internal/storage/profile.go) validates supported storage and the user's requested PVC capacity before a worker starts; it applies no measured-source allowlist or fixed 10Gi/20Gi image policy to new attempts. After pulling the source inside the isolated guest, [sizing.py](../../../internal/worker/payload/sizing.py) runs bounded osbuild manifest planning before conversion to derive that invocation's raw size; OCI registry manifest metadata does not provide this authority. The derived raw size must fit both the requested PVC capacity and the destination's actual usable capacity, while scratch capacity is governed by a separate configured policy, with formatter feasibility checks but no universal sufficiency guarantee without inferring a universal minimum from one run.

## Block 4 — Placement and persisted verification [x] (accepted)

The [VM worker](../../../internal/worker/vm.go) freezes the original WFFC-selected node and propagates it through scheduler affinity; [provider VM handling](../../../internal/provider/vm.go) carries placement and output identity through handoff. After exact writer cessation, the [verifier](../../../cmd/verifier/main.go) independently checks the read-only regular `disk.img` or Block device, including disk/GPT/hash identity and actual backing capacity; schema 3 binds the planned raw size, reported output capacity and artifact bytes for this attempt. A trusted verified result plus the expected PV and claim UID gates handoff.

## Block 5 — Compatibility and recovery [x] (accepted)

The [VM state](../../../internal/state/vm.go) retains accepted invocation and class UIDs across default changes. [Protocol validation](../../../internal/protocol/vm.go) uses schema 3 for dynamic-size storage-v2 results while preserving schema 2 result interpretation for legacy attempts; existing storage-v1 records retain their original payload and validation semantics. [Worker handling](../../../internal/worker/vm.go) preserves legacy payload bytes. If optional startup lookup fails, [controller startup](../../../cmd/controller/main.go) disables new admission without terminating recovery; a restart refreshes the lookup.

## Block 6 — Acceptance harness [x] (accepted)

Walk through the four mode/binding cases, negative sizing cases, and identity, writer-cessation and adoption audits in the [Story 1.5 prototype harness](../../../test/prototype/story15/README.md) and its [sizing correction evidence record](../../../docs/story-1.5-sizing-correction-evidence.json). This block describes the harness only; it records no test results.

## Block 7 — Periphery [x] (accepted)

- [Chart values](../../../charts/bootc-volume-populator/values.yaml): typed storage configuration.
- [Makefile](../../../Makefile): repository commands and targets.
- [Story 1.5 evidence guide](../../../docs/story-1.5-evidence.md): evidence documentation.
- [Story 1.5 plan](../tickets/epic-prove-population-path/tickets/story-measure-and-enforce-the-candidate-storage-envelope-plan.md): implementation plan.

Historical checkpoint (superseded by final verification below): three dynamic positive cases passed. The final Filesystem/WFFC observation and both negative cases are blocked by etl7 API unavailability; the observer has stopped. Block 3 remains open. See the correction ledger for failures and recovery paths.

2026-11-11: API access restored; the retained final request reports succeeded, but full final-row acceptance and both negatives remain pending. The user requested sizing-source research and language inventory before discussing extraction into the controller. Block 3 remains open.

Final verification checkpoint: 2026-11-11 — Final dynamic-sizing execution verification passed: all four storage/binding cases, both negative cases, restored accepted settings and final state audit. The Filesystem/WFFC case was repeated with a fresh request because the earlier API outage lost measurement/verifier evidence; its original successful output was preserved. The repeat includes independent persisted verification, original PVC/PV handoff, bounded measurements and external consumer boot/shutdown. The final audit checked 12 retained legacy completions plus six matrix requests (18 total), with unchanged HEAD. No production code changed in this verification continuation. Human walkthrough Block 3 remains open; Blocks 4–7 remain unvisited; no commits or pushes.

Walkthrough completion: 2026-11-11 — The user explicitly accepted Block 7, completed the walkthrough and authorized committing everything. All seven blocks are accepted. Historical checkpoint entries above remain as the record of the review sequence.
