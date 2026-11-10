# Story 1.4 implementation evidence

Work is uncommitted. This is an implementation-stage record; target acceptance and formal review remain in progress.

## Early inspection corrections (before formal thorough review)

- GPT corruption tests now recompute header/table CRCs and expected disk SHA256. Overlap, bounds, differing tables and invalid header geometry must fail structural validation independently of checksum mismatch.
- Result identity matching is separate from successful artifact length validation. Valid failed conversion records can report zero bytes while preserving their actual exit and category.
- Scratch GPT construction fixes and validates 128 entries of 128 bytes, primary table at LBA 2, a valid header CRC and partition start at LBA 2048. Metadata cannot overlap the result slot at byte 65536.
- VM cleanup persists stop intent before changing lifecycle. Missing VM/VMI/launcher alone never proves writer cessation; previously created ambiguous writers remain fail-closed. Early failures with no create intent remain distinguishable.
- Registry preflight supports bounded, same-origin Quay Bearer challenges/token exchange with exact repository pull scope, no redirect credential forwarding, and no fallback after invalid selected credentials.
- Restricted verifier matching permits OpenShift-injected nonroot container UID/GID while preserving reviewed security constraints. The live admission dry run proved this injection.

## Local commands

Executed from the repository root:

```sh
PATH="/tmp/bootc-prototype-tests/bin:$PATH" GOPATH=/tmp/bootc-go GOMODCACHE=/tmp/bootc-gomod GOCACHE="$PWD/bin/.story14-gocache" GOTMPDIR="$PWD/bin/.story14-go-tmp" timeout 900 make fmt-check vet lint generate-check build test helm-check
```

Exit 0. Final run log: `/tmp/story14-implementation-static-final.log`. The preceding full local gate also exited 0 (`/tmp/story14-implementation-static-2.log`). These checks do not establish target conversion or consumer boot.

The existing simulated kind fixture harness was refreshed with `hack/kind/build-images.sh` (exit 0). Its controller and fixture images use localhost:5001 solely for existing kind tests. Target production controller, verifier and worker appliance artifacts are separately published to Quay by digest. These are pre-review checks; affected checks must run again after review fixes.

## Appliance lineage and prerequisite gates

Restricted nonroot read-only raw Block access passed on etl7 under restricted-v2; exact identity/security evidence is in `story-1.4-target-gates.json`. Existing retained output was read only.

Private test source authenticated inspection and resolver preflight passed; anonymous inspection returned unauthorized. The source remains private. Public bootc worker OS build and publication passed, followed by bootstrap conversion, positive shutdown and independent compressed export verification. Exported disk length is 10737418240 bytes and SHA256 is `0ca5c7b360f52e80cb787f86d8ad808e13165eced9fbf957235926d6102f77cf`.

Raw staging stays under ignored `bin/story14-artifacts`; `/tmp` lacks capacity for a non-sparse 10 GiB disk. Bootstrap/export evidence is under `/tmp/story14-appliance-bootstrap`. The bootstrap itself is appliance manufacturing evidence, not the integrated production v2 private-source acceptance.

## Acceptance status

ContainerDisk publication, integrated explicit/default private-source population, persisted verifier/handoff, negative target outcomes, restart/reinstall adoption and external boot evidence are tracked separately. Until their terminal evidence is recorded, they are incomplete. Final review and human-paced walkthrough are parent-owned.

## Retained-request startup throughput repair

The first final combined gate command below exited 2: API passed; integration's
fresh claim timed out before any provider phase annotation. Credentials and Helm
lifecycle did not run in that command. Diagnostics were retained without deleting
any old requests. There were 110 tenant claims; terminal-request logs showed
roughly 0.8 seconds between repeated four-read reconciliations under client-go's
default 5 QPS/10 burst budget.

```sh
PATH="/tmp/bootc-prototype-tests/bin:$PATH" GOPATH=/tmp/bootc-go GOMODCACHE=/tmp/bootc-gomod GOCACHE="$PWD/bin/.story14-gocache" GOTMPDIR="$PWD/bin/.story14-go-tmp" timeout 2400 make test-api test-integration test-credentials helm-test
```

