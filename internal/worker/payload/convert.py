#!/usr/bin/python3
"""One bounded conversion inside the isolated guest; no credential diagnostics."""
import hashlib
import json
import os
from pathlib import Path
import subprocess
import struct
import zlib
import sys
import time

from verify_disk import verify_gpt
from sizing import check_build
from measure import Measurement

CFG = {}
MEASUREMENT = None


def run(*args, **kwargs):
    if CFG.get('storageVersion') in (1, 2) and args[:2] == ('podman', 'run'):
        try:
            stage('planning')
            check_build(args, CFG)
        except OverflowError:
            failure_category('InsufficientCapacity')
            stage('capacity-rejected')
            raise
        except Exception:
            failure_category('UnsupportedConfiguration')
            raise
        stage('build-started')
    return subprocess.run(args, check=True, stdin=subprocess.DEVNULL,
                          stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, **kwargs)


def failure_category(category):
    if category not in {'UnsupportedConfiguration', 'InsufficientCapacity'}:
        raise ValueError('bounded failure category')
    try:
        Path('/run/bootc-failure.json').write_text(json.dumps({'category': category}))
    except OSError:
        pass


def stage(name):
    if name not in {"planning", "capacity-rejected", "build-started", "devices", "scratch-layout", "scratch-filesystem", "credentials", "source-pull", "builder-pull", "build", "artifact-verify", "output-write"}:
        raise ValueError("unknown diagnostic stage")
    # Internal bounded stage handoff to the supervisor; no logs or subprocess
    # output participate in result classification. A missing file is conservative.
    outcome_stage = 'pulling' if name in {'source-pull', 'builder-pull'} else 'verifying' if name in {'artifact-verify', 'output-write'} else 'converting'
    try:
        Path('/run/bootc-stage.json').write_text(json.dumps(outcome_stage))
    except OSError:
        pass
    try:
        with open("/dev/console", "w") as console:
            console.write("bootc-converter stage=" + name + "\n")
    except OSError:
        pass


def validate_scratch_header(header, size=42949672960):
    if len(header) != 512 or header[:8] != b'EFI PART':
        raise ValueError('scratch GPT header')
    length, crc = struct.unpack_from('<II', header, 12)
    table_lba, entries, entry_size = struct.unpack_from('<QII', header, 72)
    if length != 92 or (table_lba, entries, entry_size) != (2, 128, 128) or table_lba*512+entries*entry_size > 65536 or struct.unpack_from('<Q', header, 32)[0] != size//512-1:
        raise ValueError('scratch GPT metadata overlaps result slot')
    checked = bytearray(header[:length]); checked[16:20] = bytes(4)
    if zlib.crc32(checked) != crc:
        raise ValueError('scratch GPT checksum')

