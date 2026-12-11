# Fedora VM conversion-worker experiment

**Adopted direction:** use a Fedora bootc-derived worker OS converted at build time and published as a pinned Quay containerDisk; retain the existing cloud-init conversion code. See [AD-18 worker appliance design](https://github.com/raffaelespazzoli/bootc-volume-populator/blob/master/_bmad-output/initiative-bootc-volume-populator/architecture-bootc-volume-populator/vm-worker-architecture.md). The successful experiment below used upstream Fedora Cloud, so the new appliance delivery pipeline still needs implementation and validation.

The worker VM is a disposable build appliance. It is separate from the eventual VM that consumes the populated disk. This experiment follows the user's 2026-11-08 decision to move Image Builder into a Fedora guest; it does not yet change the production controller adapter.

## Verified logging and shutdown

On `etl7`, the pinned Fedora 44 Cloud container disk booted in `bootc-volume-upload-test`. Cloud-init ran a script that redirected both stdout and stderr to `/dev/ttyS0`. With `domain.devices.logSerialConsole: true`, KubeVirt exposed those bytes through the `guest-console-log` container in the virt-launcher Pod. They are not the `compute` container's stdout.

```sh
oc --context etl7 -n bootc-volume-upload-test logs \
  virt-launcher-bootc-vm-serial-probe-6c8pc -c guest-console-log
```

The log contains `BOOTC_VM_STDOUT_OK`, `BOOTC_VM_STDERR_OK`, and `BOOTC_VM_PROBE_SUCCESS`. Fedora then powered off; the VMI reached `Succeeded`, the Pod completed, and `runStrategy: Once` prevented a restart. The VM API object remains available for inspection. See [machine-readable probe evidence](vm-worker-evidence.json). The probe manifest path is `hack/prototype/vm/serial-probe.yaml`.

## Conversion design being tested

```mermaid
flowchart LR
  CI[Cloud-init] --> S[Bounded systemd service]
  S --> P[Podman and Image Builder inside Fedora VM]
  Q[Quay images] --> P
  P --> C[Scratch Block PVC]
  C --> V[Verify raw artifact]
  V --> O[Output Block PVC]
  S --> T[Guest ttyS0]
  T --> L[virt-launcher guest-console-log stdout]
  O --> H[Result record and poweroff]
```


The conversion VM runs in `bootc-volume-upload`, with fresh `ontap-san` scratch and output Block PVCs. It has four guest vCPUs, 8 GiB guest memory, and no CPU limit on the launcher compute container. KubeVirt-managed helper containers retain their own small CPU limits. Cloud-init masks the serial login service and starts a dedicated, bounded systemd service. That service bootstraps a pinned Podman package and runs conversion. Its inherited serial output avoids sharing a controlling terminal with a login process. Podman and Image Builder run as root inside the guest; the privileged inner builder receives guest devices, not node devices. No node SELinux policy is changed.

Guest disk serial numbers identify scratch and output. The script checks that both are unmounted, blank whole disks of the expected sizes before formatting scratch. The source image, builder image, container store, cache, and intermediate raw disk are staged there. After GPT and checksum verification, the raw artifact is copied to the output disk and its checksum is checked by reading the written bytes back.

A supervisor, backed by a systemd runtime limit and poweroff fallback, emits one structured result including the run identity, pinned inputs, exit code, output length and checksum, then powers off after success or failure. Host observation requires both the matching success record and terminal VMI success. A clean shutdown alone is not conversion success. The host harness retains resources and diagnostic evidence.

This Block output is a candidate change to the earlier Filesystem PVC contract. `ontap-san` advertises Block support; passing the new experiment would not establish compatibility with the existing Filesystem prime/handoff implementation. PVC-backed virtiofs needs a feature gate absent from etl7, and this experiment does not enable it.

## Results and remaining proof

Run `3567a01d-2884-4611-a4e2-93161328641d` succeeded in `bootc-volume-upload`: Image Builder produced `/scratch/attempt/bootc-fedora-44-raw-x86_64.raw`, GPT validation passed, and 10 GiB was copied with fsync to `converter-vm-3567a01d-output`. Exact-length output readback matched SHA-256 `fcf10b7d305f4122b6140aa862eec59179678c17f87b3995eb0f3772a26ca02d`. The guest emitted a matching exit-zero result, powered off, and its VMI/launcher reached `Succeeded`. The host harness exited zero.

The same-guest readback covers the first 10 GiB of the 20 GiB output PVC. The GPT backup remains at the artifact boundary; this experiment does not expand the disk layout to the full PVC capacity.

The original pod SELinux setup failure did not recur inside the VM. Both `chcon` operations and osbuild loop-device/mount operations succeeded without changing node policy. Earlier VM bootstrap and path-configuration failures are retained in the evidence rather than counted as conversion success. Independent verification also passed: `verify-vm-49c5acec` attached the output PVC read-only after the converter exited. It checked primary and backup GPT headers/tables, partition bounds and SHA-256 over exactly 10 GiB. The checksum matched; its structured result bound the conversion run and output PVC UID `aced1509-f1cd-4c65-8716-dd46f3e37c35`. Both verifier VMI and launcher reached `Succeeded` after automatic poweroff. This establishes independent persisted-byte verification, not a boot test of the converted OS.

The isolated [interruption and fresh-storage retry experiment](vm-interruption-retry.md) also passed, including independent rejection of partial output and verification of the successful retry. In-place reset and production recovery, the Block-versus-Filesystem controller contract, target OS boot, and production controller integration remain separate work. The previously recorded Helm lifecycle timeout was resolved by the event-driven observer refactor; the unchanged-deadline lifecycle suite passed with all retained records present. See [Helm regression evidence](observer-helm-regression.md). The serial probe establishes only cloud-init execution, output forwarding and automatic shutdown.

References: [KubeVirt run strategies](https://kubevirt.io/user-guide/compute/run_strategies/), [disks and volumes](https://kubevirt.io/user-guide/storage/disks_and_volumes/), [API definitions](https://kubevirt.io/api-reference/main/definitions.html).

## Validation and retained resources

The 19 existing prototype tests, 11 VM harness tests and five read-only verifier tests pass, as do shell syntax, Python compilation and whitespace checks. Quick inspection review found two console-handling issues; both were fixed and covered by regressions. Server admission caught the cloud-init size limit and the KubeVirt lowercase `disk.readonly` field before resource creation.

The successful converter is `converter-vm-3567a01d`; its output PVC is `converter-vm-3567a01d-output` (20Gi Block, ontap-san). Failed attempts and their scratch/output claims are retained for diagnostics; no cleanup or Git commit was performed. The reusable verifier now explicitly marks only its Fedora utility root disk bootable. The successful live verifier used default root-first boot ordering; its serial log confirms the Fedora Cloud utility OS booted.

To inspect conversion logs:

```sh
oc --context etl7 -n bootc-volume-upload logs \
  virt-launcher-converter-vm-3567a01d-h8ftl -c guest-console-log
```