Log: `/tmp/story14-final-integration.log`; diagnostics:
`/tmp/bootc-fixture-tracer/diagnostics`. The controller now supplies one shared,
bounded 20 QPS/40 burst token bucket to its typed, dynamic and observer clients.
This does not alter retries, acceptance deadlines or ownership checks. The library
continues to manage its own clients. The prior local gate predates this correction;
post-correction validation remains required.

## First integrated target attempt

`BOOTC_STORY14_VALUES=/tmp/story14-target-values.json BOOTC_STORY14_REQUEST=story14-private-explicit-01 BOOTC_STORY14_EVIDENCE=/tmp/story14-private-explicit-01 make test-story14` exited 2. Private preflight passed and the actual bootc appliance booted, but conversion failed early. The controller independently observed positive cessation, launched the restricted verifier, classified ConversionFailed, and completed worker/credential/scratch cleanup. Failed library prime/finalizer remain retained. Consumer boot was not run.

Controller restart and uninstall/reinstall preserved the trusted record, frozen input and all attempt resource UIDs. The reinstalled controller subsequently progressed to verifier/failed cleanup automatically; retention alone was not used as evidence of completion. An unrelated diagnostic PVC annotation was added only after failure had already been observed, not to satisfy adoption.

A separate credential-free, PVC-free VM using the same appliance conclusively reported `BOOTC_PATH_PROBE root errno-30` and `BOOTC_PATH_PROBE var writable`; VMI Succeeded. Evidence: `/tmp/story14-path-probe-created.json`, `/tmp/story14-path-probe-console.log`. The correction moves the guest scratch mount and every builder/cache/storage path consistently to `/var/lib/bootc-scratch`. Fixed allowlisted console stage names provide bounded diagnostics without command output, credentials or exception text. The immutable original attempt is not rewritten; verification uses a fresh request.

The unchanged combined API/integration/credentials/Helm lifecycle command passed
exit 0 after the shared-client throughput correction. Log:
`/tmp/story14-final-integration-throughput.log`. This includes fresh simulated
handoff/persistence, the complete credential matrix (including rotation/restart
and canary checks), upgrade, uninstall retention and reinstall. The later guest
payload-only /var correction does not change the fixture execution path.
Post-/var local static/unit/race/Helm render gate also passed exit 0, log
`/tmp/story14-static-var.log`; six focused Python payload tests passed.

Early inspection also identified and corrected an ambiguous-create one-writer
gap: after a previously persisted VM create intent, VM NotFound now fails closed
instead of issuing another Create. A deleted VM may leave a VMI/launcher alive.
Regression tests preserve those remnants and prove repeated NotFound never
creates, while a matching extant VM can still be adopted after a lost response.
`go test -race ./internal/provider` exited 0 with the documented Go/cache settings.
The active target attempt was not changed during this correction.

Pinned lib-volume-populator v3.2.0 handles ordinary incomplete provider callbacks
through its exponential error queue (up to about 1000 seconds). The original
VM pin therefore delayed independent verification after positive guest cessation.
The supported `VolumePopulatorConfig.Workqueue` now supplies VM mode a 1-second
initial backoff capped at 30 seconds. This is reconciliation polling, not a new
conversion attempt or retry budget; fixture mode keeps the library default.
Focused limiter tests cover cap, unrelated keys, reset and fixture preservation.
A compatible production controller upgrade may preserve an active invocation
only when embedded payload SHA256 and all frozen worker image pins match;
`adoption.py --action upgrade` checks and records this before deployment.

Explicit real private conversion completed exit 0, including external consumer
boot from the bound original PVC to the serial Multi-User System marker. The
consumer was then observed Halted/Stopped. Trusted result, exact identity chain,
10 GiB hash, both zero exit codes, actual restricted-v2 verifier admission and
full cleanup are in `story-1.4-target-gates.json`. Restart, reinstall and the
compatible controller upgrade preserved the same worker invocation before this
successful completion. Actual verifier started at 18:37:40Z, finished at
18:38:50Z, and trusted successful result was recorded at 18:38:53Z.

