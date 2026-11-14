#!/usr/bin/env python3
"""Exercise live selected-key rotation with isolated defaults and no credential logs."""
import argparse
import base64
import json
from pathlib import Path
import subprocess
import time
import uuid

from observe import NS, get

BASE = ['kubectl', '--context', 'etl7', '-n', NS]


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--evidence', type=Path, required=True)
    parser.add_argument('--authfile', type=Path, required=True)
    parser.add_argument('--format', choices=['json', 'legacy'], required=True)
    parser.add_argument('--when', choices=['before', 'during'], required=True)
    parser.add_argument('--image', required=True)
    parser.add_argument('--runtime-sha256', required=True)
    parser.add_argument('--verifier-image', required=True)
    parser.add_argument('--source', required=True)
    args = parser.parse_args()
    if args.authfile.stat().st_mode & 0o077:
        raise ValueError('private authorized auth file required')
    auths = json.loads(args.authfile.read_text())['auths']
    valid = {'quay.io': auths['quay.io']}
    invalid = {'quay.io': {'auth': base64.b64encode(b'story113-invalid:deliberately-invalid').decode()}}
    args.evidence.mkdir(parents=True, exist_ok=False)
    key = '.dockerconfigjson' if args.format == 'json' else '.dockercfg'
    kind = 'kubernetes.io/dockerconfigjson' if args.format == 'json' else 'kubernetes.io/dockercfg'
    name = 'story113-rotation-'+uuid.uuid4().hex[:8]
    versions = []

    def wire(value):
        return base64.b64encode(json.dumps({'auths': value} if args.format == 'json' else value).encode()).decode()

    def secret(command, obj):
        # Object/response bytes stay in memory; retain metadata only.
        result = subprocess.run(BASE+command+['-f', '-', '-o', 'json'], input=json.dumps(obj).encode(), capture_output=True, timeout=30)
        if result.returncode:
            raise RuntimeError('isolated credential API operation failed')
        observed = json.loads(result.stdout)
        versions.append({k: observed['metadata'][k] for k in ('name', 'uid', 'resourceVersion')})
        (args.evidence/'credential-versions.json').write_text(json.dumps(versions, indent=2))
        return observed

    selected = secret(['create'], dict(apiVersion='v1', kind='Secret', metadata=dict(name=name, namespace=NS, labels={'story113-probe': name}), type=kind, data={key: wire(invalid if args.when == 'before' else valid)}))
    command = ['python3', str(Path(__file__).with_name('probe.py')), '--evidence', str(args.evidence/'probe'), '--image', args.image, '--runtime-sha256', args.runtime_sha256, '--verifier-image', args.verifier_image, '--source', args.source, '--credential-secret', name]
    if args.when == 'before':
        command.append('--start-gated')
    with (args.evidence/'create.log').open('wb') as out:
        subprocess.run(command, check=True, stdout=out, stderr=subprocess.STDOUT, timeout=120)
    run = json.loads((args.evidence/'probe/run.json').read_text())

    def rotate(value):
        nonlocal selected
        selected['data'] = {key: wire(value)}
        selected = secret(['replace'], selected)

    if args.when == 'before':
        rotate(valid)
        pod = get('pod', run['name'])
        if pod['metadata']['uid'] != run['uid'] or pod['status'].get('containerStatuses'):
            raise ValueError('pre-use gate already executed or was replaced')
        patch = [{'op': 'test', 'path': '/metadata/uid', 'value': run['uid']}, {'op': 'test', 'path': '/metadata/resourceVersion', 'value': pod['metadata']['resourceVersion']}, {'op': 'remove', 'path': '/spec/schedulingGates'}]
        subprocess.run(BASE+['patch', 'pod', run['name'], '--type=json', '-p', json.dumps(patch), '-o', 'name'], check=True, capture_output=True, timeout=30)
    else:
        deadline = time.monotonic()+1800
        while time.monotonic() < deadline:
            pod = get('pod', run['name'])
            if pod['metadata']['uid'] != run['uid'] or pod['status'].get('phase') in ('Succeeded', 'Failed'):
                raise ValueError('writer stopped/replaced before rotation')
            result = subprocess.run(BASE+['logs', run['name'], '--limit-bytes=16384'], capture_output=True, timeout=30)
            if result.returncode == 0 and b'bootc-appliance stage=source-pull' in result.stdout.splitlines():
                time.sleep(10)
                rotate(invalid)
                break
            time.sleep(2)
        else:
            raise TimeoutError('private pull did not start')
        # Prove kubelet projected the new key, without emitting file bytes.
        code = "import json,base64; d=json.load(open('/credentials/"+key+"')); d=d['auths']" if args.format == 'json' else "import json,base64; d=json.load(open('/credentials/"+key+"'))"
        code += "; assert base64.b64decode(d['quay.io']['auth'])==b'story113-invalid:deliberately-invalid'"
        deadline = time.monotonic()+180
        while time.monotonic() < deadline:
            pod = get('pod', run['name'])
            if pod['metadata']['uid'] != run['uid']:
                raise ValueError('replaced writer during propagation')
            result = subprocess.run(BASE+['exec', run['name'], '--', '/usr/bin/python3', '-c', code], capture_output=True, timeout=30)
            if result.returncode == 0:
                (args.evidence/'projection.json').write_text(json.dumps(dict(observed=True, writerUID=run['uid'], credentialUID=selected['metadata']['uid'], resourceVersion=selected['metadata']['resourceVersion'])))
                break
            time.sleep(3)
        else:
            raise TimeoutError('rotated key was not observed before writer stopped')
    runner = 'wait_verify.py' if args.when == 'before' else 'failure.py'
    with (args.evidence/'verification.log').open('wb') as out:
        result = subprocess.run(['python3', str(Path(__file__).with_name(runner)), '--evidence', str(args.evidence/'probe')], stdout=out, stderr=subprocess.STDOUT, timeout=8900)
    (args.evidence/'result.json').write_text(json.dumps(dict(exit=result.returncode, format=args.format, when=args.when, writerUID=run['uid'], credentialUID=selected['metadata']['uid'], actualRuntime=True), indent=2))
    pod = get('pod', run['name'])
    if pod['metadata']['uid'] == run['uid'] and pod['status'].get('phase') in ('Succeeded', 'Failed') and pod['status'].get('containerStatuses', [{}])[0].get('state', {}).get('terminated'):
        current = get('secret', name)
        if current['metadata']['uid'] != selected['metadata']['uid']:
            raise ValueError('isolated credential replaced before cleanup')
        options = dict(apiVersion='v1', kind='DeleteOptions', preconditions=dict(uid=current['metadata']['uid'], resourceVersion=current['metadata']['resourceVersion']))
        removed = subprocess.run(BASE+['delete', '--raw', '/api/v1/namespaces/'+NS+'/secrets/'+name, '-f', '-'], input=json.dumps(options).encode(), capture_output=True, timeout=30)
        if removed.returncode:
            raise RuntimeError('isolated credential cleanup failed')
        (args.evidence/'credential-cleanup.json').write_text(json.dumps(dict(uid=current['metadata']['uid'], deleted=True)))
    result.check_returncode()


if __name__ == '__main__':
    main()
