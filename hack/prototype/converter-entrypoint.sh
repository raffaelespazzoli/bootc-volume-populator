#!/usr/bin/env bash
set -euo pipefail
umask 077
stage=pulling
log_stage() {
  printf '%s stage=%s state=%s\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)" "$stage" "$1"
}
finish() {
  rc=$?
  if ((rc != 0)); then
    log_stage failed
    printf '{"schemaVersion":1,"outcome":"failed","stage":"%s","category":"ConversionFailed"}\n' "$stage" > /dev/termination-log
  fi
}
trap finish EXIT
[[ ${SOURCE_IMAGE:-} =~ ^quay.io/raffaelespazzoli/bootc-volume-upload-test@sha256:[a-f0-9]{64}$ ]]
[[ ${RUN_ID:-} =~ ^[a-f0-9-]{36}$ ]]
# Refuse reuse, including a partial output. Retry uses fresh claims.
mkdir /output/attempt
mkdir /scratch/home /scratch/run /scratch/storage /scratch/cache
[[ $(id -u) == 1000 ]]
export TMPDIR=/tmp
export CONTAINERS_GRAPHROOT=/scratch/storage CONTAINERS_RUNROOT=/scratch/run/storage
export HOME=/scratch/home XDG_RUNTIME_DIR=/scratch/run XDG_CACHE_HOME=/scratch/cache
export CONTAINERS_STORAGE_CONF=/scratch/storage.conf
export CONTAINERS_CONF=/usr/local/etc/bootc-prototype/containers.conf
cat > "$CONTAINERS_STORAGE_CONF" <<'STORAGE'
[storage]
driver = "vfs"
runroot = "/scratch/run/storage"
graphroot = "/scratch/storage"
STORAGE
printf '{"auths":{}}\n' > /scratch/anonymous.json
export REGISTRY_AUTH_FILE=/scratch/anonymous.json
log_stage started
image-builder version
podman version
# Prove the pinned worker can establish rootless storage before conversion.
[[ $(podman info --format '{{.Host.Security.Rootless}}') == true ]]
podman --log-level=debug pull --authfile /scratch/anonymous.json "$SOURCE_IMAGE"
log_stage completed
stage=converting
log_stage started
image-builder --verbose build --progress verbose --cache /scratch/cache/osbuild --rpmmd-cache /scratch/cache/rpmmd --bootc-ref "$SOURCE_IMAGE" --bootc-default-fs ext4 --output-dir /output/attempt raw
log_stage completed
stage=verifying
log_stage started
python3 /usr/local/lib/prototype/verify-disk.py write /output/attempt "$RUN_ID" "$SOURCE_IMAGE"
printf '{"schemaVersion":1,"outcome":"succeeded","stage":"verifying","category":"Success"}\n' > /dev/termination-log
log_stage completed
