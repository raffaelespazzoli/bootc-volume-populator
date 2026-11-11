#!/usr/bin/env python3
"""Historical standalone 20Gi probe. Production dynamic conversion calls verify_gpt
directly; this standalone entrypoint does not support dynamic output geometry.
Never mounts or writes the output disk.
"""
import hashlib
import json
import os
from pathlib import Path
import re
import stat
import struct
import subprocess
import zlib


def validate_expected(expected):
    size = expected.get('bytes')
    if type(size) is not int or not 1048576 <= size <= 9223372036854775807 or size % 512:
        raise ValueError('invalid expected artifact byte count')
    if not re.fullmatch('[a-f0-9]{64}', expected.get('sha256') or ''):
        raise ValueError('invalid expected hash')


def select_disk(inventory, serial, size):
    matches = []
    def walk(nodes):
        for node in nodes:
            if node.get('serial') == serial:
                matches.append(node)
            walk(node.get('children', []))
    walk(inventory['blockdevices'])
    if len(matches) != 1:
        raise ValueError('missing or ambiguous output disk serial')
    disk = matches[0]
    def mounted(node):
        return any(node.get('mountpoints') or []) or any(mounted(c) for c in node.get('children', []))
    if (disk.get('type') != 'disk' or disk.get('ro') not in (True, 1) or
            int(disk['size']) != 21474836480 or size > int(disk['size']) or mounted(disk) or
            not re.fullmatch('/dev/vd[a-z]+', disk['path'])):
        raise ValueError('output must be an unmounted read-only 20Gi whole guest virtio disk')
    return disk['path']


def verify_protective_mbr(mbr, size):
    """Require one protective entry covering the artifact, not the PVC capacity."""
    if len(mbr) != 512 or mbr[510:512] != b'\x55\xaa':
        raise ValueError('missing protective MBR')
    entries = [mbr[offset:offset + 16] for offset in range(446, 510, 16)]
    populated = [entry for entry in entries if entry != bytes(16)]
    if len(populated) != 1:
        raise ValueError('invalid protective MBR partition table')
    entry = populated[0]
    start, sectors = struct.unpack_from('<II', entry, 8)
    if (entry[0] != 0 or entry[4] != 0xEE or start != 1 or
            sectors != min(size // 512 - 1, 0xFFFFFFFF)):
        raise ValueError('invalid protective MBR entry or coverage')


def verify_gpt(stream, size):
    """Validate both GPT copies with at most 16 MiB per partition-table read.

    The backup belongs at the artifact boundary, which may precede PVC capacity.
    This integrity check does not establish that an operating system can boot.
    """
    stream.seek(0)
    verify_protective_mbr(stream.read(512), size)
    def header(lba):
        stream.seek(lba * 512)
        data = stream.read(512)
        if len(data) != 512 or data[:8] != b'EFI PART':
            raise ValueError('missing GPT header')
        length, crc = struct.unpack_from('<II', data, 12)
        if not 92 <= length <= 512:
            raise ValueError('invalid GPT header length')
        check = bytearray(data[:length]); check[16:20] = bytes(4)
        if zlib.crc32(check) != crc:
            raise ValueError('GPT header checksum mismatch')
        return data
    primary = header(1)
    current, backup, first, last = struct.unpack_from('<QQQQ', primary, 24)
    if current != 1 or backup != size // 512 - 1 or not 1 < first <= last < backup:
        raise ValueError('GPT bounds do not match artifact length')
    secondary = header(backup)
    if (struct.unpack_from('<QQQQ', secondary, 24) != (backup, 1, first, last) or
            secondary[56:72] != primary[56:72] or secondary[8:16] != primary[8:16] or
            secondary[80:92] != primary[80:92]):
        raise ValueError('backup GPT identity or bounds mismatch')
    tables = []
    for hdr, is_backup in ((primary, False), (secondary, True)):
        lba, count, entry_size, crc = struct.unpack_from('<QIII', hdr, 72)
        if not 1 <= count <= 4096 or entry_size < 128 or entry_size % 128 or entry_size > 4096:
            raise ValueError('invalid GPT table shape')
        end = lba * 512 + count * entry_size
        if (not is_backup and not (2 <= lba and end <= first * 512)) or (is_backup and not (last < lba and end <= backup * 512)):
            raise ValueError('GPT table overlaps data or exceeds artifact')
        stream.seek(lba * 512)
        entries = stream.read(count * entry_size)
        if len(entries) != count * entry_size or zlib.crc32(entries) != crc:
            raise ValueError('GPT table checksum mismatch')
        tables.append(entries)
    if tables[0] != tables[1]:
        raise ValueError('primary/backup GPT tables differ')
    count, entry_size = struct.unpack_from('<II', primary, 80)
    partitions = [tables[0][i:i+entry_size] for i in range(0, count*entry_size, entry_size)
                  if tables[0][i:i+16] != bytes(16)]
    if len(partitions) < 2:
        raise ValueError('expected at least two partitions')
    ranges = []
    for part in partitions:
        start, end = struct.unpack_from('<QQ', part, 32)
        if not first <= start <= end <= last:
            raise ValueError('partition outside GPT bounds')
        ranges.append((start, end))
    ranges.sort()
    if any(current[0] <= previous[1] for previous, current in zip(ranges, ranges[1:])):
        raise ValueError('overlapping GPT partitions')


def verify_stream(stream, expected):
    validate_expected(expected)
    size = expected['bytes']
    verify_gpt(stream, size)
    stream.seek(0)
    digest, remaining = hashlib.sha256(), size
    while remaining:
        chunk = stream.read(min(4 * 1024 * 1024, remaining))
        if not chunk:
            raise ValueError('short read')
        digest.update(chunk); remaining -= len(chunk)
    if digest.hexdigest() != expected['sha256']:
        raise ValueError('persisted output SHA256 mismatch')
    return dict(bytes=size, sha256=digest.hexdigest())


def main():
    expected = json.loads(Path('/etc/bootc-verify.json').read_text())
    result = {k: expected[k] for k in ('verificationId', 'runId', 'source', 'outputPVCUid')}
    result.update(schemaVersion=1, exitCode=1, bytes=0, sha256=None)
    try:
        validate_expected(expected)
        subprocess.run(['udevadm', 'settle', '--timeout=30'], check=True)
        inventory = json.loads(subprocess.check_output(['lsblk', '--json', '--bytes', '--paths', '--output', 'PATH,TYPE,SIZE,SERIAL,RO,MOUNTPOINTS']))
        path = select_disk(inventory, expected['serial'], expected['bytes'])
        if subprocess.check_output(['blockdev', '--getro', path]).strip() != b'1':
            raise ValueError('block device is writable')
        # O_RDONLY explicitly prevents writes even if guest admission was incorrect.
        fd = os.open(path, os.O_RDONLY | os.O_NOFOLLOW)
        with os.fdopen(fd, 'rb', buffering=0) as stream:
            if not stat.S_ISBLK(os.fstat(stream.fileno()).st_mode):
                raise ValueError('expected block device')
            result.update(verify_stream(stream, expected))
        result['exitCode'] = 0
    except Exception as error:
        print('BOOTC_VM_VERIFY_ERROR ' + str(error), flush=True)
    print('BOOTC_VM_VERIFY_RESULT ' + json.dumps(result), flush=True)
    return result['exitCode']


if __name__ == '__main__':
    raise SystemExit(main())
