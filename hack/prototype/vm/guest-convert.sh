#!/usr/bin/env bash
set -euo pipefail
umask 077
# Environment is generated from validated digest/UUID inputs by experiment.py.
source /etc/bootc-experiment.env
# Serial output descriptors are inherited from the systemd service.
export TERM=dumb
stage=bootstrap
log() { printf '%s BOOTC_VM_STAGE %s\n' "$(date -u +%FT%TZ)" "$stage"; }
log
systemctl disable --now sshd.service sshd.socket 2>/dev/null || true
cat /etc/os-release
uname -a
# Record repository metadata and exact resolved package transaction for reproducibility.
dnf repolist
dnf install -y podman-5:5.8.9-1.fc44.x86_64
[[ $(rpm -q --qf '%{EPOCH}:%{VERSION}-%{RELEASE}.%{ARCH}' podman) == 5:5.8.9-1.fc44.x86_64 ]]
rpm -qa --qf '%{NAME}-%{EPOCH}:%{VERSION}-%{RELEASE}.%{ARCH}\n' | sort
for cmd in python3 mkfs.xfs mount lsblk blockdev dd sha256sum timeout; do command -v "$cmd"; done
udevadm settle --timeout=30
scratch=$(python3 /usr/local/lib/bootc/disk-guard.py "$SCRATCH_SERIAL" 42949672960)
output=$(python3 /usr/local/lib/bootc/disk-guard.py "$OUTPUT_SERIAL" 21474836480)
[[ "$scratch" != "$output" ]]
# Both guards finish before the first destructive guest operation.
mkfs.xfs "$scratch"
mkdir /scratch
mount "$scratch" /scratch
mkdir /scratch/storage /scratch/run /scratch/cache /scratch/attempt /scratch/tmp
export TMPDIR=/scratch/tmp
export REGISTRY_AUTH_FILE=/scratch/anonymous.json
printf '{"auths":{}}\n' > "$REGISTRY_AUTH_FILE"
# Guest and builder use matching storage paths; no cluster host path is mounted.
cat > /scratch/storage.conf <<'STORAGE'
[storage]
driver="overlay"
runroot="/scratch/run/storage"
graphroot="/scratch/storage"
STORAGE
export CONTAINERS_STORAGE_CONF=/scratch/storage.conf
stage=pulling; log
podman --log-level=debug pull --authfile "$REGISTRY_AUTH_FILE" "$SOURCE_IMAGE"
podman --log-level=debug pull --authfile "$REGISTRY_AUTH_FILE" "$WORKER_IMAGE"
stage=converting; log
podman run --rm --privileged --security-opt label=disable --user 0 \
  --entrypoint /usr/bin/image-builder \
  --env CONTAINERS_STORAGE_CONF=/scratch/storage.conf \
  --env CONTAINERS_GRAPHROOT=/scratch/storage --env CONTAINERS_RUNROOT=/scratch/run/storage \
  --env CONTAINERS_CONF=/usr/share/containers/containers.conf \
  --env REGISTRY_AUTH_FILE=/scratch/anonymous.json --env TMPDIR=/scratch/tmp \
  --volume /scratch:/scratch --volume /dev:/dev \
  "$WORKER_IMAGE" --verbose build --progress verbose \
  --cache /scratch/cache/osbuild --rpmmd-cache /scratch/cache/rpmmd \
  --bootc-ref "$SOURCE_IMAGE" --bootc-default-fs ext4 --output-dir /scratch/attempt raw
stage=verifying; log
python3 /usr/local/lib/bootc/verify-disk.py write /scratch/attempt "$RUN_ID" "$SOURCE_IMAGE"
# Recheck output remains a fresh whole disk before the write.
[[ $(python3 /usr/local/lib/bootc/disk-guard.py "$OUTPUT_SERIAL" 21474836480) == "$output" ]]
python3 - "$output" <<'PY'
import hashlib, json, os, subprocess, sys
from pathlib import Path
result = json.loads(Path('/scratch/attempt/verification.json').read_text())
artifact = result['artifact']
size = artifact['bytes']
output = sys.argv[1]
if size > int(subprocess.check_output(['blockdev', '--getsize64', output])):
    raise ValueError('artifact exceeds output disk')
source = Path('/scratch/attempt') / artifact['file']
if os.environ.get('TEST_FAULT_AFTER_PARTIAL_COPY') == '1':
    # Explicit test-only interruption point; fresh claims only. Never resume copy.
    partial = 64 * 1024 * 1024
    if size <= partial:
        raise ValueError('fault test requires artifact larger than partial copy')
    subprocess.run(['dd', f'if={source}', f'of={output}', 'bs=4M', 'count=16', 'conv=fsync', 'status=progress'], check=True)
    os.sync()
    with open(output, 'rb', buffering=0) as partial_disk:
        prefix = partial_disk.read(partial)
    if len(prefix) != partial:
        raise ValueError('short partial output readback')
    prefix_hash = hashlib.sha256(prefix).hexdigest()
    with source.open('rb') as original:
        if hashlib.sha256(original.read(partial)).hexdigest() != prefix_hash:
            raise ValueError('partial output readback mismatch')
    print('BOOTC_VM_FAULT_READY ' + json.dumps(dict(schemaVersion=1,
        runId=os.environ['RUN_ID'], source=os.environ['SOURCE_IMAGE'], worker=os.environ['WORKER_IMAGE'],
        outputSerial=os.environ['OUTPUT_SERIAL'], writtenBytes=partial, artifactBytes=size,
        sha256=artifact['sha256'], prefixSha256=prefix_hash)), flush=True)
    # Guest timeout/service bound remains active if the host never halts us.
    import time
    while True:
        time.sleep(30)
subprocess.run(['dd', f'if={source}', f'of={output}', 'bs=4M', 'conv=fsync', 'status=progress'], check=True)
h = hashlib.sha256()
remaining = size
with open(output, 'rb', buffering=0) as stream:
    while remaining:
        chunk = stream.read(min(4*1024*1024, remaining))
        if not chunk:
            raise ValueError('short output readback')
        h.update(chunk)
        remaining -= len(chunk)
if h.hexdigest() != artifact['sha256']:
    raise ValueError('output readback checksum mismatch')
os.sync()
Path('/run/bootc-success.json').write_text(json.dumps({'bytes': size, 'sha256': h.hexdigest()}))
PY
stage=complete; log
