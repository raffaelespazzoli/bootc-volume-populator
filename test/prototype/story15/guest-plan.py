#!/usr/bin/python3
"""Probe pinned manifest planning only; emits bounded geometry, never credentials."""
import json
import subprocess
import time
from pathlib import Path

import convert


class Planned(Exception):
    pass


def report(value):
    with open('/dev/console', 'w') as console:
        console.write('STORY15_PLAN ' + json.dumps(value, separators=(',', ':')) + '\n')


original_run = convert.run
started = time.monotonic()


def run(*args, **kwargs):
    if args[:2] != ('podman', 'run'):
        return original_run(*args, **kwargs)
    args = list(args)
    index = args.index('build')
    args[index] = 'manifest'
    # Output location is an execution concern, not a build customization.
    for flag in ('--output-dir', '--cache'):
        index = args.index(flag)
        del args[index:index + 2]
    result = subprocess.run(args, stdin=subprocess.DEVNULL, capture_output=True, timeout=1800)
    if result.returncode:
        help_result = subprocess.run(args[:args.index('manifest')+1] + ['--help'], stdin=subprocess.DEVNULL, capture_output=True, timeout=30)
        known_flags = ['--cache', '--rpmmd-cache', '--bootc-ref', '--bootc-default-fs', '--output-dir']
        help_text = help_result.stdout.decode(errors='replace')
        error_text = result.stderr.decode(errors='replace')
        unknown = [flag for flag in known_flags if 'unknown flag: '+flag in error_text]
        report({'stage': 'manifest', 'exit': result.returncode, 'helpExit': help_result.returncode,
                'supportedFlags': [flag for flag in known_flags if flag in help_text], 'unknownFlags': unknown})
        raise Planned()
    manifest = json.loads(result.stdout)
    # Only geometry metadata leaves the guest; never the manifest's sources.
    shapes = []
    for pipeline in manifest.get('pipelines', []):
        for stage in pipeline.get('stages', []):
            if stage.get('type') == 'org.osbuild.truncate':
                shapes.append({'pipeline': pipeline.get('name'), 'filename': stage.get('options', {}).get('filename'), 'size': stage.get('options', {}).get('size')})
    report({'stage': 'manifest', 'exit': 0, 'version': manifest.get('version'), 'truncate': shapes,
            'elapsedSeconds': round(time.monotonic() - started, 3)})
    raise Planned()


try:
    convert.run = run
    convert.main()
except Planned:
    pass
except Exception:
    report({'stage': 'probe', 'exit': 1})
finally:
    subprocess.run(['systemctl', 'poweroff'])
