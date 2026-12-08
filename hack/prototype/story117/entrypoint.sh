#!/usr/bin/env bash
# Story 1.17 spike: nested-capable bootc-image-builder → raw on mounted PVC.
set -euo pipefail
umask 077

stage=starting
log() { printf '%s stage=%s %s\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)" "$stage" "$*"; }
finish() {
  rc=$?
  if ((rc != 0)); then
    log "failed rc=${rc}"
    printf '{"schemaVersion":1,"outcome":"failed","stage":"%s","category":"ConversionFailed"}\n' "$stage" > /dev/termination-log
  fi
}
trap finish EXIT

: "${SOURCE_IMAGE:?}"
: "${RUN_ID:?}"
: "${ROOTFS:=ext4}"
: "${OUTPUT_DIR:=/output}"
RAW_PATH="${OUTPUT_DIR}/image/disk.raw"

[[ ${SOURCE_IMAGE} =~ ^[a-z0-9._/-]+@sha256:[a-f0-9]{64}$ ]] || {
  echo "SOURCE_IMAGE must be digest-pinned" >&2
  exit 2
}
[[ ${RUN_ID} =~ ^[a-f0-9-]{36}$ ]] || {
  echo "RUN_ID must be a UUID" >&2
  exit 2
}

mkdir -p /scratch/containers /scratch/tmp "${OUTPUT_DIR}"
export TMPDIR=/scratch/tmp
# Prefer scratch-backed container storage when present.
if [[ -d /var/lib/containers ]]; then
  # Keep image default store; scratch is still used for TMPDIR.
  :
fi

stage=pulling
log "pull ${SOURCE_IMAGE}"
# bib resolves the platform manifest digest from local storage; pin SOURCE_IMAGE to
# the amd64 manifest digest (not a multi-arch index) so pull and build agree.
podman pull --arch amd64 --tls-verify=true "${SOURCE_IMAGE}"
podman image exists "${SOURCE_IMAGE}"

stage=converting
log "bootc-image-builder --type raw --rootfs ${ROOTFS}"
# /store and /rpmmd must be node-local (emptyDir): chcon root_t fails on many CSI PVCs.
# Output remains the mounted PVC prime path.
bootc-image-builder \
  --type raw \
  --rootfs "${ROOTFS}" \
  --output "${OUTPUT_DIR}" \
  "${SOURCE_IMAGE}"

stage=verifying
log "expect raw at ${RAW_PATH}"
[[ -f "${RAW_PATH}" ]] || {
  log "listing ${OUTPUT_DIR}"
  find "${OUTPUT_DIR}" -maxdepth 3 -type f -printf '%p %s\n' || true
  echo "raw output missing at ${RAW_PATH}" >&2
  exit 1
}
bytes=$(stat -c '%s' "${RAW_PATH}")
[[ "${bytes}" -gt 1048576 ]] || {
  echo "raw output too small: ${bytes}" >&2
  exit 1
}
# Marker for independent remount verification (not a product contract).
printf '%s\n' "${RUN_ID}" > "${OUTPUT_DIR}/story117.run-id"
printf '%s\n' "${SOURCE_IMAGE}" > "${OUTPUT_DIR}/story117.source"
printf '%s\n' "${bytes}" > "${OUTPUT_DIR}/story117.bytes"
# Allow a non-root remount verifier to read markers + raw without granting write.
chmod a+rX "${OUTPUT_DIR}" "${OUTPUT_DIR}/image" "${RAW_PATH}" \
  "${OUTPUT_DIR}/story117.run-id" "${OUTPUT_DIR}/story117.source" "${OUTPUT_DIR}/story117.bytes"

printf '{"schemaVersion":1,"outcome":"succeeded","stage":"verifying","category":"Success","rawPath":"image/disk.raw","bytes":%s}\n' "${bytes}" > /dev/termination-log
log "succeeded bytes=${bytes}"
stage=done
