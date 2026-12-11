# Getting started

This page walks through two ways to use the populator:

- **A. Boot one VM from a bootc image.** The populated PVC becomes the VM's
  root disk.
- **B. Publish a golden base image.** The populated PVC backs a CDI
  `DataSource` in `openshift-virtualization-os-images`, and new VMs clone it.

Both assume you have finished the [installation](installation.md) and that
the examples' `storageClassName` matches the chart's `storageClassName`. The
examples use `ontap-san`; replace it with yours.

Every example uses `volumeMode: Block`. The `BootcImage` and the PVC must
always be in the same namespace, and that namespace must not be the
populator's release namespace.

## Use case A: a VM whose root disk comes from a bootc image

### 1. Request the disk

```yaml
apiVersion: v1
kind: Namespace
metadata:
  name: bootc-demo
---
apiVersion: bootc-volume-populator.redhat-cop.com/v1alpha1
kind: BootcImage
metadata:
  name: fedora-bootc
  namespace: bootc-demo
spec:
  image: quay.io/fedora/fedora-bootc:46
---
apiVersion: v1
kind: PersistentVolumeClaim
metadata:
  name: fedora-bootc
  namespace: bootc-demo
spec:
  storageClassName: ontap-san
  volumeMode: Block
  accessModes: [ReadWriteMany]
  resources:
    requests:
      storage: 20Gi
  dataSourceRef:
    apiGroup: bootc-volume-populator.redhat-cop.com
    kind: BootcImage
    name: fedora-bootc
```

A Fedora bootc image produces a raw disk of about 13.5Gi, so 20Gi leaves
room. Use `ReadWriteMany` if your storage supports it for block volumes; it
allows live migration. `ReadWriteOnce` also works.

### 2. Create the VM

```yaml
apiVersion: kubevirt.io/v1
kind: VirtualMachine
metadata:
  name: fedora-bootc
  namespace: bootc-demo
spec:
  runStrategy: Always
  template:
    spec:
      domain:
        cpu:
          cores: 2
        memory:
          guest: 4Gi
        devices:
          disks:
            - name: rootdisk
              disk:
                bus: virtio
          interfaces:
            - name: default
              masquerade: {}
      networks:
        - name: default
          pod: {}
      volumes:
        - name: rootdisk
          persistentVolumeClaim:
            claimName: fedora-bootc
```

You can create the VM right away. It starts once the PVC binds. With a
`WaitForFirstConsumer` StorageClass, the VM is also what triggers population:
the library waits until a Pod that uses the PVC is scheduled.

The upstream `fedora-bootc` image has no login user. To sign in, build your
own image from it with a user and SSH key, or with cloud-init, and reference
that image in the `BootcImage`.

### 3. Watch progress

The PVC stays `Pending` while the disk is built. Read the populator's status
annotations:

```bash
kubectl -n bootc-demo get pvc fedora-bootc -o jsonpath='{.metadata.annotations.bootc-volume-populator\.redhat-cop\.com/phase}{" "}{.metadata.annotations.bootc-volume-populator\.redhat-cop\.com/stage}{" "}{.metadata.annotations.bootc-volume-populator\.redhat-cop\.com/reason}{"\n"}'
```

A healthy run moves through `in-progress` stages such as `provisioning`,
`converting` and `binding`, and ends with `succeeded complete Succeeded`.
The PVC events show the same transitions:

```bash
kubectl -n bootc-demo get events --field-selector involvedObject.name=fedora-bootc --sort-by=.lastTimestamp
```

If the PVC stays `Pending`:

- **No populator annotations yet.** The library has not handed the request
  to the controller. Check the PVC events, that the StorageClass exists, and
  that `kubectl get volumepopulators` lists `BootcImage`. With
  `WaitForFirstConsumer`, make sure something uses the PVC.
- **`phase=failed`.** Read `reason`. `UnsupportedConfiguration` at the
  `preflight` stage usually means the PVC's StorageClass differs from the
  chart's `storageClassName`, or the access mode is not a single
  `ReadWriteOnce` or `ReadWriteMany`. Credential reasons point at the
  registry Secret.
- **`phase=pending` with `reason=RetryScheduled`.** A transient failure will
  be retried at the time in `next-retry-at`.