def main():
    global CFG, MEASUREMENT
    CFG = json.loads(Path('/etc/bootc/config.json').read_text())
    if CFG.get('storageVersion') in (1, 2):
        try:
            MEASUREMENT = Measurement()
        except Exception:
            pass  # diagnostics never establish or prevent completion
    stage('devices')
    run('udevadm', 'settle', '--timeout=30')
    def guard(serial, size):
        return subprocess.check_output(['/usr/bin/python3', '/var/lib/bootc-worker/disk_guard.py', serial, str(size)] + (['minimum'] if CFG.get('storageVersion') == 2 else []), stderr=subprocess.DEVNULL).decode().strip()
    scratch = guard(CFG['scratchSerial'], CFG.get('scratchBytes', 42949672960))
    output = guard(CFG['outputSerial'], CFG.get('outputBytes', 21474836480))
    if CFG.get('storageVersion') == 2:
        for name, device in (('scratchBytes', scratch), ('outputBytes', output)):
            value = subprocess.check_output(['blockdev', '--getsize64', device], stderr=subprocess.DEVNULL).strip()
            if not value.isdigit() or len(value) > 19 or not 0 < int(value) <= 9223372036854775807 or int(value) % 512:
                raise ValueError('device capacity')
            CFG[name] = int(value)
    if scratch == output:
        raise ValueError('disk identity')
    # Fixed 128-entry GPT: headers/tables occupy sectors 0..33 and final 33.
    # The result slot at byte 65536 is below the filesystem start at 1MiB.
    stage('scratch-layout')
    subprocess.run(['sfdisk', '--label', 'gpt', scratch], input=b'label: gpt\nfirst-lba: 2048\n\nstart=2048, type=linux\n', check=True, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    run('udevadm', 'settle', '--timeout=30')
    layout = json.loads(subprocess.check_output(['sfdisk', '--json', scratch], stderr=subprocess.DEVNULL))['partitiontable']
    if layout.get('label') != 'gpt' or layout.get('sectorsize') != 512 or len(layout['partitions']) != 1 or layout['partitions'][0]['start'] != 2048:
        raise ValueError('scratch partition geometry')
    with open(scratch, 'rb', buffering=0) as f:
        f.seek(512); header = f.read(512)
    validate_scratch_header(header, CFG.get('scratchBytes', 42949672960))
    part = layout['partitions'][0]['node']
    if part != scratch + '1':
        raise ValueError('scratch partition identity')
    # Publish validated result-device address in tmpfs only after disk guards.
    Path('/run/bootc-scratch-device').write_text(scratch)
    with open(scratch, 'r+b', buffering=0) as f:
        f.seek(65536); f.write(bytes(4096)); os.fsync(f.fileno())
    stage('scratch-filesystem')
    if CFG.get('storageVersion') == 2:
        try:
            run('mkfs.xfs', '-N', part)
        except subprocess.CalledProcessError:
            failure_category('UnsupportedConfiguration')
            raise
    run('mkfs.xfs', part)
    Path('/var/lib/bootc-scratch').mkdir(exist_ok=True)
    run('mount', part, '/var/lib/bootc-scratch')
    for name in ('storage', 'run', 'cache', 'attempt', 'tmp'):
        Path('/var/lib/bootc-scratch', name).mkdir()
    stage('credentials')
    Path('/run/bootc-auth').mkdir(mode=0o700)
    auth = Path('/run/bootc-auth/auth.json')
    Path('/run/bootc-selected').mkdir(mode=0o700)
    if CFG['credentialMode'] == 'anonymous':
        auth.write_text('{"auths":{}}')
    else:
        run('mount', '-t', 'virtiofs', '-o', 'ro', 'credentials', '/run/bootc-selected')
        key = '.dockercfg' if CFG['credentialType'] == 'kubernetes.io/dockercfg' else '.dockerconfigjson'
        selected = Path('/run/bootc-selected', key)
        if key == '.dockercfg':
            auth.write_text(json.dumps({'auths': json.loads(selected.read_text())}))
        else:
            # Keep the selected mutable default mounted directly; do not copy it
            # onto disk. A symlink reads the mounted file for each consumer.
            auth.symlink_to(selected)
    Path('/var/lib/bootc-scratch/storage.conf').write_text('[storage]\ndriver="overlay"\nrunroot="/var/lib/bootc-scratch/run/storage"\ngraphroot="/var/lib/bootc-scratch/storage"\n')
    os.environ.update(CONTAINERS_STORAGE_CONF='/var/lib/bootc-scratch/storage.conf', TMPDIR='/var/lib/bootc-scratch/tmp')
    stage('source-pull')
    run('podman', '--log-level=error', 'pull', '--authfile', str(auth), CFG['sourceDigest'])
    stage('builder-pull')
    run('podman', '--log-level=error', 'pull', '--authfile', str(auth), CFG['builderImage'])
    stage('build')
    run('podman', 'run', '--rm', '--privileged', '--security-opt', 'label=disable', '--user', '0',
        '--entrypoint', '/usr/bin/image-builder',
        '--env', 'CONTAINERS_STORAGE_CONF=/var/lib/bootc-scratch/storage.conf',
        '--env', 'CONTAINERS_GRAPHROOT=/var/lib/bootc-scratch/storage', '--env', 'CONTAINERS_RUNROOT=/var/lib/bootc-scratch/run/storage',
        '--env', 'CONTAINERS_CONF=/usr/share/containers/containers.conf', '--env', 'TMPDIR=/var/lib/bootc-scratch/tmp',
        '--env', 'REGISTRY_AUTH_FILE=/run/bootc-auth/auth.json',
        '--volume', '/var/lib/bootc-scratch:/var/lib/bootc-scratch', '--volume', '/dev:/dev',
        '--volume', '/run/bootc-auth:/run/bootc-auth:ro', '--volume', '/run/bootc-selected:/run/bootc-selected:ro',
        CFG['builderImage'], 'build', '--cache', '/var/lib/bootc-scratch/cache/osbuild', '--rpmmd-cache', '/var/lib/bootc-scratch/cache/rpmmd',
        '--bootc-ref', CFG['sourceDigest'], '--bootc-default-fs', 'ext4', '--output-dir', '/var/lib/bootc-scratch/attempt', 'raw')
    stage('artifact-verify')
    files = list(Path('/var/lib/bootc-scratch/attempt').glob('*.raw'))
    if len(files) != 1 or files[0].is_symlink() or files[0].stat().st_size != CFG['artifactBytes']:
        raise ValueError('artifact shape')
    with files[0].open('rb') as f:
        verify_gpt(f, CFG['artifactBytes'])
    with files[0].open("rb") as f:
        source_hash = hashlib.file_digest(f, "sha256").hexdigest()
    if guard(CFG['outputSerial'], CFG.get('outputBytes', 21474836480)) != output:
        raise ValueError('output changed')
    if CFG.get('storageVersion') == 2 and int(subprocess.check_output(['blockdev', '--getsize64', output], stderr=subprocess.DEVNULL)) != CFG['outputBytes']:
        raise ValueError('output capacity changed')
    stage('output-write')
    run('dd', 'if='+str(files[0]), 'of='+output, 'bs=4M', 'conv=fsync', 'status=none')
    h = hashlib.sha256()
    with open(output, 'rb', buffering=0) as f:
        remaining = CFG['artifactBytes']
        while remaining:
            chunk = f.read(min(4194304, remaining))
            if not chunk: raise ValueError('short output')
            h.update(chunk); remaining -= len(chunk)
    if h.hexdigest() != source_hash:
        raise ValueError("output readback")
    os.sync()
    Path('/run/bootc-artifact.json').write_text(json.dumps({'bytes': CFG['artifactBytes'], 'sha256': h.hexdigest()}))


if __name__ == '__main__':
    try:
        main()
    except OSError as error:
        if error.errno == 28:
            failure_category('InsufficientCapacity')
        raise SystemExit(1)
    except Exception:
        # No exception text, command output, credential or registry error escapes.
        raise SystemExit(1)
    finally:
        if MEASUREMENT is not None:
            MEASUREMENT.finish()
