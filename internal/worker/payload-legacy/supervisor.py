#!/usr/bin/python3
"""Actual subprocess exit plus bounded persistent result; always power off."""
import json
import os
from pathlib import Path
import signal
import struct
import subprocess


def main():
    cfg = json.loads(Path('/etc/bootc/config.json').read_text())
    result = {k: cfg[k] for k in ('invocationId', 'requestUid', 'attemptSequence', 'sourceDigest', 'payloadSHA256')}
    result.update(schemaVersion=2, converterExitCode=255, outcome='failed', stage='converting', category='ConversionFailed', bytes=0, sha256='')
    child = subprocess.Popen(['/usr/bin/python3', '/var/lib/bootc-worker/convert.py'], start_new_session=True,
                             stdin=subprocess.DEVNULL, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    try:
        code = child.wait(timeout=cfg['deadlineSeconds'])
    except subprocess.TimeoutExpired:
        os.killpg(child.pid, signal.SIGKILL)
        code = child.wait()
    result['converterExitCode'] = code if code >= 0 else 128 - code
    if code == 0:
        artifact = json.loads(Path('/run/bootc-artifact.json').read_text())
        result.update(artifact, outcome='succeeded', stage='verifying', category='Success')
    raw = json.dumps(result, separators=(',', ':')).encode()
    if len(raw) > 2048:
        raise ValueError('bounded result')
    device = Path('/run/bootc-scratch-device').read_text()
    slot = b'BOOTCRESULTV2\0\0\0' + struct.pack('<I', len(raw)) + raw
    slot += bytes(4096-len(slot))
    with open(device, 'r+b', buffering=0) as f:
        f.seek(65536); f.write(slot); os.fsync(f.fileno())
    os.sync()


if __name__ == '__main__':
    try:
        main()
    except Exception:
        pass  # missing/partial slot is a hard failure for the independent verifier
    finally:
        subprocess.run(['systemctl', 'poweroff'], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
