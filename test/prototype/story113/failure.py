#!/usr/bin/env python3
"""Assert an actual packaged-runtime failure after exact writer cessation."""
import argparse
import json
from pathlib import Path
import subprocess
import time

from observe import get, NS


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--evidence', type=Path, required=True)
    parser.add_argument('--interrupt-stage', choices=['source-pull', 'builder-pull', 'build-started', 'artifact-verify', 'output-write', 'output-readback'])
    parser.add_argument('--interrupt-process',choices=['launcher','helper'],default='launcher')
    parser.add_argument('--category', help='Require a valid failed result with this category')
    args = parser.parse_args()
    run = json.loads((args.evidence/'run.json').read_text())
    if not run['config'].get('runtimeSHA256'):
        raise ValueError('packaged Go run required')
    interrupted = False
    deadline = time.monotonic()+7800
    while time.monotonic() < deadline:
        pod = get('pod', run['name'])
        if pod['metadata']['uid'] != run['uid']:
            raise ValueError('replaced writer')
        if pod['status'].get('phase') in ('Succeeded', 'Failed'):
            break
        if args.interrupt_stage and not interrupted and pod['status'].get('phase') == 'Running':
            result = subprocess.run(['kubectl', '--context', 'etl7', '-n', NS, 'logs', run['name'], '--limit-bytes=16384'], capture_output=True, timeout=30)
            if result.returncode == 0 and ('bootc-appliance stage='+args.interrupt_stage).encode() in result.stdout.splitlines():
                # Signal only this isolated probe's launcher. It must reap QEMU
                # and the credential helper before Kubernetes reports termination.
                command = ['kubectl', '--context', 'etl7', '-n', NS, 'exec', run['name'], '--']
                if args.interrupt_process=='helper':
                    code="import os,signal\nfrom pathlib import Path\nids=[]\nfor p in Path('/proc').iterdir():\n if not p.name.isdigit(): continue\n try: name=(p/'comm').read_text().strip()\n except FileNotFoundError: continue\n if name=='virtiofsd': ids.append(int(p.name))\nassert len(ids)==1\nos.kill(ids[0],signal.SIGTERM)"
                    command+=['/usr/bin/python3','-c',code]
                else:
                    command+=['/bin/sh','-c','kill -TERM 1']
                result = subprocess.run(command, capture_output=True, timeout=30)
                (args.evidence/'interrupt.json').write_text(json.dumps(dict(command=command, exit=result.returncode, writerUID=run['uid'], stage=args.interrupt_stage, process=args.interrupt_process), indent=2))
                if result.returncode or get('pod', run['name'])['metadata']['uid'] != run['uid']:
                    raise ValueError('interruption failed or writer replaced')
                interrupted = True
        time.sleep(1 if args.interrupt_stage else 5)
    else:
        raise TimeoutError('writer cessation deadline; retain resources')
    if args.interrupt_stage and not interrupted:
        raise ValueError('writer stopped before requested interruption')
    subprocess.run(['python3', str(Path(__file__).with_name('observe.py')), '--evidence', str(args.evidence), '--verify'], check=True, timeout=90)
    created = json.loads((args.evidence/'verifier-created.json').read_text())
    deadline = time.monotonic()+1000
    while time.monotonic() < deadline:
        reader = get('pod', created['metadata']['name'])
        if reader['metadata']['uid'] != created['metadata']['uid']:
            raise ValueError('replaced verifier')
        if reader['status'].get('phase') in ('Succeeded', 'Failed'):
            (args.evidence/'verifier-observed.json').write_text(json.dumps(reader, indent=2))
            statuses = reader['status'].get('containerStatuses', [])
            if len(statuses) != 1:
                raise ValueError('verifier did not run')
            terminal = statuses[0].get('state', {}).get('terminated', {})
            if terminal.get('exitCode', 0) == 0 or reader['status']['phase'] != 'Failed':
                raise ValueError('failed conversion unexpectedly authorized success')
            message = terminal.get('message', '')
            if len(message.encode()) > 2048:
                raise ValueError('unbounded result')
            result = json.loads(message) if message else None
            if result:
                expected = run['config']
                if result.get('outcome') != 'failed' or result.get('schemaVersion') != 4 or result.get('workerUid') != run['uid'] or any(result.get(key) != expected[key] for key in ('invocationId', 'requestUid', 'attemptSequence', 'sourceDigest', 'runtimeSHA256')):
                    raise ValueError('failure identity mismatch')
            if args.category and (not result or result.get('category') != args.category):
                raise ValueError('unexpected failure category')
            (args.evidence/'failure-result.json').write_text(json.dumps(dict(passed=True, writerUID=run['uid'], verifierUID=created['metadata']['uid'], interrupted=interrupted, result=result, noSuccessfulReadback=True), indent=2))
            print('Actual packaged-runtime failure rejected by independent verifier', flush=True)
            return
        time.sleep(5)
    raise TimeoutError('failure verifier deadline; retain resources')


if __name__ == '__main__':
    main()
