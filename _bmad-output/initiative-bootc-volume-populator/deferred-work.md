
- source_plan: conversation 2026-12-08 (tenant PVC finalizer on terminal failure)
  summary: On terminal failure, remove lib-volume-populator `populate-target-protection` from the tenant PVC so failed test claims can delete without manual finalizer stripping. Unmodified v3.2.0 re-adds that finalizer on every unbound reconcile before provider callbacks, so a one-shot strip does not stick while the claim remains live. Decide later between (1) observer continuously stripping while `phase=failed`/`cycle.terminal`, (2) strip only when Terminating, or (3) embed/fork populator-machinery (~1.1k-line controller) and teach cleanup on terminal provider failure—reopening AD-16.
  evidence: Library `ensureFinalizer(..., true)` runs before PopulateCompleteFn while `VolumeName==""`; cleanup/finalizer removal only after successful Complete or deletion path past datasource/storage preconditions. AD-16 currently retains failed primes/finalizers for operator recovery.

- source_plan: `_bmad-output/initiative-bootc-volume-populator/tickets/epic-prove-population-path/tickets/story-admit-rwx-output-and-remove-storage-vendor-hardcodes.md`
  summary: SUPERSEDED 2026-12-01 by Story 1.15 (Admit RWX output and remove storage-vendor hardcodes). Prior note: Measure and admit Block/ReadWriteMany (RWX) output for live-migratable consumer VMs; admission was Block/RWO-only on ontap-san.
  evidence: Promoted to Story 1.15 with storage-agnostic product code (Helm-configured classes; no multi-class matrix). Tests may retain Trident values.

- source_plan: `_bmad-output/initiative-bootc-volume-populator/tickets/epic-prove-population-path/tickets/story-integrate-verified-raw-output-and-external-guest-boot-plan.md`
  summary: Unverified medium concern that namespace-wide VM writer scans may cause API latency or lease pressure under concurrency.
  evidence: Review B7 confirmed namespace scans but not starvation; measure API latency and lease renewal with concurrent VM attempts and retained resources. The shared API limiter and bounded polling already exist; any optimization must still detect unrelated Pods/VMIs using either claim.

- source_plan: `_bmad-output/initiative-bootc-volume-populator/tickets/epic-prove-population-path/tickets/story-measure-and-enforce-the-candidate-storage-envelope-plan.md`
  summary: Distinguish subprocess storage exhaustion from generic conversion failures without exposing credential-bearing diagnostics.
  evidence: Existing podman/image-builder/mkfs/dd CalledProcessError paths discard stderr and report ConversionFailed; Python errno 28 alone has the new capacity category. Both remain fail-closed. This subprocess diagnostic limitation predates Story 1.5.
- source_plan: `_bmad-output/initiative-bootc-volume-populator/tickets/epic-prove-population-path/tickets/story-measure-and-enforce-the-candidate-storage-envelope-plan.md`
  summary: Investigate a possible verifier-evidence capture race in the target harness (medium, unverified).
  evidence: Five-second capture polls can theoretically miss a verifier that completes and is cleaned between observations; all supported measured 10Gi runs retained evidence. A controlled fast verifier/cleanup trace at the supported profile would settle reachability before changing capture architecture.

- source_plan: `tickets/epic-prove-population-path/tickets/story-measure-and-enforce-the-candidate-storage-envelope-plan.md`
  summary: Refresh optional scratch-class admission prerequisites after transient startup lookup failure without requiring a controller restart.
  evidence: Sizing correction review SB2 confirmed that configureCandidateScratch disables new admission after a failed startup read; existing recovery continues, but new admissions remain disabled until restart. This pre-existing limitation is retained and must not be represented as automatic recovery.

- source_plan: `_bmad-output/initiative-bootc-volume-populator/tickets/epic-prove-population-path/tickets/story-run-conversion-in-a-pod-hosted-appliance-with-a-go-worker-plan.md`
  summary: Verify directory-entry crash durability for appliance Filesystem output on the supported NAS profile (medium, unverified).
  evidence: Launcher fsyncs disk.img but not its directory; NFS CREATE provides synchronous metadata semantics (https://datatracker.ietf.org/doc/html/rfc1813#section-4.7), so local-filesystem failure assumptions do not establish a supported-target defect. Confirm actual mount protocol/server persistence guarantees and target crash durability before extending filesystem support.

- source_plan: `_bmad-output/initiative-bootc-volume-populator/plan-docs-user-guide.md`
  summary: Rewrite the README body, which still describes a simulated, nonroot worker without retries or VM boot, to match the converter path at HEAD and the published user docs.
  evidence: README.md lines 7-17 predate the docs change; charts/bootc-volume-populator/values.yaml defaults to `worker.mode: converter`, internal/worker/converter.go runs privileged, internal/state/retry.go implements retries.
