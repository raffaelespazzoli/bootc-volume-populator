# Installation

The populator ships as a Helm chart. Released charts pin the controller image
by digest, so a normal install only needs an installation ID and a
StorageClass.

## Prerequisites

- A Kubernetes or OpenShift cluster with `amd64` worker nodes. Converter Pods
  run only on `amd64`.
- KubeVirt or OpenShift Virtualization, if you want to boot the result. The
  populator itself does not need it.
- Helm. CI tests the chart with Helm v4.2.2.
- Cluster-admin rights for the install. The chart creates a CRD, cluster RBAC
  and, on OpenShift, an SCC binding.

### VolumePopulator CRD

The chart registers itself with a `VolumePopulator` object. Check that the
CRD exists:

```bash
kubectl get crd volumepopulators.populator.storage.k8s.io
```

If it is missing, install the one from
[volume-data-source-validator](https://github.com/kubernetes-csi/volume-data-source-validator)
v1.0.0 and check its checksum:

```bash
curl -fsSL -o volumepopulators.yaml \
  https://raw.githubusercontent.com/kubernetes-csi/volume-data-source-validator/v1.0.0/client/config/crd/populator.storage.k8s.io_volumepopulators.yaml
echo 'ea4dd38b6be73196df3633e0eddd3c408c4004475b131d95deffed8d6ead1490  volumepopulators.yaml' | sha256sum -c -
kubectl apply -f volumepopulators.yaml
```

### Storage

Pick one CSI StorageClass and set it as `storageClassName`. The controller
uses it in two ways:

- Your PVCs must use exactly this StorageClass, or preflight rejects them
  with `UnsupportedConfiguration`. Each PVC must request one access mode,
  `ReadWriteOnce` or `ReadWriteMany`, and at least 1Gi.
- Each conversion attempt creates a 40Gi `ReadWriteOnce` scratch PVC in the
  same StorageClass.

Golden images that nothing mounts, such as use case B in
[Getting started](getting-started.md), need this StorageClass to use
`Immediate` volume binding.

Plan capacity for the output disk plus 40Gi of scratch for every conversion
that runs at the same time. A Fedora bootc image produces a raw disk of about
13.5Gi, so a 20Gi PVC is a good starting size. The compressed image size
does not tell you how big the disk will be.

### Create the release namespace

The steps below use this namespace, so create it first:

```bash
kubectl create namespace bootc-volume-populator
```

### Worker resources and privileges

Each converter Pod requests 2 CPUs and 8Gi of memory, with a 16Gi memory
limit. It runs privileged in the release namespace.

- On OpenShift, the chart binds the worker service account to the
  `privileged` SCC (`worker.bindPrivilegedSCC: true`, the default).
- On other Kubernetes distributions with Pod Security Admission, label the
  release namespace so privileged Pods are allowed:

  ```bash
  kubectl label namespace bootc-volume-populator pod-security.kubernetes.io/enforce=privileged
  ```

Use a dedicated namespace for the release and do not let tenants create or
modify workloads in it.

## Add the Helm repository

```bash
helm repo add bootc-volume-populator https://raffaelespazzoli.github.io/bootc-volume-populator
helm repo update
helm search repo bootc-volume-populator --versions --devel
```

Release candidates such as `0.1.0-rc1` are prereleases. Helm lists and
installs them only with `--devel` or an explicit `--version`.

## Configure values

Create a `values.yaml`:

```yaml
# A lowercase UUID that identifies this installation. Keep it for the life of
# the installation, including uninstall and reinstall.
installationId: "3f6c2a8e-5b1d-4c7e-9a40-2d8e6f1b7c35"
# The StorageClass your PVCs and the scratch volumes use.
storageClassName: ontap-san
```

Generate your own ID with `uuidgen | tr 'A-Z' 'a-z'`. The chart's default ID
is a placeholder; replace it so that two installations never share one.
Reinstalling with the same ID lets the controller adopt the requests and
volumes the previous installation left behind.

Leave `controller.image` unset when you install from the Helm repository. The
released chart already carries the digest of the image it was built with.

Other values you may need:

| Value | Default | Purpose |
| --- | --- | --- |
| `sourcePullSecretName` | `""` | Secret in the release namespace with registry credentials. Empty means anonymous pulls. |
| `trustBundleSecretName` | `""` | Secret in the release namespace with a PEM bundle under key `ca.crt`, for registries with a private CA. |
| `retryLimit` | `3` | Automatic retries after the first attempt for transient failures. |
| `worker.resources` | 2 CPU, 8Gi request; 16Gi limit | Converter Pod resources. |
| `worker.bindPrivilegedSCC` | `true` | OpenShift SCC binding for the worker. Set `false` on other distributions. |
| `logLevel` | `info` | `info` or `debug`. |

!!! warning "`logLevel: debug`"
    `debug` adds high-frequency reconcile logging and can leak registry
    credentials into worker Pod logs. Keep `info` unless you accept that
    risk, and redact debug logs before you share them.

The chart's `values.schema.json` rejects unknown keys.

### Optional: registry credentials

For private images, create a `kubernetes.io/dockerconfigjson` Secret in the
release namespace and name it in `sourcePullSecretName`:

```bash
kubectl -n bootc-volume-populator create secret docker-registry bootc-source-pull \
  --docker-server=quay.io \
  --docker-username="$REGISTRY_USER" \
  --docker-password="$REGISTRY_PASSWORD"
```

```yaml
sourcePullSecretName: bootc-source-pull
```

Rules the controller applies:

- The `auths` key must be the exact registry host from the image reference,
  such as `quay.io`. URL forms and path aliases do not match.
- Each entry needs a username and password. `credsStore`, `credHelpers` and
  identity tokens are rejected.
- Once a Secret is configured, it is used for every `BootcImage`. An image
  whose registry has no entry, or a missing or malformed Secret, fails with a
  credential reason. There is no fallback to anonymous access.
- The controller re-reads the Secret at every preflight, so you can rotate it
  in place.

### Optional: private certificate authority

If your registry uses a private CA, put the PEM bundle in a Secret under the
key `ca.crt` and set `trustBundleSecretName`:

```bash
kubectl -n bootc-volume-populator create secret generic bootc-trust \
  --from-file=ca.crt=./ca-bundle.pem
```

```yaml
trustBundleSecretName: bootc-trust
```

When a bundle is set, the controller trusts only that bundle for HTTPS
registries. Include public roots in it if you also pull from public
registries.

## Install

```bash
helm install bootc-volume-populator bootc-volume-populator/bootc-volume-populator \
  -n bootc-volume-populator -f values.yaml
```

Add `--version <version>` to pin a chart version, or `--devel` for a release
candidate.

## Verify the installation

```bash
kubectl -n bootc-volume-populator rollout status deploy/bootc-volume-populator-bootc
kubectl get crd bootcimages.bootc-volume-populator.redhat-cop.com
kubectl get volumepopulators
```

The Deployment is named `<release>-bootc`. The `VolumePopulator` is named
`<namespace>-<release>-bootc` and lists `BootcImage` as its source kind.
Continue with [Getting started](getting-started.md).

## Upgrade

```bash
helm repo update
helm upgrade bootc-volume-populator bootc-volume-populator/bootc-volume-populator \
  -n bootc-volume-populator -f values.yaml
```

Keep the same `installationId`. Helm installs the `BootcImage` CRD from the
chart's `crds/` directory on first install but never upgrades or deletes it.
When a release changes the CRD, apply it yourself:

```bash
helm pull bootc-volume-populator/bootc-volume-populator --version <version> --untar
kubectl apply -f bootc-volume-populator/crds/
```

## Uninstall

```bash
helm uninstall bootc-volume-populator -n bootc-volume-populator
```

Uninstall removes the controller, RBAC and the `VolumePopulator`
registration. It deliberately keeps:

- the `BootcImage` CRD and every `BootcImage`;
- every populated PVC and its PersistentVolume;
- in-flight workers, scratch PVCs, primes and request records in the release
  namespace.

PVCs that were still waiting for population stay `Pending`. Reinstall with
the same `installationId` and the controller adopts and finishes or cleans up
what it left. Reinstall before you delete any of these resources by hand.
