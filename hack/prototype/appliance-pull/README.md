# Pod-hosted appliance image-pull probe

This is a focused feasibility experiment requested on 2026-11-11, not the
production Go-worker refactor or a full conversion/storage acceptance test.

The container packages the previously published public worker OS and Soteria's
pinned QEMU runtime. `launch.sh` boots it directly with KVM and user-mode
networking. No KubeVirt VM/VMI is created. `guest-pull.sh` runs inside the guest,
formats only the new disposable disk with serial `pull-scratch`, and uses a fresh
OverlayFS Podman store. It anonymously pulls the pinned public Fedora bootc
source, checks its digest, then runs `/usr/bin/true` from the pulled image without
container networking. The guest shuts down and the host checks both QEMU's exit
and an exact per-run pass marker.

The initial profile requests device-plugin `devices.kubevirt.io/kvm: 1`, drops
all capabilities, sets no privilege escalation, uses RuntimeDefault seccomp and
a read-only outer root filesystem, and accepts the namespace-assigned nonroot
UID. It has no API token, host namespaces, hostPath or user PVC. Scratch and the
OS overlay are disposable emptyDir files. Guest root privileges are inside the
QEMU VM. Guest networking uses QEMU user-mode networking rather than host taps.
This is a starting profile, not proof of admission or success; consult the
recorded result for the actual admitted profile and outcome.

The requested probe differs from the earlier failing nested-Podman test:
Podman executes against the guest kernel instead of creating its namespaces in
the outer Pod's kernel context. The outer container only runs QEMU.

Artifacts for the first execution are retained in `bin/appliance-pull-probe/`
(ignored build/evidence directory): run identifier, cloud-init user-data,
meta-data, network-config, seed ISO, digest pin, resource manifests and captured
observations. The guest script is supplied through this test-only NoCloud seed;
Story 1.13 will instead package the Go runtime in the guest image. It does not
receive private credentials. The concrete commands and results are recorded in
`docs/appliance-pull-probe-evidence.json` when the execution finishes.

Image build:

```sh
podman build -f hack/prototype/appliance-pull/Containerfile \
  -t quay.io/raffaelespazzoli/bootc-volume-upload-worker:appliance-pull-probe-20261111 \
  hack/prototype/appliance-pull
```

Do not rerun retained manifests against existing names or reuse scratch from a
prior attempt. Generate a fresh run identifier and NoCloud seed, pin the built
image by its published digest, and create only isolated probe resources. Collect
terminal Pod status, admitted security context/SCC, events and serial logs before
UID-checked cleanup. Pod success alone is not enough: require the fresh-store,
verified-digest, container-execution and per-run success markers plus QEMU exit 0.

## Observed result — 2026-11-11

Passed on etl7 in 141 seconds from final container start to completion:
empty image store → public pinned bootc pull → exact digest match → container
execution → guest shutdown → QEMU exit 0 → terminal Pod Succeeded.
Podman 5.8.9 ran as root inside the guest; QEMU 10.1.0 ran as UID 1001350000
in the outer Pod admitted under restricted-v2. No added capabilities or elevated
SCC were needed for this focused path. Full conversion and PVC mapping remain
unproven by this test.

The published probe image digest in the evidence contains the initial launcher.
The successful run overrides it with the corrected `launch.sh` from an immutable
ConfigMap (`command: [/bin/bash, /seed/launch.sh]`). Rebuild the Containerfile to
bake in the correction; do not assume the recorded image alone includes it.
QEMU needs disk serial on `-device virtio-blk-pci` and explicit `bootindex=1`
for the OS with strict boot enabled.

The successful NoCloud seed masks `serial-getty@ttyS0.service` in `bootcmd` so
that a login process does not manipulate the diagnostic serial console. The
pull writes to a guest log file and emits that log after completion. An earlier
attempt was interrupted while serial-getty initialized; the precise signal
source was not established. The final seed starts a oneshot service after
network-online and cloud-final, with a 1200-second timeout and poweroff in
ExecStopPost. QEMU has a 1500-second bound; the Pod has an 1800-second deadline.

All four attempts' Pod, ConfigMap and ServiceAccount resources were collected
and deleted with UID/resourceVersion preconditions. The public probe image and
local ignored evidence remain. The shell scripts are test scaffolding, not the
production language decision; Story 1.13 retains the Go runtime requirement.
