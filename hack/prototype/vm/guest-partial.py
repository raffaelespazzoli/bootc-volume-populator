#!/usr/bin/env python3
"""Read-only negative diagnostic for an explicitly interrupted partial copy."""
import hashlib
import importlib.util
import json
import os
from pathlib import Path
import stat
import subprocess

spec = importlib.util.spec_from_file_location('guest_verify', Path(__file__).with_name('guest-verify.py'))
verifier = importlib.util.module_from_spec(spec)
spec.loader.exec_module(verifier)


def diagnose(stream, expected):
    verifier.validate_expected(expected)
    if expected.get('writtenBytes') != 64 * 1024 * 1024 or expected['bytes'] <= expected['writtenBytes']:
        raise ValueError('invalid partial-copy bounds')
    stream.seek(0)
    digest, remaining = hashlib.sha256(), expected['writtenBytes']
    while remaining:
        chunk = stream.read(min(4*1024*1024, remaining))
        if not chunk:
            raise ValueError('short prefix read')
        digest.update(chunk); remaining -= len(chunk)
    if digest.hexdigest() != expected['prefixSha256']:
        raise ValueError('persisted prefix checksum mismatch')
    stream.seek(0)
    try:
        verifier.verify_stream(stream, expected)
    except ValueError as error:
        return dict(prefixSha256=digest.hexdigest(), fullOutputAccepted=False, rejection=str(error))
    raise ValueError('unexpected complete output: negative diagnostic must reject it')


def main():
    expected = json.loads(Path('/etc/bootc-verify.json').read_text())
    result = {k: expected[k] for k in ('verificationId', 'runId', 'source', 'outputPVCUid', 'writtenBytes', 'bytes', 'sha256')}
    result.update(schemaVersion=1, exitCode=1, fullOutputAccepted=None)
    try:
        subprocess.run(['udevadm', 'settle', '--timeout=30'], check=True)
        inventory = json.loads(subprocess.check_output(['lsblk', '--json', '--bytes', '--paths', '--output', 'PATH,TYPE,SIZE,SERIAL,RO,MOUNTPOINTS']))
        path = verifier.select_disk(inventory, expected['serial'], expected['bytes'])
        if subprocess.check_output(['blockdev', '--getro', path]).strip() != b'1':
            raise ValueError('block device is writable')
        fd = os.open(path, os.O_RDONLY | os.O_NOFOLLOW)
        with os.fdopen(fd, 'rb', buffering=0) as stream:
            if not stat.S_ISBLK(os.fstat(stream.fileno()).st_mode):
                raise ValueError('expected block device')
            result.update(diagnose(stream, expected))
        result['exitCode'] = 0
    except Exception as error:
        print('BOOTC_VM_PARTIAL_ERROR ' + str(error), flush=True)
    print('BOOTC_VM_PARTIAL_RESULT ' + json.dumps(result), flush=True)
    return result['exitCode']


if __name__ == '__main__':
    raise SystemExit(main())
