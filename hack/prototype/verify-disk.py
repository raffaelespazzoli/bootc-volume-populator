#!/usr/bin/env python3
"""Conservative artifact integrity probe, never a bootability assertion."""
import hashlib
import json
import os
from pathlib import Path
import stat
import struct
import sys
import zlib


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


def inspect(directory):
    root = Path(directory)
    # The pinned builder's discovered raw path is recorded rather than guessed.
    candidates = list(root.rglob('*.raw'))
    if len(candidates) != 1:
        raise ValueError('expected exactly one raw artifact')
    disk = candidates[0]
    if any(p.is_symlink() for p in [disk, *disk.parents]) or not stat.S_ISREG(disk.stat().st_mode):
        raise ValueError('artifact must be a regular non-symlink file')
    size = disk.stat().st_size
    if size < 1048576 or size % 512:
        raise ValueError('invalid disk size')
    with disk.open('rb') as stream:
        verify_gpt(stream, size)
        stream.seek(0)
        digest = hashlib.file_digest(stream, 'sha256').hexdigest()
    return {'file': str(disk.relative_to(root)), 'bytes': size, 'sha256': digest}


def main():
    mode, directory, run_id, source = sys.argv[1:]
    root = Path(directory)
    result = {'runId': run_id, 'source': source, 'artifact': inspect(root)}
    marker = root / 'verification.json'
    if mode == 'write':
        with marker.open('x') as stream:
            json.dump(result, stream); stream.flush(); os.fsync(stream.fileno())
        # Flush disk data and directory entries before successful process exit.
        os.sync()
    elif mode == 'read':
        if marker.is_symlink() or json.loads(marker.read_text()) != result:
            raise ValueError('persistent output or identity mismatch')
    else:
        raise ValueError('unsupported mode')
    print(json.dumps(result))

if __name__ == '__main__':
    main()
