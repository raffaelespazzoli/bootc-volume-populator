#!/usr/bin/env python3
"""Publish only checksum-matching reusable worker OS bytes, without a builder daemon."""
import gzip
import hashlib
import json
import os
from pathlib import Path
import re
import signal
import stat
import subprocess
import tarfile

REPOSITORY = 'quay.io/raffaelespazzoli/bootc-volume-upload-worker'
BUILDER = REPOSITORY+'@sha256:96ee2625a5283c739e1e7d3d5395c1c8de1d548ae10d146bdd39e06b52ee457c'


class HashWriter:
    def __init__(self, destination):
        self.destination, self.digest = destination, hashlib.sha256()

    def write(self, data):
        count = self.destination.write(data)
        if count != len(data):
            raise ValueError('short layer write')
        self.digest.update(data)
        return count


class HashReader:
    def __init__(self, source):
        self.source, self.digest, self.count = source, hashlib.sha256(), 0

    def read(self, size):
        data = self.source.read(size)
        self.digest.update(data)
        self.count += len(data)
        return data


def command(argv, seconds):
    child = subprocess.Popen(argv, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, start_new_session=True)
    try:
        code = child.wait(timeout=seconds)
    except subprocess.TimeoutExpired:
        os.killpg(child.pid, signal.SIGKILL)
        child.wait(timeout=30)
        raise ValueError('publication deadline')
    if code:
        raise ValueError('publication failed')


def pack():
    raw = Path('/config/request.json').read_bytes()
    if len(raw) > 8192:
        raise ValueError('configuration bound')
    cfg = json.loads(raw)
    if set(cfg) != {'source', 'builder', 'expectedBytes', 'expectedSHA256', 'destination', 'runId'} or not re.fullmatch(re.escape(REPOSITORY)+r'@sha256:[a-f0-9]{64}', cfg['source']) or cfg['builder'] != BUILDER or not re.fullmatch(re.escape(REPOSITORY)+r':story113-[a-f0-9]{8}-cluster-disk', cfg['destination']) or type(cfg['expectedBytes']) is not int or not 1048576 <= cfg['expectedBytes'] <= 21474836480 or cfg['expectedBytes'] % 512 or not re.fullmatch(r'[a-f0-9]{64}', cfg['expectedSHA256']) or not re.fullmatch(r'[a-f0-9-]{36}', cfg['runId']):
        raise ValueError('unsupported reusable appliance configuration')
    fd = os.open('/dev/output', os.O_RDONLY|os.O_NOFOLLOW|os.O_NONBLOCK)
    if not stat.S_ISBLK(os.fstat(fd).st_mode) or os.lseek(fd, 0, os.SEEK_END) < cfg['expectedBytes']:
        raise ValueError('invalid readonly OS device')
    os.lseek(fd, 0, os.SEEK_SET)
    work = Path('/work/oci')
    blobs = work/'blobs/sha256'
    blobs.mkdir(parents=True)
    layer = Path('/work/layer.tar.gz')
    print('appliance-package stage=hash-and-layer', flush=True)
    with os.fdopen(fd, 'rb', buffering=0) as source, layer.open('xb') as compressed:
        reader = HashReader(source)
        with gzip.GzipFile(fileobj=compressed, mode='wb', filename='', mtime=0, compresslevel=1) as gzip_stream:
            hashed_tar = HashWriter(gzip_stream)
            with tarfile.open(fileobj=hashed_tar, mode='w|', format=tarfile.PAX_FORMAT) as archive:
                directory = tarfile.TarInfo('disk')
                directory.type, directory.mode, directory.uid, directory.gid, directory.mtime = tarfile.DIRTYPE, 0o755, 107, 107, 0
                archive.addfile(directory)
                disk = tarfile.TarInfo('disk/disk.img')
                disk.size, disk.mode, disk.uid, disk.gid, disk.mtime = cfg['expectedBytes'], 0o440, 107, 107, 0
                archive.addfile(disk, reader)
        compressed.flush()
        os.fsync(compressed.fileno())
    if reader.count != cfg['expectedBytes'] or reader.digest.hexdigest() != cfg['expectedSHA256']:
        raise ValueError('OS checksum mismatch; publication prohibited')
    with layer.open('rb') as stream:
        layer_digest = hashlib.file_digest(stream, 'sha256').hexdigest()
    layer_size = layer.stat().st_size
    layer.rename(blobs/layer_digest)

    def blob(value):
        data = json.dumps(value, sort_keys=True, separators=(',', ':')).encode()
        digest = hashlib.sha256(data).hexdigest()
        (blobs/digest).write_bytes(data)
        return digest, len(data)

    config_digest, config_size = blob(dict(architecture='amd64', os='linux', config=dict(Labels={'org.opencontainers.image.title': 'Bootc Volume Populator Fedora worker containerDisk', 'bootc-volume-populator.redhat-cop.com/os-source': cfg['source'], 'bootc-volume-populator.redhat-cop.com/disk-sha256': cfg['expectedSHA256']}), rootfs=dict(type='layers', diff_ids=['sha256:'+hashed_tar.digest.hexdigest()])))
    media = 'application/vnd.oci.image.manifest.v1+json'
    manifest_digest, manifest_size = blob(dict(schemaVersion=2, mediaType=media, config=dict(mediaType='application/vnd.oci.image.config.v1+json', digest='sha256:'+config_digest, size=config_size), layers=[dict(mediaType='application/vnd.oci.image.layer.v1.tar+gzip', digest='sha256:'+layer_digest, size=layer_size)]))
    (work/'oci-layout').write_text('{"imageLayoutVersion":"1.0.0"}')
    (work/'index.json').write_text(json.dumps(dict(schemaVersion=2, manifests=[dict(mediaType=media, digest='sha256:'+manifest_digest, size=manifest_size, annotations={'org.opencontainers.image.ref.name': 'disk'})])))
    print('appliance-package stage=publish-verified-os', flush=True)
    command(['skopeo', 'copy', '--preserve-digests', '--authfile', '/credentials/auth.json', 'oci:'+str(work)+':disk', 'docker://'+cfg['destination']], 1800)
    result = dict(schemaVersion=1, runId=cfg['runId'], source=cfg['source'], builder=cfg['builder'], bytes=reader.count, sha256=reader.digest.hexdigest(), image=REPOSITORY+'@sha256:'+manifest_digest, manifestSHA256=manifest_digest, layerSHA256=layer_digest, configSHA256=config_digest)
    wire = json.dumps(result, sort_keys=True)
    if len(wire.encode()) > 2048:
        raise ValueError('result bound')
    Path('/dev/termination-log').write_text(wire)
    print('appliance-package stage=published', flush=True)


if __name__ == '__main__':
    try:
        pack()
    except Exception:
        # Never include subprocess diagnostics, configuration or credential data.
        print('appliance-package failed', flush=True)
        raise SystemExit(1)