The target remains the recorded etl7 configuration, including
`quay.io/akalenyu/virt-launcher:test-symlink-v2` and kubevirt-controller SCC. This
is not proof of an untouched stock OpenShift/Virtualization installation; no
causal effect of the custom launcher is established. See the retained Story 1.2
platform boundary in `docs/story-1.2-code-review.md`.

Final implementation local rerun after the create-intent guard, bounded VM queue,
and direct production disk-guard test coverage passed exit 0:
`/tmp/story14-static-final-rerun.log`. Existing kind images were refreshed again
(exit 0, `/tmp/story14-kind-final-refresh.log`) for a full pre-review API,
integration, credentials and Helm lifecycle rerun. Formal review may require
additional affected checks after any subsequent fixes.

The separate real legacy-default conversion passed independent verification and
original-PVC handoff. It mounted `story14-default-legacy-auth` directly, created
no attempt credential copy, and retained that same default Secret UID. Both exits
were zero and all owned temporary resources were cleaned; credential cleanup is
correctly `not-created`. The first observation command exited 1 because its PVC
snapshot preceded the newer succeeded record. Re-reading the PVC after trusted
success fixes this test-only race; regression coverage also rejects replacement
UIDs. Fresh read-only revalidation exited 0 without rerunning conversion or
mutating the successful output. Original failed observation evidence is retained.

Negative-controller deployment now checks all earlier installation requests are
terminal and temporary cleanup is `complete` or `not-created` before changing
payload pins. Focused tests prove unfinished/unclean requests block deployment
and direct-default no-copy cleanup is accepted. Negative acceptance also checks
the failed prime PV remains bound to its original prime UID, in addition to an
unbound original PVC and no trusted success result.

Final pre-review full API/integration/credential/Helm lifecycle rerun passed exit
0 on current refreshed kind images: `/tmp/story14-integration-final-rerun.log`.
The final local gate including observer-race and negative-deployment guard tests
also passed exit 0: `/tmp/story14-static-observer-final.log`.

Partial and corrupt-GPT target negative cases each passed exit 0. Both used
synthetic fresh output with its actual persisted-byte hash, the real independent
verifier rejected it with OutputVerificationFailed, original PVCs remained unbound,
and PV claimRefs stayed on exact failed prime UIDs. Owned temporary cleanup
completed before the next test-only controller deployment. Neither case claims
real source conversion or mutates a successful output.

## Exact v2 wire-key correction and image boundary

Early inspection reproduced a case-alias override: a result with actual
`converterExitCode: 17` plus `ConverterExitCode: 0` was accepted by Go's
case-insensitive struct decoding. The pre-fix regression exited 1 and is retained
at `/tmp/story14-wire-key-regression-before.log`. V2 now requires the exact closed
key set before typed decoding; unknown keys and case aliases are rejected. Tests
also use a valid GPT disk with its matching hash, so disk failure cannot mask the
wire exploit. Targeted protocol, verifier, command and provider race checks passed
exit 0 (`/tmp/story14-wire-key-regression-after.log`). V1 fixture wire behavior is
unchanged.

Both production controller and verifier images were rebuilt. Original explicit,
default and three negative target results retain their exact earlier controller,
verifier and payload pins in `story-1.4-target-gates.json`. Fresh exit-mismatch and
case-alias tests use the corrected verifier and refreshed test-only controller
pins. Those checks do not retroactively relabel earlier real conversions as tests
of the corrected verifier. Formal review and final applicable post-review
acceptance remain parent-owned.

The strict-wire full local gate passed exit 0:
`PATH="/tmp/bootc-prototype-tests/bin:$PATH" GOPATH=/tmp/bootc-go GOMODCACHE=/tmp/bootc-gomod GOCACHE="$PWD/bin/.story14-gocache" GOTMPDIR="$PWD/bin/.story14-go-tmp" timeout 900 make fmt-check vet lint generate-check build test helm-check`
(`/tmp/story14-static-wire-final.log`).

