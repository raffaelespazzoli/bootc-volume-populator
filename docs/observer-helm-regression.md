# Event-driven observer and Helm lifecycle regression

## Failure investigated (2026-11-08)

The simulated kind Helm lifecycle suite timed out in its prerequisite fresh-population test, before upgrade/uninstall/reinstall checks. It did not establish a Helm template defect or a VM conversion/storage failure.

The affected PVC `fixture-e84892a1c577-output` was created at 12:28:37 UTC. Its attempt was recorded at 12:33:01, beyond the approximately 240-second annotation wait. Its result was independently verified by the reader, which exited zero at 12:34:35. The claim later became Bound and the trusted record succeeded.

The original observer listed all protected request ConfigMaps every two seconds and held one global mutex throughout its scan, including live API reads and cleanup. Population callbacks needed the same lock. There were 22 retained requests (13 succeeded, nine failed); the client used default API throttling and failed requests continued re-entering the library queue. Logs showed callback intervals around 43 seconds. This identified global observer contention as the principal hypothesis to verify by the refactor and unchanged-deadline lifecycle rerun.

Baseline diagnostics are retained in `/tmp/bootc-observer-refactor/`; earlier timeout diagnostics are in `/tmp/bootc-rootless-refactor/helm-failure-diagnostics/`. These local temporary paths are supporting evidence, not portable prerequisites.

## Approved correction

The user authorized replacing polling with controller-runtime request-scoped reconciliation, preserving the library's provisioning/handoff ownership and existing trust/cleanup checks. Existing uncommitted work is preserved. ConfigMap/worker caches are namespace-scoped; PVC/PV events map to protected request records. Live identity checks authorize actions. Events and indexed cache content alone do not establish trusted state. Retryable failures use bounded delayed reconciliation. Old records remain present during live validation; no timeout increase or API-QPS increase is part of the repair.

## Verification status

All final checks passed after the review fix: formatting, vet/lint, generation consistency, build, full race tests, Helm lint/render, API validation, kind integration and the actual Helm lifecycle. The lifecycle exercised upgrade, uninstall retention, reinstall/adoption and persisted output verification. No timeout was increased and all 22 original request record UIDs remain present.

The first fresh request (including leader startup/adoption) reached verified output in 92 seconds. The Helm suite's fresh request started its attempt in 16 seconds and reached verified output in 32 seconds, within the unchanged approximately 240-second deadline. Both retain exactly one attempt and completed cleanup. This supports the observer-contention diagnosis; the fixture still retains the library's retry behavior for invalid sources.

The controller is published at `quay.io/raffaelespazzoli/bootc-volume-upload-controller@sha256:85b6f126d4b2cc87c400512e7849fd4c24d632f586632498e6dbc3390e03f79c`, verified anonymously and pulled by kind directly from Quay. Existing fixture source/worker artifacts were reused.

See [structured evidence](observer-helm-evidence.json). Final logs are `/tmp/bootc-observer-refactor/final-local.log`, `final-api.log` and `final-cluster.log`. A shared Go cache caused linker SIGBUS during preliminary builds; a fresh task cache passed the complete final gates. The review also caught annotation-projection failure blocking cleanup; the fix attempts both operations and preserves retry errors, with a regression test.

VM conversion and interruption evidence remain separate from this simulated fixture regression. VM controller integration and the minikube/KubeVirt/Rook-Ceph lane are future work. No resources from other clusters were changed. All code and evidence remain uncommitted.
