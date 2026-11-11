#!/usr/bin/env python3
"""Observe one frozen in-flight admission across changed controller defaults."""
import argparse
import copy
import json
from pathlib import Path
import subprocess
import time
import matrix


def record(uid):
    matches = [cm for cm in matrix.get('configmaps')['items'] if cm['metadata'].get('labels', {}).get(matrix.PREFIX+'request-uid') == uid and cm['metadata'].get('labels', {}).get(matrix.PREFIX+'component') == 'request-state']
    if len(matches) != 1:
        raise ValueError('exact trusted record required')
    return json.loads(matches[0]['data']['request.json'])


def frozen(r):
    a = r['attempt']
    return dict(cycle=r['cycle'], nextAttemptSequence=r['nextAttemptSequence'], request=r['request'], input=r['input'], sequence=a['sequence'], ordinal=a['ordinal'], startedAt=a['startedAt'], worker=a['worker'], scratch=a['scratch'], invocation=a['vm']['invocation'], invocationId=a['vm']['invocationId'], payloadSecret=a['vm']['payloadSecret'])


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--claim', required=True)
    parser.add_argument('--values', type=Path, required=True)
    parser.add_argument('--evidence', type=Path, required=True)
    args = parser.parse_args()
    args.evidence.mkdir(parents=True, exist_ok=False)
    pvc = matrix.get('pvc', args.claim, matrix.USER)
    uid = pvc['metadata']['uid']
    before = record(uid)
    if before['phase'] != 'in-progress' or not before['attempt']['vm'].get('vmi'):
        raise ValueError('running in-flight attempt required')
    matrix.save(args.evidence/'before.json', before)
    values = json.loads(args.values.read_text())
    changed = copy.deepcopy(values)
    changed['worker']['candidate']['enabled'] = False
    journal = []
    def deploy(label, v):
        path = args.evidence/(label+'-values.json')
        matrix.save(path, v)
        cmd = ['helm','--kube-context','etl7','upgrade','story14',str(matrix.ROOT/'charts/bootc-volume-populator'),'--namespace',matrix.SYSTEM,'-f',str(path),'--wait','--timeout','180s']
        result = subprocess.run(cmd, capture_output=True, timeout=210)
        (args.evidence/(label+'.log')).write_bytes(result.stdout+result.stderr)
        journal.append(dict(command=cmd, exit=result.returncode))
        matrix.save(args.evidence/'commands.json', journal)
        result.check_returncode()
    try:
        deploy('changed-default', changed)
        # Wait for the new controller's leader lease and a fresh projection event.
        deadline = time.monotonic()+120
        while time.monotonic() < deadline:
            after = record(uid)
            matrix.save(args.evidence/'after.json', after)
            if frozen(after) != frozen(before) or after['phase'] == 'failed':
                raise ValueError('adoption changed frozen state or failed')
            deployment = matrix.get('deployment','story14-bootc')
            pod_names = [p['metadata']['name'] for p in matrix.get('pods')['items'] if p['metadata'].get('labels', {}).get('app.kubernetes.io/instance') == 'story14' and p.get('status', {}).get('phase') == 'Running' and '--candidate-enabled=false' in p['spec']['containers'][0].get('args', [])]
            lease = matrix.get('lease','bootc-populator-'+values['installationId'])
            if lease['spec'].get('holderIdentity') in pod_names:
                leader = lease['spec']['holderIdentity']
                matrix.save(args.evidence/'replacement-lease.json', lease)
                existing = {e['metadata']['uid'] for e in matrix.get('events', namespace=matrix.USER)['items']}
                claim = matrix.get('pvc', args.claim, matrix.USER)
                if claim['metadata']['uid'] != uid or matrix.PREFIX+'reason' not in claim['metadata'].get('annotations', {}):
                    raise ValueError('missing exact original projection')
                # This user-editable projection is not completion authority. Its
                # repair plus a fresh exact-request event proves reconciliation.
                patch = [dict(op='test', path='/metadata/uid', value=uid), dict(op='test', path='/metadata/resourceVersion', value=claim['metadata']['resourceVersion']), dict(op='remove', path='/metadata/annotations/'+(matrix.PREFIX+'reason').replace('~','~0').replace('/','~1'))]
                matrix.save(args.evidence/'projection-probe-patch.json', patch)
                command = matrix.BASE+['-n',matrix.USER,'patch','pvc',args.claim,'--type=json','-p',json.dumps(patch),'-o','json']
                mutation = subprocess.run(command, capture_output=True, timeout=30)
                journal.append(dict(command=command, exit=mutation.returncode))
                matrix.save(args.evidence/'commands.json', journal)
                mutation.check_returncode()
                matrix.save(args.evidence/'projection-probe-response.json', json.loads(mutation.stdout))
                projection_deadline = time.monotonic()+180
                while time.monotonic() < projection_deadline:
                    final = record(uid)
                    if frozen(final) != frozen(before) or final['phase'] == 'failed':
                        raise ValueError('adoption changed frozen state or failed')
                    current_lease = matrix.get('lease','bootc-populator-'+values['installationId'])
                    if current_lease['spec'].get('holderIdentity') != leader:
                        raise ValueError('replacement leader changed during projection proof')
                    projected = matrix.get('pvc', args.claim, matrix.USER)
                    events = [e for e in matrix.get('events', namespace=matrix.USER)['items'] if e['metadata']['uid'] not in existing and e.get('involvedObject', {}).get('uid') == uid and e.get('source', {}).get('component') == 'bootc-volume-populator' and e.get('reason') == final['reason']]
                    if projected['metadata']['uid'] != uid:
                        raise ValueError('original PVC replaced')
                    if events and projected['metadata'].get('annotations', {}).get(matrix.PREFIX+'reason') == final['reason']:
                        matrix.save(args.evidence/'projection-event.json', events[0])
                        matrix.save(args.evidence/'projected-claim.json', projected)
                        matrix.save(args.evidence/'reconciled-record.json', final)
                        matrix.save(args.evidence/'result.json', dict(passed=True, originalPVCUID=uid, workerUID=before['attempt']['worker']['uid'], changedDefault='candidate.enabled false', deploymentUID=deployment['metadata']['uid'], leader=leader, reconciliationEventUID=events[0]['metadata']['uid'], cycle=final['cycle'], nextAttemptSequence=final['nextAttemptSequence']))
                        return
                    time.sleep(5)
                raise TimeoutError('replacement leader did not repair projection with fresh event')
            time.sleep(5)
        raise TimeoutError('changed-default controller did not acquire lease')
    finally:
        deploy('restored-default', values)


if __name__ == '__main__':
    main()