Corrected-verifier exit-mismatch observation initially exited 1 after a bounded
API GET timeout, preserved in `/tmp/story14-negative-exit-02.log`; this is neither
a product failure nor success. Read-only resumption on the exact same PVC UID
passed exit 0 without deployment or a new attempt:
`python3 test/prototype/story14/negative.py --pin /tmp/story14-negative-exit-build-v4/pin.json --values /tmp/story14-target-values-wire.json --name story14-negative-exit-02 --observe-only-uid 3a3fc40f-dd53-4e72-8424-a1923d7a6996 --evidence-dir /tmp/story14-negative-exit-02-revalidated`.
The retained record proves ResultInvalid, positive cessation, verifier identity,
no handoff, retained failed prime/PV identity and complete owned temporary cleanup.
The terminal verifier Pod was already cleaned before resumed observation.
The new observe-only mode requires an explicit expected UID and fresh evidence
directory; its replacement/no-mutation regression and existing observer tests
passed with `python3 -m unittest test.prototype.test_vm_v2_observe` (4 tests, exit 0).

The original strict exit observation command was
`python3 test/prototype/story14/negative.py --pin /tmp/story14-negative-exit-build-v4/pin.json --values /tmp/story14-target-values-wire.json --name story14-negative-exit-02 --evidence-dir /tmp/story14-negative-exit-02` (exit 1, timeout above).
After the observe-only harness change, the same full local command listed above
passed again (exit 0, `/tmp/story14-static-observe-resume-final.log`).

Fresh alias acceptance passed exit 0:
`python3 test/prototype/story14/negative.py --pin /tmp/story14-negative-alias-build-v4/pin.json --values /tmp/story14-target-values-wire.json --name story14-negative-alias-01 --evidence-dir /tmp/story14-negative-alias-01`
(`/tmp/story14-negative-alias-01.log`). Actual independent verifier termination
exit 1 was captured, trusted failure was ResultInvalid, positive cessation was
persisted, original PVC remained unbound and failed prime/PV identity stayed
unchanged. All owned temporary resources cleaned before production restoration.
This synthetic case tests the corrected verifier; it does not claim authentic
conversion. Exact pins and termination evidence are in the durable target JSON.

Production restoration passed exit 0 at Helm revision 9:
`helm --kube-context etl7 upgrade --install story14 charts/bootc-volume-populator --namespace bootc-volume-upload -f /tmp/story14-target-values-wire.json --wait --timeout 180s`.
Read-only Deployment and Helm values checks both exited 0 and verified the exact
production controller c408b403 and verifier 480a7a9d pins, observed generation and
one available replica. All eight request records are terminal with owned worker,
credential and scratch cleanup settled; failed primes/finalizers remain retained,
and both successful original PVC outputs remain retained. Evidence paths and full
digests are in the target JSON. `git diff --check` passed exit 0; HEAD remains
943224f100edd72899354cbfc97c664ac7a2942e. No commit or push was made.

Implementation is ready for parent-owned formal thorough review. Required final
applicable post-review checks remain pending; current pre-review results must not
be labeled as those final checks. Real success/boot evidence used its recorded
pre-correction verifier pin, while fresh exit/alias checks used the corrected pin.

## Review loop 1 — parent validation changes

The four review lenses completed and every finding was triaged in the story plan.
Verified recovery/deadline gaps triggered implementation loop 1; historical target
runs remain evidence at their original pins, not evidence for the pending fixes.

B8: VM startup now applies the same Quay-only digest syntax as trusted v2 state.
`PATH="/tmp/bootc-prototype-tests/bin:$PATH" GOTOOLCHAIN=go1.27.3 GOPATH=/tmp/bootc-go GOMODCACHE=/tmp/bootc-gomod GOCACHE="$PWD/bin/.story14-gocache" GOTMPDIR="$PWD/bin/.story14-go-tmp" timeout 180 go test -race -count=1 ./cmd/controller`
passed (exit 0), log `/tmp/story14-review-cli-test.log`. The first direct invocation
omitted GOTOOLCHAIN and exited 1 before tests because the shell defaults to
`GOTOOLCHAIN=local` and Go 1.26.10; the corrected invocation above uses the project's
pinned toolchain.

