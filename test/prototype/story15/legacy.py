#!/usr/bin/env python3
"""Read-only legacy success preservation check against retained baseline evidence."""
import argparse
import json
from pathlib import Path
import matrix


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--baseline-record', type=Path, required=True)
    parser.add_argument('--evidence', type=Path, required=True)
    args = parser.parse_args()
    args.evidence.mkdir(parents=True, exist_ok=False)
    before_cm = json.loads(args.baseline_record.read_text())
    before = json.loads(before_cm['data']['request.json'])
    if before['schemaVersion'] != 2 or before['phase'] != 'succeeded' or before['attempt']['vm']['invocation'].get('storage') is not None:
        raise ValueError('completed legacy v2 baseline required')
    current_cm = matrix.get('configmap', before_cm['metadata']['name'])
    matrix.save(args.evidence/'current-record.json', current_cm)
    after = json.loads(current_cm['data']['request.json'])
    if current_cm['metadata']['uid'] != before_cm['metadata']['uid']:
        raise ValueError('legacy trusted record replaced')
    for key in ('schemaVersion', 'installationId', 'request', 'prime', 'phase', 'cycle', 'nextAttemptSequence', 'input', 'attempt', 'result'):
        if before[key] != after[key]:
            raise ValueError('legacy accepted state changed: '+key)
    claim = matrix.get('pvc', before['request']['name'], before['request']['namespace'])
    pv = matrix.get('pv', before['result']['pv']['name'])
    matrix.save(args.evidence/'claim.json', claim)
    matrix.save(args.evidence/'pv.json', pv)
    if claim['metadata']['uid'] != before['request']['uid'] or claim['status']['phase'] != 'Bound' or claim['spec']['volumeName'] != pv['metadata']['name'] or pv['metadata']['uid'] != before['result']['pv']['uid'] or pv['spec']['claimRef']['uid'] != claim['metadata']['uid']:
        raise ValueError('completed legacy binding changed')
    matrix.save(args.evidence/'result.json', dict(passed=True, proof='legacy invocation, input, budget, identities, result and completed binding unchanged; no new raw read', originalPVCUID=claim['metadata']['uid'], pvUID=pv['metadata']['uid']))


if __name__ == '__main__':
    main()
