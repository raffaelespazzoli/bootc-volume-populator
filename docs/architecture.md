# Architecture

This page describes what happens between creating a PVC and booting from it.
It reflects the code as it is today: a controller built on
[lib-volume-populator](https://github.com/kubernetes-csi/lib-volume-populator)
and a converter worker that runs the pinned
[`image-builder-cli`](https://github.com/osbuild/image-builder-cli) image in
a privileged Pod.

!!! note "Adoption decision pending"
    The converter worker described here is implemented and is the chart's
    default. The formal architecture decision that adopts it is still open
    as ticket 1.18.

## Components

| Component | Where it lives | Role |
| --- | --- | --- |
| `BootcImage` CRD | user namespace | Names the source image. `spec.image` is the only field. |
| Original PVC | user namespace | Your claim. Its `dataSourceRef` points at the `BootcImage`. |
| Controller | release namespace | One Deployment. Implements the library's `Populate`, `PopulateComplete` and `PopulateCleanup` callbacks. |
| PVC prime | release namespace | Temporary claim created by the library. The worker writes the disk here. |
| Scratch PVC | release namespace | 40Gi ReadWriteOnce claim per attempt for image-builder caches and output. |
| Converter worker Pod | release namespace | One per attempt. Pulls the image, builds the raw disk and writes it to the prime. |
| Request ConfigMap | release namespace | Protected record of each request: attempts, frozen digest, failures, retry timing and the accepted result. |

The `BootcImage` and the PVC must be in the same namespace, and that namespace
must not be the controller's release namespace. Everything the populator
creates lives in the release namespace, which only administrators should be
able to use.

## Conversion workflow

[![Conversion workflow](assets/diagrams/conversion-workflow.svg)](assets/diagrams/conversion-workflow.html)

Open the [interactive diagram](assets/diagrams/conversion-workflow.html) to
see the source references behind each step.

1. **Request.** You create a `BootcImage` and a PVC with
   `dataSourceRef` pointing at it. The library sees the data source, creates
   a PVC prime in the controller namespace with the same size, StorageClass,
   volume mode and access mode, and calls `Populate`.
2. **Preflight.** The controller checks the request before it starts any
   work:
    - the PVC's StorageClass must be the one set in the chart's
      `storageClassName`;
    - the volume mode must be `Block` or `Filesystem`, the PVC must request
      exactly one access mode (`ReadWriteOnce` or `ReadWriteMany`) and at least 1Gi;
    - registry credentials come from the installation's default pull Secret
      (`sourcePullSecretName`) when one is configured, otherwise the pull is
      anonymous; an unusable default Secret fails the request and never falls
      back to anonymous access;
    - the image tag is resolved to a digest. That digest is frozen for the
      attempt, so a tag that moves mid-conversion cannot change the result.
3. **Launch.** The controller creates the scratch PVC and the worker Pod.
   The prime is attached at `/var/block/output` as a raw block device when
   the PVC uses `volumeMode: Block`.
4. **Pull.** The worker runs `podman pull --arch amd64` for the frozen digest.
5. **Convert.** The worker runs
   `image-builder build --bootc-ref <digest> raw` with an ext4 root
   filesystem.
6. **Write and verify.** The raw disk is copied to the prime with `dd`.
   The worker then checks that the device is at least as large as the image
   and that a GPT header is present, and writes a small JSON result to its
   termination message.
7. **Complete.** `PopulateComplete` checks that the result came from the
   exact Pod it created, accepts it, and records the prime's PersistentVolume
   as success evidence.
8. **Hand off.** The library rebinds the PersistentVolume from the prime to
   your PVC and removes the prime.
9. **Report.** The controller's observer marks the request `succeeded` only
   when your PVC is `Bound` to the recorded PersistentVolume and that volume's
   claim reference carries your PVC's UID.

The worker has a one-hour deadline and runs only on `amd64` nodes.

## Status reporting

The controller reports progress on your PVC as annotations with the prefix
`bootc-volume-populator.redhat-cop.com/`, and emits an Event on the PVC for
each transition:

| Annotation | Meaning |
| --- | --- |
| `phase` | `pending`, `in-progress`, `failed` or `succeeded` |
| `stage` | `preflight`, `provisioning`, `scheduling`, `pulling`, `converting`, `verifying`, `binding`, `cleanup` or `complete` |
| `reason` | A closed reason such as `Converting`, `CredentialRejected` or `RetryScheduled` |
| `retryable` | Whether an automatic retry is still possible |
| `next-retry-at` | UTC time of the next automatic retry, when one is scheduled |
| `attempt-number` | Which attempt in the current retry cycle is running |

Your PVC's `Bound` status on its own does not prove success. Read
`phase=succeeded`. [Retries](#retries) groups the reasons by what each one
needs from you.

## Retries

Each failure is stored in the request ConfigMap with its stage and a closed
reason. What happens next depends on the reason:

- `RegistryUnavailable`, `StorageUnavailable` and `WorkerInterrupted` are
  transient. The controller retries after 30 seconds, 2 minutes and 5 minutes,
  up to `retryLimit` retries (3 by default, four attempts in total). Each
  retry uses a new worker Pod and scratch PVC and resets partial output first.
- `InvalidSource`, `CredentialUnavailable`, `CredentialRejected`,
  `UnsupportedConfiguration` and `InsufficientCapacity` need you to fix the
  input. Changing the `BootcImage` image or the credential selection reopens
  the request.
- Other reasons, such as `ConversionFailed`, `OutputVerificationFailed` and
  `StateRecoveryRequired`, need an administrator to investigate.

Retry timing and the attempt count persist across controller restarts. A
failed preflight counts as an attempt. A request that succeeded is never
reopened.

## Cleanup and retention

After success or a terminal failure, the controller deletes the worker Pod,
the scratch PVC and any request-owned copy of the trust bundle, after checking
each object's identity. The library owns the prime, the PV handoff and the
finalizer on your PVC. Your pull Secret and the populated disk are never
cleanup targets.

The request ConfigMap stays as long as your PVC exists. It is removed once
the PVC and every linked resource are gone.

Workers, scratch PVCs, primes and request records carry no owner reference to
the Deployment, so `helm uninstall` leaves them in place, together with the
`BootcImage` CRD and every populated PVC. A reinstall with the same
`installationId` adopts and finishes them.

## Security model

- **Controller.** Runs as non-root with a read-only root filesystem, all
  capabilities dropped and the `RuntimeDefault` seccomp profile. Cluster-wide
  it can read PVCs, PVs, Pods, StorageClasses and `BootcImage` objects, and
  patch PVCs and PVs for the library's handoff. It can create and delete Pods
  and PVCs, and manage ConfigMaps, only inside its release namespace. It reads
  Secrets only in that namespace.
- **Worker.** Runs privileged because image-builder needs it, in the
  release namespace only. It has no service account token, so it cannot call
  the Kubernetes API. It mounts the entrypoint script, the scratch PVC, the
  prime, the default pull Secret (read-only, only when one is selected) and
  the trust bundle copy (read-only, only when configured). On OpenShift the
  chart binds the worker service account to the `privileged` SCC.
- **Credentials.** Pull credentials come only from the Secret named by
  `sourcePullSecretName` in the release namespace. They never appear in
  annotations, events or the disk. See the `logLevel` warning in
  [Installation](installation.md#configure-values).
- **Namespace protection.** The release namespace holds privileged workers
  and the request records that decide success. Do not let tenants create or
  modify workloads there.