B9: the appliance build checks its complete installed package version closure
against `build/worker-appliance/packages.lock`. This prevents silent dependency
drift; it does not promise availability of historical RPMs or byte-identical builds.
The lock is based on the accepted worker OS inventory; live RPM-database matching
and an actual guarded rebuild are being checked separately.

The final closure build command `timeout 900 podman build --platform linux/amd64 --pull=missing -f build/worker-appliance/Containerfile -t localhost/story14-appliance-lock-check .` passed, exit 0, log `/tmp/story14-appliance-lock-build-copy.log`. The initial bind-mount variant failed exit 2 (`Permission denied` reading the lock); copying the non-secret lock into the build fixed that access problem. The local validation image was not published and does not replace the accepted runtime appliance digest.

`podman run --rm --network=none --read-only --entrypoint rpm quay.io/raffaelespazzoli/bootc-volume-upload-worker@sha256:7a310c7da715c75cccd05df6d607f11cc2c46e332858f336a46fb646998a87f2 -qa > /tmp/story14-appliance-live-rpm.txt` passed, exit 0. Sorting its actual RPM database output matched all 567 lock entries exactly; lock SHA256 is `82b7023f671758de2137ca9b1e0a6901b15b8dd381863078b7467cab06ca6097`. A local negative build reused the same RPM/diff guard with a manifest missing cloud-init: `timeout 120 podman build --platform linux/amd64 --pull=missing -f /tmp/story14-lock-negative/Containerfile -t localhost/story14-appliance-lock-negative /tmp/story14-lock-negative` rejected it with expected exit 1 and an exact package mismatch (`/tmp/story14-appliance-lock-negative.log`).

Provider loop-1 focused race tests passed for provider/state/worker/protocol. Complete ordered commands, initial fixture/setup failures and final successful exits are preserved in `docs/story-1.4-review-loop1-verification.json`; this is focused evidence, not the final complete suite or live target gate.

The second review pass identified small deadline/admission/harness corrections now being applied. The safe manual-recovery boundary remains: missing positive execution cessation, ambiguous creates and definitive VM create rejection retained under persisted create intent do not authorize automatic replacement or storage deletion. A denied VM create can therefore require administrator recovery of retained temporary resources. Namespace-scan performance is unverified and recorded in the deferred-work ledger; no unsupported scalability claim is made.

## Final target readiness interruption

After review-loop fixes, a read-only etl7 readiness check failed before any new
cluster mutation. `oc --context etl7 --request-timeout=30s -n bootc-volume-upload get configmaps -l bootc-volume-populator.redhat-cop.com/installation-id=a7190a56-7ca1-48cd-8ed9-8a59d1936cb4,bootc-volume-populator.redhat-cop.com/component=request-state -o json > /tmp/story14-pre-final-records.json`
repeated discovery timeouts and `Temporary failure in name resolution`; it was
interrupted (exit 130). A separate outside-sandbox `timeout 60 oc --context etl7 --request-timeout=20s -n bootc-volume-upload get --raw /readyz` failed exit 1 with
`Unable to connect to the server: context deadline exceeded`. The target hostname
lookup exited 2, while `timeout 20 getent ahostsv4 quay.io` exited 0. User was asked
to check target/network availability while local work continues. This is an
unmet final live gate, not a product conversion failure or a passing final check.

## Reviewed final controller prepared

The final reviewed controller was built and published successfully as
`quay.io/raffaelespazzoli/bootc-volume-upload-controller@sha256:71db7ed79fcb22356e789d4c66dfa5ac6ed365724084e53126842a466fd0d212`.
Anonymous inspection returned that exact digest. Prepared target values are at
`/tmp/story14-target-values-final.json`; they retain the accepted appliance, builder
and corrected verifier pins. This image has **not** been installed on etl7 in this
final gate because target access is unavailable. The previous deployment evidence
and historical successful conversions remain labeled with their original pins.

All eight captured target request records decode successfully under final state
validation, including the required create-time anchor. This is offline
compatibility evidence (`/tmp/story14-final-record-compatibility.log`), not live
adoption or final-artifact conversion evidence.

