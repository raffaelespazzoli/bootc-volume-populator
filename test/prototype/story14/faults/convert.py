#!/usr/bin/python3
"""Test-only raw-output faults, substituted into an isolated controller build."""
import hashlib
import json
import os
from pathlib import Path
import struct
import subprocess

CASE = 'PARTIAL'
cfg = json.loads(Path('/etc/bootc/config.json').read_text())

def guard(serial, size):
    return subprocess.check_output(['/usr/bin/python3', '/var/lib/bootc-worker/disk_guard.py', serial, str(size)], stderr=subprocess.DEVNULL).decode().strip()

subprocess.run(['udevadm', 'settle', '--timeout=30'], check=True)
scratch = guard(cfg['scratchSerial'], 42949672960)
output = guard(cfg['outputSerial'], 21474836480)
if scratch == output: raise ValueError('disk identity')
subprocess.run(['sfdisk', '--label', 'gpt', scratch], input=b'label: gpt\nfirst-lba: 2048\n\nstart=2048, type=linux\n', check=True, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
Path('/run/bootc-scratch-device').write_text(scratch)
with open(scratch, 'r+b', buffering=0) as f:
    f.seek(65536); f.write(bytes(4096)); os.fsync(f.fileno())
# No real source conversion is claimed. Only fresh request-owned output is touched.
with open(output, 'r+b', buffering=0) as f:
    f.write(bytes(1048576))
    if CASE == 'CORRUPT':
        mbr = bytearray(512); mbr[446+4] = 0xee
        struct.pack_into('<II', mbr, 446+8, 1, cfg['artifactBytes']//512-1)
        mbr[510:512] = b'\x55\xaa'
        header = bytearray(512); header[:8] = b'EFI PART'
        struct.pack_into('<II', header, 8, 0x10000, 92)
        # Deliberately invalid GPT checksum/geometry on otherwise recognized GPT.
        struct.pack_into('<I', header, 16, 1)
        f.seek(0); f.write(mbr); f.write(header)
    os.fsync(f.fileno())
if CASE in ('EXIT_MISMATCH', 'EXIT_ALIAS'): raise SystemExit(17)
# Compute the actual persisted byte hash: rejection must be structural, not merely hash mismatch.
h = hashlib.sha256()
with open(output, 'rb', buffering=0) as f:
    remaining = cfg['artifactBytes']
    while remaining:
        chunk = f.read(min(4194304, remaining))
        if not chunk: raise ValueError('short fixture output')
        h.update(chunk); remaining -= len(chunk)
Path('/run/bootc-artifact.json').write_text(json.dumps({'bytes': cfg['artifactBytes'], 'sha256': h.hexdigest()}))
