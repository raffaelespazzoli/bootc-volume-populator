#!/usr/bin/env python3
"""Check the pinned QEMU fdset access modes without KVM, credentials or PVCs."""
import argparse
import json
from pathlib import Path
import re
import subprocess


SCRIPT = r'''
import os, subprocess
path='/tmp/fdset-test'
fd=os.open(path,os.O_CREAT|os.O_EXCL|os.O_RDWR|os.O_DIRECT,0o600)
os.ftruncate(fd,1048576)
probe=os.open('/proc/self/fd/'+str(fd),os.O_RDONLY|os.O_DIRECT)
assert os.fstat(fd).st_ino==os.fstat(probe).st_ino
command=['timeout','3','/usr/libexec/qemu-kvm','-machine','none,accel=tcg','-nodefaults','-display','none','-S','-add-fd',f'fd={fd},set=1','-add-fd',f'fd={probe},set=1','-drive','file=/dev/fdset/1,format=raw,if=none,id=disk,cache=none']
result=subprocess.run(command,pass_fds=(fd,probe),capture_output=True,timeout=10)
assert result.returncode==124, 'QEMU did not start with retained direct-I/O descriptors'
print('Pinned QEMU accepted read-only probe and read-write O_DIRECT descriptors')
'''


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--image', required=True)
    parser.add_argument('--evidence', type=Path, required=True)
    args = parser.parse_args()
    if not re.fullmatch(r'quay\.io/raffaelespazzoli/bootc-volume-upload-worker@sha256:[a-f0-9]{64}', args.image):
        raise ValueError('pinned reusable worker image required')
    args.evidence.mkdir(parents=True, exist_ok=False)
    command = ['podman', 'run', '--rm', '--network=none', '--cap-drop=ALL', '--user=65532:65532', '--entrypoint=/usr/bin/python3', args.image, '-c', SCRIPT]
    result = subprocess.run(command, capture_output=True, timeout=600)
    (args.evidence/'commands.json').write_text(json.dumps([dict(command=command, exit=result.returncode)], indent=2))
    (args.evidence/'result.log').write_bytes(result.stdout+result.stderr)
    result.check_returncode()


if __name__ == '__main__':
    main()