After target access is restored, first confirm existing installation requests are
terminal and temporary cleanup is settled. Then use a fresh request and evidence
root with `BOOTC_STORY14_VALUES=/tmp/story14-target-values-final.json BOOTC_STORY14_REQUEST=story14-private-final-01 BOOTC_STORY14_EVIDENCE=/tmp/story14-private-final-01 timeout 6000 make test-story14`.
This command is pending, not a recorded success. If those names already exist,
inspect the existing request/evidence before choosing fresh names; never silently
reuse evidence or overwrite a population attempt. Final success must retain
independent verification, expected original-PVC/PV UIDs, consumer boot and observed
consumer shutdown evidence.

## Post-review verification outcome

After the last automated-review fix, the complete static/unit/prototype/render
command passed (exit 0), covering 96 Python tests and all Go race tests. Refreshed
kind images passed (exit 0). The complete API/integration/credential/Helm lifecycle
command also passed (exit 0): all 12 credential cases, frozen digest/owned cleanup/
canary checks, fresh simulated handoff and persisted readback, tenant denial,
upgrade, uninstall retention and reinstall. Exact commands and logs are in
`story-1.4-final-verification.json`; no suite was replaced with lint-only evidence.

A final outside-sandbox etl7 readiness retry still exited 1 with a context deadline
error (`/tmp/story14-final-target-ready-last.log`). No final controller deployment
or new target request was attempted. Story status is **blocked**, not built: the
fresh final-pin real conversion/handoff/external boot and human walkthrough are
pending. Git HEAD remains the starting revision; all changes are uncommitted.

## Resumed final acceptance — 2026-11-10

At the user’s request, etl7 readiness was retried successfully. All eight prior
requests were confirmed terminal with temporary cleanup settled. The unchanged
reviewed source and prepared values were verified; Helm revision 10 deployed the
final controller successfully. The fresh `story14-private-final-01` request is
running under `/tmp/story14-private-final-01`. Anonymous source access remains
unauthorized. The earlier blocked checkpoint above is historical; current story
status is **in-review**, with live acceptance and human walkthrough still pending.

## Final target acceptance passed — 2026-11-10

The fresh `story14-private-final-01` run of `make test-story14` exited 0 with
final controller `71db7ed79fcb22356e789d4c66dfa5ac6ed365724084e53126842a466fd0d212`
and corrected verifier `480a7a9df31fd4d02adfb3975db8e132c1899d08b7ed9f880e96b1b68dbb848e`.
The private source remained inaccessible anonymously. Actual conversion and
independent verification passed for 10 GiB, SHA256
`b20639e29984d7a82575c3f6b947698d4d3cbab8408f2e12717dc82c119c9843`.
The verifier was admitted under `restricted-v2`, nonroot, no API token,
all capabilities dropped, read-only root filesystem and both PVCs read-only.

Original PVC UID `7e9c3678-5870-491e-a762-d425c7d5d31f` bound to expected PV UID
`8e205190-0e64-4e9d-9f39-1ba86fb58432`; all tracked temporary cleanup completed.
The external consumer booted that same PVC to Multi-User System (amd64, BIOS),
then reached Halted/Stopped at its observed current generation, with its recorded
VMI and launcher removed. Exact identities and pins are in
`story-1.4-target-gates.json`; raw diagnostics are in
`/tmp/story14-private-final-01`, command log `/tmp/story14-private-final-01.log`.

This closes the final live gate on the existing custom-launcher etl7 configuration.
It does not establish stock-platform, UEFI or real Filesystem support. The latter
remains explicitly tracked in Story 1.5. The human-paced walkthrough is pending;
the story remains **in-review**, with no Git commit or push.

## Completed human review and final audit

All eight walkthrough blocks were explicitly accepted, with no further implementation changes. The final source snapshot matches the tested implementation; all required local and target gates passed. The story plan is built, with no done/epic-close claim. Real Filesystem and the other documented future-story boundaries remain deferred. The walkthrough narrative/log retain acceptance history. Git HEAD is unchanged; all changes remain uncommitted for the user.
