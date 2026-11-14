#!/bin/bash
# Feasibility only: production uses packaged Go and a distinct contract.
set -euo pipefail
test -c /dev/kvm
test -b /dev/bootc-scratch
output=/dev/bootc-output
if test -d /output; then
  read -r available blocksize < <(stat -f -c '%a %S' /output)
  capacity=$((available * blocksize / 512 * 512))
  test "$capacity" -gt 0
  if test "$capacity" -gt 21474836480; then capacity=21474836480; fi
  output=/output/disk.img
  (set -o noclobber; : > "$output")
  truncate -s "$capacity" "$output"
  chmod 0666 "$output"
else
  test -b "$output"
fi
helper=''
trap 'if test -n "$helper"; then kill "$helper" 2>/dev/null || true; wait "$helper" 2>/dev/null || true; fi' EXIT
extra=()
if test -d /credentials; then
  /usr/libexec/virtiofsd --shared-dir /credentials --socket-path /work/credentials.sock \
    --sandbox none --readonly --cache never --inode-file-handles=never \
    --translate-uid "squash-guest:0:$(id -u):4294967295" \
    --translate-gid "squash-guest:0:$(id -g):4294967295" &
  helper=$!
  for unused in $(seq 1 30); do
    test -S /work/credentials.sock && break
    kill -0 "$helper"
    sleep 1
  done
  test -S /work/credentials.sock
  extra=(-chardev socket,id=credentials,path=/work/credentials.sock -device vhost-user-fs-pci,chardev=credentials,tag=credentials)
fi
qemu-img create -f qcow2 -F raw -b /appliance/disk.raw /work/os.qcow2
timeout --signal=TERM --kill-after=30s 7200s /usr/libexec/qemu-kvm \
  -object memory-backend-memfd,id=mem,size=8192M,share=on \
  -machine q35,accel=kvm,memory-backend=mem -cpu host -smp 2 -m 8192 \
  -nodefaults -display none -monitor none -serial stdio \
  -drive file=/work/os.qcow2,format=qcow2,if=none,id=os,cache=none \
  -device virtio-blk-pci,drive=os,bootindex=1 \
  -drive file=/dev/bootc-scratch,format=raw,if=none,id=scratch,cache=none \
  -device virtio-blk-pci,drive=scratch,serial=scratch-probe \
  -drive "file=$output,format=raw,if=none,id=output,cache=none" \
  -device virtio-blk-pci,drive=output,serial=output-probe \
  -drive file=/seed/seed.iso,format=raw,if=virtio,readonly=on \
  -netdev user,id=net0 -device virtio-net-pci,netdev=net0,mac=52:54:00:12:34:56 \
  "${extra[@]}" -boot strict=on -no-reboot
