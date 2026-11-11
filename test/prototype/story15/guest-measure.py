#!/usr/bin/python3
"""Disposable measured conversion; valid manifest sizing precedes execution."""
import hashlib
import json
import os
from pathlib import Path
import subprocess
import threading
import time

import convert

started = time.monotonic()
stop = threading.Event()
metrics = dict(samples=0, sampleIntervalSeconds=1, scratchUsedPeakBytes=0, memoryUsedPeakBytes=0)
original_run = convert.run


def cpu():
    fields = [int(x) for x in Path('/proc/stat').read_text().splitlines()[0].split()[1:9]]
    return sum(fields), fields[3] + fields[4]


cpu_start = None


def sample():
    while not stop.is_set():
        memory = {line.split(':')[0]: int(line.split()[1])*1024 for line in Path('/proc/meminfo').read_text().splitlines() if line.startswith(('MemTotal:', 'MemAvailable:'))}
        metrics['memoryUsedPeakBytes'] = max(metrics['memoryUsedPeakBytes'], memory['MemTotal'] - memory['MemAvailable'])
        if os.path.ismount('/var/lib/bootc-scratch'):
            space = os.statvfs('/var/lib/bootc-scratch')
            metrics['scratchUsedPeakBytes'] = max(metrics['scratchUsedPeakBytes'], (space.f_blocks-space.f_bfree)*space.f_frsize)
            metrics['scratchFilesystemBytes'] = space.f_blocks*space.f_frsize
        metrics['samples'] += 1
        stop.wait(1)


def run(*args, **kwargs):
    if args[:2] != ('podman', 'run'):
        return original_run(*args, **kwargs)
    plan = list(args)
    plan[plan.index('build')] = 'manifest'
    for flag in ('--output-dir', '--cache'):
        index=plan.index(flag); del plan[index:index+2]
    result = subprocess.run(plan, stdin=subprocess.DEVNULL, capture_output=True, timeout=1800)
    if result.returncode:
        raise ValueError('manifest rejected')
    manifest = json.loads(result.stdout)
    shapes = [stage.get('options', {}) for pipeline in manifest.get('pipelines', []) for stage in pipeline.get('stages', []) if stage.get('type') == 'org.osbuild.truncate']
    # The pinned stage schema uses a filename and decimal string size.
    if manifest.get('version') != '2' or len(shapes) != 1:
        raise ValueError('unsupported geometry')
    geometry = shapes[0]
    filename, size = geometry.get('filename'), geometry.get('size')
    if set(geometry) != {'filename', 'size'} or not isinstance(filename, str) or '/' in filename or not filename.endswith('.raw') or not isinstance(size, str) or not size.isascii() or not size.isdecimal() or size.startswith('0'):
        raise ValueError('unavailable sizing')
    size = int(size)
    with open('/dev/console','w') as console:
        console.write('STORY15_GEOMETRY '+json.dumps({'filename':filename,'plannedBytes':size})+'\n')
    if size != convert.CFG['artifactBytes'] or size > convert.CFG['outputBytes']:
        raise ValueError('output capacity or changed geometry')
    metrics['plannedBytes'] = size
    metrics['manifestSHA256'] = hashlib.sha256(result.stdout).hexdigest()
    # Only now execute the original pinned build with identical customization.
    return original_run(*args, **kwargs)


def main():
    global cpu_start
    cpu_start = cpu()
    thread = threading.Thread(target=sample, daemon=True)
    thread.start()
    code=1
    try:
        convert.run=run
        convert.main()
        metrics.update(json.loads(Path('/run/bootc-artifact.json').read_text()))
        if metrics['samples'] < 1 or metrics.get('scratchFilesystemBytes', 0) <= 0:
            raise ValueError('missing resource measurements')
        code=0
    except Exception:
        pass
    finally:
        stop.set();thread.join(timeout=2)
        total,idle=cpu();denominator=total-cpu_start[0]
        metrics.update(exit=code, elapsedSeconds=round(time.monotonic()-started,3), guestCPUBusyFraction=round(1-(idle-cpu_start[1])/denominator,6) if denominator else 0)
        with open('/dev/console','w') as console:
            console.write('STORY15_MEASURE '+json.dumps(metrics,separators=(',',':'))+'\n')
        subprocess.run(['systemctl','poweroff'])


if __name__ == "__main__":
    main()
