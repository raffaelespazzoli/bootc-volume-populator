#!/usr/bin/python3
"""Actual subprocess exit plus bounded persistent result; always power off."""
import json
import os
import re
from pathlib import Path
import signal
import struct
import subprocess


def failure_stage(path='/run/bootc-stage.json'):
    """Decode only our bounded stage value; arbitrary text never reaches output."""
    try:
        with open(path, 'rb') as stream:
            raw = stream.read(33)
        if len(raw) <= 32:
            value = json.loads(raw)
            if isinstance(value, str) and value in {'pulling', 'converting', 'verifying'}:
                return value
    except (OSError, ValueError):
        pass
    return 'converting'


def main():
    cfg = json.loads(Path('/etc/bootc/config.json').read_text())
    result = {k: cfg[k] for k in ('invocationId', 'requestUid', 'attemptSequence', 'sourceDigest', 'payloadSHA256')}
    result.update(schemaVersion=2, converterExitCode=255, outcome='failed', stage='converting', category='ConversionFailed', bytes=0, sha256='')
    if cfg.get('storageVersion') == 2:
        result.update(schemaVersion=3, plannedBytes=0, outputBytes=0)
    child = subprocess.Popen(['/usr/bin/python3', '/var/lib/bootc-worker/convert.py'], start_new_session=True,
                             stdin=subprocess.DEVNULL, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    try:
        code = child.wait(timeout=cfg['deadlineSeconds'])
    except subprocess.TimeoutExpired:
        os.killpg(child.pid, signal.SIGKILL)
        code = child.wait()
    result['converterExitCode'] = code if code >= 0 else 128 - code
    if code != 0:
        result['stage'] = failure_stage()
    if code == 0:
        with open('/run/bootc-artifact.json', 'rb') as stream:
            raw_artifact = stream.read(513)
        if len(raw_artifact) > 512: raise ValueError('bounded artifact')
        artifact = json.loads(raw_artifact)
        if cfg.get('storageVersion') == 2:
            with open('/run/bootc-plan.json', 'rb') as stream:
                raw_plan = stream.read(257)
            if len(raw_plan) > 256: raise ValueError('bounded plan')
            plan = json.loads(raw_plan)
            if set(plan) != {'plannedBytes', 'outputBytes'} or any(type(v) is not int or not 0 < v <= 9223372036854775807 or v % 512 for v in plan.values()) or plan['plannedBytes'] < 1048576 or plan['plannedBytes'] > min(cfg['requestedBytes'], plan['outputBytes']):
                raise ValueError('plan geometry')
            cfg['artifactBytes'] = plan['plannedBytes']
            result.update(plan)
        if cfg.get('storageVersion') in (1, 2) and (set(artifact) != {'bytes', 'sha256'} or type(artifact['bytes']) is not int or artifact['bytes'] != cfg['artifactBytes'] or not re.fullmatch('[a-f0-9]{64}', artifact['sha256'])):
            raise ValueError('artifact geometry')
        result.update(artifact, outcome='succeeded', stage='verifying', category='Success')
    if code != 0 and cfg.get('storageVersion') in (1, 2):
        try:
            with open('/run/bootc-failure.json', 'rb') as stream:
                failure = stream.read(257)
            if len(failure) <= 256:
                failure = json.loads(failure)
                if set(failure) == {'category'} and failure['category'] in {'UnsupportedConfiguration', 'InsufficientCapacity'}:
                    result['category'] = failure['category']
                    if cfg.get('storageVersion') == 2 and failure['category'] == 'InsufficientCapacity':
                        with open('/run/bootc-plan.json', 'rb') as stream:
                            raw_plan = stream.read(257)
                        if len(raw_plan) > 256: raise ValueError('bounded plan')
                        plan = json.loads(raw_plan)
                        if set(plan) != {'plannedBytes', 'outputBytes'} or any(type(v) is not int or not 0 < v <= 9223372036854775807 or v % 512 for v in plan.values()) or plan['plannedBytes'] < 1048576 or plan['plannedBytes'] <= min(cfg['requestedBytes'], plan['outputBytes']):
                            raise ValueError('failure plan geometry')
                        result.update(plan)
        except Exception:
            pass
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
