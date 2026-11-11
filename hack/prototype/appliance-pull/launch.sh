#!/bin/bash
set -euo pipefail
: "${PROBE_ID:?}"
test -c /dev/kvm
qemu-img create -f qcow2 -F raw -b /appliance/disk.raw /work/os.qcow2
qemu-img create -f qcow2 /work/scratch.qcow2 40G
printf 'APPLIANCE_HOST_START id=%s uid=%s\n' "$PROBE_ID" "$(id -u)"
set +e
timeout --signal=TERM --kill-after=30s 1500s /usr/libexec/qemu-kvm \
  -machine q35,accel=kvm -cpu host -smp 2 -m 4096 \
  -nodefaults -display none -monitor none -serial stdio \
  -drive file=/work/os.qcow2,format=qcow2,if=none,id=os,cache=none \
  -device virtio-blk-pci,drive=os,bootindex=1 \
  -drive file=/work/scratch.qcow2,format=qcow2,if=none,id=scratch,cache=none \
  -device virtio-blk-pci,drive=scratch,serial=pull-scratch \
  -drive file=/seed/seed.iso,format=raw,if=virtio,readonly=on \
  -netdev user,id=net0 -device virtio-net-pci,netdev=net0,mac=52:54:00:12:34:56 \
  -boot strict=on -no-reboot 2>&1 | tee /work/console.log
rc=${PIPESTATUS[0]}
set -e
printf 'APPLIANCE_HOST_EXIT id=%s qemuExit=%s\n' "$PROBE_ID" "$rc"
test "$rc" -eq 0
tr -d '\r' < /work/console.log | grep -Fx "APPLIANCE_PULL_PASS id=$PROBE_ID"
