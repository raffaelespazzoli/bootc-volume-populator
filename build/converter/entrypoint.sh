#!/usr/bin/env bash
# Product converter: image-builder / bootc → raw on the mounted output PVC.
# Provenance: Story 1.17 spike (hack/prototype/story117) + manual Block path.
set -euo pipefail
umask 077

stage=starting
log() { printf '%s stage=%s %s\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)" "$stage" "$*"; }
write_result() {
  printf '{"schemaVersion":1,"outcome":"%s","stage":"%s","category":"%s"}\n' "$1" "$2" "$3" > /dev/termination-log
}
finish() {
  rc=$?
  if ((rc != 0)); then
    log "failed rc=${rc}"
    write_result failed "${stage}" ConversionFailed
  fi
}
trap finish EXIT

: "${SOURCE_IMAGE:?}"
: "${RUN_ID:?}"
: "${ROOTFS:=ext4}"
: "${OUTPUT_MODE:=filesystem}"
: "${OUTPUT_DIR:=/output}"
: "${OUTPUT_BLOCK:=/var/block/output}"
: "${BIB_OUT:=/scratch/bib-out}"
: "${CACHE_DIR:=/scratch/cache/osbuild}"
: "${RPMMD_CACHE:=/scratch/cache/rpmmd}"

[[ ${SOURCE_IMAGE} =~ ^[a-z0-9._/-]+@sha256:[a-f0-9]{64}$ ]] || {
  echo "SOURCE_IMAGE must be digest-pinned" >&2
  exit 2
}
[[ ${RUN_ID} =~ ^[a-f0-9-]{36}$ ]] || {
  echo "RUN_ID must be a UUID" >&2
  exit 2
}
case "${OUTPUT_MODE}" in
  filesystem|block) ;;
  *) echo "OUTPUT_MODE must be filesystem or block" >&2; exit 2 ;;
esac

mkdir -p /scratch/tmp "${BIB_OUT}" "${CACHE_DIR}" "${RPMMD_CACHE}"
export TMPDIR=/scratch/tmp

if [[ "${OUTPUT_MODE}" == "block" ]]; then
  [[ -b "${OUTPUT_BLOCK}" ]] || {
    echo "OUTPUT_BLOCK ${OUTPUT_BLOCK} is not a block device" >&2
    ls -la /var/block/output* >&2 || true
    exit 2
  }
else
  mkdir -p "${OUTPUT_DIR}"
fi

stage=pulling
log "pull ${SOURCE_IMAGE}"
podman pull --arch amd64 --tls-verify=true "${SOURCE_IMAGE}"
podman image exists "${SOURCE_IMAGE}"

stage=converting
log "image-builder build --bootc-ref … raw"
# Migrated from bootc-image-builder --type raw (Story 1.17) to image-builder CLI.
image-builder --verbose build \
  --progress verbose \
  --cache "${CACHE_DIR}" \
  --rpmmd-cache "${RPMMD_CACHE}" \
  --bootc-ref "${SOURCE_IMAGE}" \
  --bootc-default-fs "${ROOTFS}" \
  --output-dir "${BIB_OUT}" \
  raw

RAW_PATH=""
for candidate in "${BIB_OUT}/image/disk.raw" "${BIB_OUT}/disk.raw"; do
  if [[ -f "${candidate}" ]]; then
    RAW_PATH="${candidate}"
    break
  fi
done
if [[ -z "${RAW_PATH}" ]]; then
  RAW_PATH="$(
    find "${BIB_OUT}" -type f -name '*.raw' -printf '%s %p\n' 2>/dev/null \
      | sort -nr \
      | head -n 1 \
      | awk '{ $1=""; sub(/^ /,""); print }' \
      || true
  )"
fi
[[ -n "${RAW_PATH}" && -f "${RAW_PATH}" ]] || {
  find "${BIB_OUT}" -maxdepth 4 -type f -printf '%p %s\n' || true
  echo "raw output missing under ${BIB_OUT}" >&2
  exit 1
}
bytes=$(stat -c '%s' "${RAW_PATH}")
[[ "${bytes}" -gt 1048576 ]] || {
  echo "raw output too small: ${bytes}" >&2
  exit 1
}
log "found ${RAW_PATH} bytes=${bytes}"

if [[ "${OUTPUT_MODE}" == "block" ]]; then
  stage=writing
  log "dd ${RAW_PATH} → ${OUTPUT_BLOCK}"
  dd if="${RAW_PATH}" of="${OUTPUT_BLOCK}" bs=16M status=progress conv=fsync
  sync
  stage=verifying
  block_bytes=$(blockdev --getsize64 "${OUTPUT_BLOCK}")
  [[ "${block_bytes}" -ge "${bytes}" ]] || {
    echo "block device smaller than image: block=${block_bytes} image=${bytes}" >&2
    exit 1
  }
  sig=$(dd if="${OUTPUT_BLOCK}" bs=1 skip=512 count=8 status=none)
  [[ "${sig}" == "EFI PART" ]] || {
    echo "missing GPT header at LBA1" >&2
    exit 1
  }
else
  stage=writing
  mkdir -p "${OUTPUT_DIR}"
  # Stable product path for Filesystem primes.
  cp -f "${RAW_PATH}" "${OUTPUT_DIR}/disk.raw"
  sync
  stage=verifying
  [[ -f "${OUTPUT_DIR}/disk.raw" ]] || {
    echo "filesystem raw missing at ${OUTPUT_DIR}/disk.raw" >&2
    exit 1
  }
  out_bytes=$(stat -c '%s' "${OUTPUT_DIR}/disk.raw")
  [[ "${out_bytes}" -eq "${bytes}" ]] || {
    echo "copied raw size mismatch: ${out_bytes} vs ${bytes}" >&2
    exit 1
  }
fi

write_result succeeded verifying Success
log "succeeded bytes=${bytes}"
stage=done
