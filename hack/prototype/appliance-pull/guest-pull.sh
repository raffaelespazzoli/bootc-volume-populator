#!/bin/bash
set -euo pipefail
exec >/dev/ttyS0 2>&1
: "${PROBE_ID:?}" "${SOURCE_IMAGE:?}"
trap 'rc=$?; printf "APPLIANCE_GUEST_EXIT id=%s code=%s\n" "$PROBE_ID" "$rc"; sync' EXIT
printf 'APPLIANCE_GUEST_START id=%s kernel=%s\n' "$PROBE_ID" "$(uname -r)"
nm-online -q --timeout=90
udevadm settle --timeout=30
scratch=/dev/disk/by-id/virtio-pull-scratch
test -b "$scratch"
test "$(blockdev --getsize64 "$scratch")" = 42949672960
# This is a new disposable QEMU disk, never a host device or user PVC.
mkfs.ext4 -q "$scratch"
mkdir -p /var/lib/appliance-probe/scratch
mount "$scratch" /var/lib/appliance-probe/scratch
mkdir -p /var/lib/appliance-probe/scratch/{storage,tmp}
export TMPDIR=/var/lib/appliance-probe/scratch/tmp
export CONTAINERS_STORAGE_CONF=/run/appliance-probe-storage.conf
cat > "$CONTAINERS_STORAGE_CONF" <<'CONFIG'
[storage]
driver="overlay"
runroot="/run/appliance-probe-storage"
graphroot="/var/lib/appliance-probe/scratch/storage"
CONFIG
printf '{"auths":{}}\n' > /run/appliance-probe-auth.json
podman version
podman info --format 'ROOTLESS={{.Host.Security.Rootless}} GRAPHROOT={{.Store.GraphRoot}} DRIVER={{.Store.GraphDriverName}}'
test -z "$(podman images -aq)"
printf 'APPLIANCE_FRESH_STORE id=%s images=0\n' "$PROBE_ID"
timeout --signal=TERM --kill-after=15s 900s podman pull --authfile /run/appliance-probe-auth.json "$SOURCE_IMAGE" > /var/lib/appliance-probe/pull.log 2>&1 || { rc=$?; cat /var/lib/appliance-probe/pull.log; exit "$rc"; }
cat /var/lib/appliance-probe/pull.log
digest=$(podman image inspect --format '{{.Digest}}' "$SOURCE_IMAGE")
test "$digest" = "${SOURCE_IMAGE##*@}"
printf 'APPLIANCE_PULL_VERIFIED id=%s digest=%s\n' "$PROBE_ID" "$digest"
podman run --rm --network=none --entrypoint /usr/bin/true "$SOURCE_IMAGE"
printf 'APPLIANCE_CONTAINER_RUN_PASS id=%s\n' "$PROBE_ID"
printf 'APPLIANCE_PULL_PASS id=%s\n' "$PROBE_ID"