The [Architecture](architecture.md#retries) page groups the reasons by what
each one needs from you.

## Use case B: a golden base image for OpenShift Virtualization

OpenShift Virtualization keeps its boot sources as `DataSource` objects in
the `openshift-virtualization-os-images` namespace. VMs in any namespace can
clone them, and the console lists them as bootable volumes. Here the populated
PVC is that boot source.

### 1. Populate the golden PVC

```yaml
apiVersion: bootc-volume-populator.redhat-cop.com/v1alpha1
kind: BootcImage
metadata:
  name: fedora-bootc-golden
  namespace: openshift-virtualization-os-images
spec:
  image: quay.io/fedora/fedora-bootc:46
---
apiVersion: v1
kind: PersistentVolumeClaim
metadata:
  name: fedora-bootc-golden
  namespace: openshift-virtualization-os-images
spec:
  storageClassName: ontap-san
  volumeMode: Block
  accessModes: [ReadWriteMany]
  resources:
    requests:
      storage: 20Gi
  dataSourceRef:
    apiGroup: bootc-volume-populator.redhat-cop.com
    kind: BootcImage
    name: fedora-bootc-golden
```

Nothing mounts this PVC directly, so this use case needs the installation's
`storageClassName` to use `Immediate` volume binding. With
`WaitForFirstConsumer`, the golden PVC is never populated.

### 2. Point a DataSource at it

```yaml
apiVersion: cdi.kubevirt.io/v1beta1
kind: DataSource
metadata:
  name: fedora-bootc
  namespace: openshift-virtualization-os-images
  labels:
    # Optional. The OpenShift console uses these as defaults when you create
    # a VM from this bootable volume.
    instancetype.kubevirt.io/default-instancetype: u1.medium
    instancetype.kubevirt.io/default-preference: fedora
spec:
  source:
    pvc:
      name: fedora-bootc-golden
      namespace: openshift-virtualization-os-images
```

The `DataSource` reports `Ready` once the PVC is `Bound`, that is, once
population has succeeded.

### 3. Create VMs that clone it

```yaml
apiVersion: kubevirt.io/v1
kind: VirtualMachine
metadata:
  name: fedora-bootc-1
  namespace: bootc-demo
spec:
  runStrategy: Always
  dataVolumeTemplates:
    - metadata:
        name: fedora-bootc-1-rootdisk
      spec:
        sourceRef:
          kind: DataSource
          name: fedora-bootc
          namespace: openshift-virtualization-os-images
        storage:
          storageClassName: ontap-san
          volumeMode: Block
          accessModes: [ReadWriteMany]
          resources:
            requests:
              storage: 20Gi
  template:
    spec:
      domain:
        cpu:
          cores: 2
        memory:
          guest: 4Gi
        devices:
          disks:
            - name: rootdisk
              disk:
                bus: virtio
          interfaces:
            - name: default
              masquerade: {}
      networks:
        - name: default
          pod: {}
      volumes:
        - name: rootdisk
          dataVolume:
            name: fedora-bootc-1-rootdisk
```

Each VM gets its own clone. The root disk must be at least as large as the
golden PVC. The user who creates the VM needs permission to clone from
`openshift-virtualization-os-images`; OpenShift Virtualization grants this to
authenticated users by default.

### 4. Keep the golden image current

A populated PVC never changes. The controller resolves the image tag to a
digest once, and a request that succeeded is never reopened, so pushing a
new `:46` does not update `fedora-bootc-golden`. To roll forward, create a
new `BootcImage` and PVC for the new digest, wait until the PVC is `Bound`,
and then repoint the `DataSource`:

```bash
oc -n openshift-virtualization-os-images patch datasource fedora-bootc --type merge \
  -p '{"spec":{"source":{"pvc":{"name":"fedora-bootc-golden-<digest12>","namespace":"openshift-virtualization-os-images"}}}}'
```

New VMs clone the new disk. Existing VMs keep theirs and update through
`bootc upgrade` or your fleet manager.

CDI's `DataImportCron` cannot drive this loop. It imports with CDI's own
registry importer, and it cannot create a PVC that uses this populator.

The [image-mode-fleet](https://github.com/raffaelespazzoli/image-mode-fleet)
repository automates the loop with a CronJob. Its
[`refresh-golden-image.sh`](https://github.com/raffaelespazzoli/image-mode-fleet/blob/main/platform/os-base-images/fedora/refresh-golden-image.sh)
resolves the current digest of a tag, creates one `BootcImage` and PVC per
digest, repoints the `DataSource` once the new PVC is `Bound`, and keeps the
newest two golden PVCs. The CronJob, RBAC and `DataSource` live in
[`golden-image.yaml`](https://github.com/raffaelespazzoli/image-mode-fleet/blob/main/platform/os-base-images/fedora/golden-image.yaml).
