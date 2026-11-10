#!/usr/bin/env python3
"""Create scoped Story 1.4 target prerequisites without printing credential data."""
import base64
import argparse
import json
import os
from pathlib import Path
import subprocess
import uuid

BASE = ['oc', '--context', 'etl7', '--request-timeout=30s']
SYSTEM = 'bootc-volume-upload'
TENANT = 'bootc-volume-upload-test'
LABEL = {'bootc-volume-populator.redhat-cop.com/story14': 'acceptance'}


def create(obj):
    result = subprocess.run(BASE + ['create', '-f', '-'], input=json.dumps(obj).encode(), capture_output=True, timeout=40)
    if result.returncode:
        raise SystemExit('prerequisite create failed; inspect named resource without exposing Secret data')
    print(obj['kind'] + '/' + obj['metadata']['name'] + ' created')


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--default-legacy-only', action='store_true')
    args = parser.parse_args()
    if args.default_legacy_only:
        auth = json.loads((Path('/run/user') / str(os.getuid()) / 'containers/auth.json').read_text())['auths']['quay.io']
        material = base64.b64encode(json.dumps({'quay.io': auth}, separators=(',', ':')).encode()).decode()
        create(dict(apiVersion='v1', kind='Secret', type='kubernetes.io/dockercfg',
                    metadata=dict(name='story14-default-legacy-auth', namespace=SYSTEM, labels=LABEL), data={'.dockercfg': material}))
        return
    # The key remains administrator/installation configuration after uninstall.
    key = dict(apiVersion='v1', kind='Secret', immutable=True, type='Opaque',
               metadata=dict(name='story14-credential-revision-key', namespace=SYSTEM, labels=LABEL),
               data=dict(key=base64.b64encode(os.urandom(32)).decode(), keyId=base64.b64encode(str(uuid.uuid4()).encode()).decode()))
    create(key)
    auth = json.loads((Path('/run/user') / str(os.getuid()) / 'containers/auth.json').read_text())['auths']['quay.io']
    material = base64.b64encode(json.dumps({'auths': {'quay.io': auth}}, separators=(',', ':')).encode()).decode()
    for namespace, name in [(TENANT, 'story14-source-auth'), (SYSTEM, 'story14-default-auth')]:
        create(dict(apiVersion='v1', kind='Secret', type='kubernetes.io/dockerconfigjson',
                    metadata=dict(name=name, namespace=namespace, labels=LABEL), data={'.dockerconfigjson': material}))
    create(dict(apiVersion='rbac.authorization.k8s.io/v1', kind='Role',
                metadata=dict(name='story14-source-auth', namespace=TENANT, labels=LABEL),
                rules=[dict(apiGroups=[''], resources=['secrets'], resourceNames=['story14-source-auth'], verbs=['get'])]))
    create(dict(apiVersion='rbac.authorization.k8s.io/v1', kind='RoleBinding',
                metadata=dict(name='story14-source-auth', namespace=TENANT, labels=LABEL),
                roleRef=dict(apiGroup='rbac.authorization.k8s.io', kind='Role', name='story14-source-auth'),
                subjects=[dict(kind='ServiceAccount', namespace=SYSTEM, name='story14-bootc')]))


if __name__ == '__main__':
    main()
