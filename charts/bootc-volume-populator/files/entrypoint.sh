#!/usr/bin/env bash
# Product converter: image-builder / bootc → raw on the mounted output PVC.
# Provenance: Story 1.17 spike (hack/prototype/story117) + manual Block path.
set -euo pipefail
umask 077

stage=starting
fail_category=ConversionFailed
# Privileged pods remount host /dev; keep the kubelet termination file off /dev.
TERMINATION_LOG_PATH="${TERMINATION_LOG_PATH:-/var/run/bootc/termination-log}"
log() { printf '%s stage=%s %s\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)" "$stage" "$*"; }
write_result() {
  mkdir -p "$(dirname "${TERMINATION_LOG_PATH}")"
  printf '{"schemaVersion":1,"outcome":"%s","stage":"%s","category":"%s"}\n' "$1" "$2" "$3" > "${TERMINATION_LOG_PATH}"
}
finish() {
  rc=$?
  if ((rc != 0)); then
    log "failed rc=${rc} category=${fail_category}"
    write_result failed "${stage}" "${fail_category}"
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
  fail_category=UnsupportedConfiguration
  exit 2
}
[[ ${RUN_ID} =~ ^[a-f0-9-]{36}$ ]] || {
  echo "RUN_ID must be a UUID" >&2
  fail_category=UnsupportedConfiguration
  exit 2
}
case "${OUTPUT_MODE}" in
  filesystem|block) ;;
  *)
    echo "OUTPUT_MODE must be filesystem or block" >&2
    fail_category=UnsupportedConfiguration
    exit 2
    ;;
esac

mkdir -p "${BIB_OUT}" "${CACHE_DIR}" "${RPMMD_CACHE}"
# Keep pull/build temp on the containers emptyDir so a full scratch PVC
# is reserved for image-builder outputs/caches (spike used 40Gi scratch).
mkdir -p /var/lib/containers/tmp
export TMPDIR=/var/lib/containers/tmp

# Prefer the attempt-frozen installation trust when mounted by the controller.
if [[ -f /var/run/bootc-trust/ca.crt ]]; then
  export SSL_CERT_FILE=/var/run/bootc-trust/ca.crt
  export REQUESTS_CA_BUNDLE=/var/run/bootc-trust/ca.crt
fi

# Merge install-default + tenant docker config into one authfile for podman --authfile.
# Never podman login. Tenant keys win on duplicate registries. Prefer dockerconfigjson over dockercfg.
AUTH_ARGS=()
normalize_registry_auth() {
  local src=$1 dst=$2
  local body
  body="$(tr -d '\n\r\t ' <"${src}")"
  if [[ "${body}" == '{"auths":'*'}' ]]; then
    printf '%s\n' "${body}" >"${dst}"
    return 0
  fi
  if [[ "${body}" == '{'*'}' ]]; then
    printf '{"auths":%s}\n' "${body}" >"${dst}"
    return 0
  fi
  return 1
}
auth_sources=()
for auth_dir in /var/run/bootc-credentials/default /var/run/bootc-credentials/tenant; do
  src=""
  if [[ -f "${auth_dir}/.dockerconfigjson" ]]; then
    src="${auth_dir}/.dockerconfigjson"
  elif [[ -f "${auth_dir}/.dockercfg" ]]; then
    src="${auth_dir}/.dockercfg"
  fi
  [[ -n "${src}" ]] || continue
  norm="/scratch/auth-$(basename "${auth_dir}").json"
  if ! normalize_registry_auth "${src}" "${norm}"; then
    echo "registry auth file is not usable by podman" >&2
    fail_category=CredentialRejected
    exit 2
  fi
  auth_sources+=("${norm}")
done
if ((${#auth_sources[@]} > 0)); then
  auth_out=/scratch/containers-auth.json
  # python is present in the image-builder-cli base; merge auths without shell JSON surgery.
  if ! python3 - "${auth_out}" "${auth_sources[@]}" <<'PY'
import json, sys
out, paths = sys.argv[1], sys.argv[2:]
merged = {"auths": {}}
for path in paths:
    with open(path, encoding="utf-8") as f:
        data = json.load(f)
    auths = data.get("auths")
    if not isinstance(auths, dict):
        raise SystemExit(f"authfile missing auths object: {path}")
    merged["auths"].update(auths)
with open(out, "w", encoding="utf-8") as f:
    json.dump(merged, f, separators=(",", ":"))
    f.write("\n")
PY
  then
    echo "failed to merge registry auth files" >&2
    fail_category=CredentialRejected
    exit 2
  fi
  # Prefer explicit --authfile; also export for nested tools that read the env var.
  # Do not run podman login.
  AUTH_ARGS=(--authfile "${auth_out}")
  export REGISTRY_AUTH_FILE="${auth_out}"
  log "merged ${#auth_sources[@]} registry auth source(s) for podman --authfile"
fi

if [[ "${OUTPUT_MODE}" == "block" ]]; then
  [[ -b "${OUTPUT_BLOCK}" ]] || {
    echo "OUTPUT_BLOCK ${OUTPUT_BLOCK} is not a block device" >&2
    ls -la /var/block/output* >&2 || true
    fail_category=UnsupportedConfiguration
    exit 2
  }
else
  mkdir -p "${OUTPUT_DIR}"
fi

stage=pulling
fail_category=RegistryUnavailable
log "pull ${SOURCE_IMAGE}"
pull_log=/scratch/podman-pull.log
set +e
podman pull --arch amd64 --tls-verify=true "${AUTH_ARGS[@]}" "${SOURCE_IMAGE}" >"${pull_log}" 2>&1
pull_rc=$?
set -e
if ((pull_rc != 0)); then
  # Closed classification only — never copy registry bodies into the termination protocol.
  # Do not match bare 401/403: those substrings appear inside sha256 blob digests.
  if grep -Eiq 'no space left|ENOSPC|disk quota exceeded' "${pull_log}"; then
    fail_category=UnsupportedConfiguration
  elif grep -Eiq 'unauthorized|authentication required|invalid username|access denied|authorization failed|401 Unauthorized|403 Forbidden' "${pull_log}"; then
    fail_category=CredentialRejected
  else
    fail_category=RegistryUnavailable
  fi
  tail -n 40 "${pull_log}" >&2 || true
  exit "${pull_rc}"
fi
podman image exists "${SOURCE_IMAGE}"

stage=converting
fail_category=ConversionFailed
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
  fail_category=OutputVerificationFailed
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
  fail_category=OutputVerificationFailed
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
