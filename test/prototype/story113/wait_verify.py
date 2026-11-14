#!/usr/bin/env python3
"""Bounded feasibility runner; terminal writer followed by independent readback."""
import argparse
import json
from pathlib import Path
import subprocess
import time

from observe import get


def main():
    parser=argparse.ArgumentParser()
    parser.add_argument('--evidence',type=Path,required=True)
    parser.add_argument('--reader-suffix',default='read')
    args=parser.parse_args()
    run=json.loads((args.evidence/'run.json').read_text())
    deadline=time.monotonic()+7600
    previous=None
    while time.monotonic()<deadline:
        pod=get('pod',run['name'])
        if pod['metadata']['uid']!=run['uid']:
            raise ValueError('replaced writer')
        phase=pod['status'].get('phase')
        if phase!=previous:
            print('writer',phase,flush=True);previous=phase
        if phase in ('Succeeded','Failed'):
            break
        time.sleep(15)
    else:
        raise TimeoutError('writer deadline; retained for diagnosis')
    observe=['python3',str(Path(__file__).with_name('observe.py')),'--evidence',str(args.evidence)]
    if not (args.evidence/'verifier-created.json').exists():
        observe+=['--verify','--reader-suffix',args.reader_suffix]
    subprocess.run(observe,check=True,timeout=180)
    created=json.loads((args.evidence/'verifier-created.json').read_text())
    deadline=time.monotonic()+1000
    while time.monotonic()<deadline:
        reader=get('pod',created['metadata']['name'])
        if reader['metadata']['uid']!=created['metadata']['uid']:
            raise ValueError('replaced verifier')
        if reader['status'].get('phase') in ('Succeeded','Failed'):
            (args.evidence/'verifier-observed.json').write_text(json.dumps(reader,indent=2))
            statuses=reader['status'].get('containerStatuses',[])
            if len(statuses)!=1:
                raise ValueError('verifier status')
            terminal=statuses[0].get('state',{}).get('terminated',{})
            message=terminal.get('message','')
            if len(message.encode())>2048:
                raise ValueError('oversized result')
            if not message:
                raise ValueError('independent verifier returned no accepted result')
            result=json.loads(message)
            (args.evidence/'verified-result.json').write_text(json.dumps(result,indent=2))
            expected=run['config']
            keys=('invocationId','requestUid','attemptSequence','sourceDigest')
            keys+=('runtimeSHA256',) if expected.get('runtimeSHA256') else ('payloadSHA256',)
            if any(result.get(k)!=expected[k] for k in keys) or result.get('schemaVersion')!=(4 if expected.get('runtimeSHA256') else 3) or expected.get('runtimeSHA256') and result.get('workerUid')!=run['uid']:
                raise ValueError('verification identity')
            if reader['status']['phase']!='Succeeded' or terminal.get('exitCode')!=0 or result.get('outcome')!='succeeded' or result.get('converterExitCode')!=0:
                raise ValueError('verification failed')
            writer_statuses=pod['status'].get('containerStatuses',[])
            if pod['status']['phase']!='Succeeded' or len(writer_statuses)!=1 or writer_statuses[0].get('state',{}).get('terminated',{}).get('exitCode')!=0:
                raise ValueError('writer failed despite independently valid output')
            print('independent verification passed',result['bytes'],result['sha256'],flush=True)
            return
        time.sleep(10)
    raise TimeoutError('verifier deadline; retained for diagnosis')


if __name__=='__main__':
    main()
