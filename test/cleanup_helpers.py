"""Shared test-only cleanup helpers; Secret payloads remain exclusively in memory."""
import copy
import json


def delete_path(resource, obj):
    api = obj['apiVersion']
    base = '/apis/' + api if '/' in api else '/api/' + api
    meta = obj['metadata']
    return base + ('/namespaces/' + meta['namespace'] if meta.get('namespace') else '') + '/' + resource + '/' + meta['name']


def disposable_secret_identities(records):
    identities = set()
    for record in records:
        attempts = [record.get('attempt') or {}]
        retry = record.get('retry') or {}
        attempts += [(retry.get(key) or {}).get('attempt') or {} for key in ('previous', 'outputOwner')]
        for attempt in attempts:
            for identity in (attempt.get('credentialCopy'), (attempt.get('vm') or {}).get('payloadSecret')):
                if identity and identity['namespace'] == record['prime']['namespace']:
                    identities.add((identity['namespace'], identity['name'], identity['uid']))
    return identities


def helm_storage_identities(secrets, namespace, release):
    """Identify only this release's existing Helm bookkeeping objects by UID."""
    identities = set()
    for secret in secrets:
        meta = secret['metadata']
        labels = meta.get('labels', {})
        version = labels.get('version', '')
        if (meta.get('namespace') == namespace and secret.get('type') == 'helm.sh/release.v1'
                and labels.get('owner') == 'helm' and labels.get('name') == release
                and isinstance(version, str) and version.isascii() and version.isdecimal()
                and int(version) > 0
                and meta.get('name') == 'sh.helm.release.v1.' + release + '.v' + version):
            identities.add((namespace, meta['name'], meta['uid']))
    return identities


def protected_secrets(secrets, records, helm_release=None, rotating=()):
    disposable = disposable_secret_identities(records)
    if helm_release is not None:
        disposable |= helm_storage_identities(secrets, *helm_release)
    protected = {}
    for secret in secrets:
        meta = secret['metadata']
        identity = (meta['namespace'], meta['name'], meta['uid'])
        if identity not in disposable:
            protected[identity[:2]] = copy.deepcopy(dict(uid=meta['uid'], type=secret.get('type'),
                immutable=secret.get('immutable', False), data=secret.get('data', {})))
    for key, payload in protected.items():
        if (*key, payload['uid']) in rotating:
            payload['platformRotation'] = copy.deepcopy(rotating[(*key, payload['uid'])])
    return protected


def rotating_pull_secret_identities(secrets, service_accounts, protected_names):
    accounts = {(a['metadata']['namespace'], a['metadata']['name']): a for a in service_accounts}
    allowed = {}
    manager = 'openshift.io/image-registry-pull-secrets_image-pull-secret-controller'
    for secret in secrets:
        meta = secret['metadata']
        key = (meta['namespace'], meta['name'])
        if key in protected_names or secret.get('type') != 'kubernetes.io/dockercfg':
            continue
        owners = meta.get('ownerReferences', [])
        annotations = meta.get('annotations', {})
        if len(owners) != 1 or owners[0].get('apiVersion') != 'v1' or owners[0].get('kind') != 'ServiceAccount':
            continue
        owner = owners[0]
        account = accounts.get((meta['namespace'], owner.get('name')))
        if (not account or account['metadata']['uid'] != owner.get('uid')
                or annotations.get('openshift.io/internal-registry-auth-token.binding') != 'bound'
                or annotations.get('openshift.io/internal-registry-auth-token.service-account') != owner['name']
                or meta['name'] not in [ref.get('name') for ref in account.get('imagePullSecrets', [])]):
            continue
        if any(f.get('manager') == manager and 'f:.dockercfg' in f.get('fieldsV1', {}).get('f:data', {})
               for f in meta.get('managedFields', [])):
            allowed[(*key, meta['uid'])] = dict(name=owner['name'], uid=owner['uid'])
    return allowed


def selected_credential_names(records):
    """Retained selection evidence still protects inputs after source changes."""
    names = set()
    for record in records:
        retry = record.get('retry') or {}
        holders = [record, retry.get('previous') or {}, retry.get('outputOwner') or {}]
        credentials = []
        for holder in holders:
            credentials.append((holder.get('input') or {}).get('credential') or {})
            for key in ('inputObservation', 'observation'):
                credentials.append((holder.get(key) or {}).get('credential') or {})
        credentials.append((retry.get('correction') or {}).get('credential') or {})
        for credential in credentials:
            if credential.get('namespace') and credential.get('name'):
                names.add((credential['namespace'], credential['name']))
    return names


def secret_inventory(expected):
    return [dict(namespace=ns, name=name, expectedUID=p['uid'], type=p['type'],
                 protection='platform-rotation' if p.get('platformRotation') else 'payload',
                 serviceAccount=p.get('platformRotation'))
            for (ns, name), p in sorted(expected.items())]


def assert_secrets_unchanged(expected, secrets, rotating=(), report=None):
    actual = protected_secrets(secrets, [])
    failures = []
    for identity, payload in expected.items():
        current = actual.get(identity)
        category = None
        if current is None:
            category = 'missing'
        elif current['uid'] != payload['uid']:
            category = 'uid-changed'
        elif current['type'] != payload['type']:
            category = 'type-changed'
        elif current['immutable'] != payload['immutable']:
            category = 'immutable-changed'
        elif payload.get('platformRotation'):
            if ((*identity, current['uid']) not in rotating
                    or rotating[(*identity, current['uid'])] != payload['platformRotation']):
                category = 'rotation-ownership-changed'
            elif ({k:v for k,v in current['data'].items() if k != '.dockercfg'}
                  != {k:v for k,v in payload['data'].items() if k != '.dockercfg'}):
                category = 'payload-changed'
        elif current['data'] != payload['data']:
            category = 'payload-changed'
        if category:
            failures.append(dict(namespace=identity[0], name=identity[1], expectedUID=payload['uid'],
                actualUID=current['uid'] if current else None, expectedType=payload['type'],
                actualType=current['type'] if current else None, category=category))
    if report:
        report(failures)
    if failures:
        # No data, data keys, arbitrary server text or fingerprints are included.
        raise AssertionError('protected Secret identity or payload changed: ' + json.dumps(failures, sort_keys=True))


def finish_cleanup(diagnostics, removals, restore):
    """Attempt independent cleanup actions and unconditionally restore deployment."""
    failed = False
    try:
        try:
            diagnostics()
        except BaseException:
            failed = True
        for remove in removals:
            try:
                remove()
            except BaseException:
                failed = True
    finally:
        restore()
    if failed:
        raise RuntimeError('cleanup diagnostics or isolated fault removal failed')


def harmless_replacement_pod(old):
    """Create a same-name verifier that fails on an absent path without storage."""
    container = old['spec']['containers'][0]
    return dict(apiVersion='v1', kind='Pod',
        metadata=dict(name=old['metadata']['name'], namespace=old['metadata']['namespace']),
        spec=dict(restartPolicy='Never', automountServiceAccountToken=False,
            securityContext=dict(runAsNonRoot=True, runAsUser=65532, runAsGroup=65532,
                                 seccompProfile=dict(type='RuntimeDefault')),
            volumes=[], containers=[dict(name='verify', image=container['image'],
                command=['/fixture-worker'],
                args=['--verify-only', '--output', '/bootc-cleanup-intentionally-absent/disk.raw'],
                securityContext=dict(allowPrivilegeEscalation=False, readOnlyRootFilesystem=True,
                                     capabilities=dict(drop=['ALL'])),
                resources=copy.deepcopy(container.get('resources', {})),
                volumeMounts=[], volumeDevices=[])]))


def retry_conditional_delete(original, read, remove, pause, report, attempts=30):
    """Retry this test's withdrawn admission fault or an RV conflict, never a UID change.

    Callers supply a fresh GET and a DELETE with both UID/RV preconditions.
    Only fixed categories are reported; server output stays in memory.
    """
    expected = original['metadata']
    for attempt in range(attempts):
        current = read()
        if current is None:
            report('absent')
            return
        meta = current['metadata']
        if any(meta.get(key) != expected.get(key) for key in ('namespace', 'name', 'uid')):
            report('identity-mismatch')
            raise RuntimeError('conditional deletion stopped: identity mismatch')
        if not meta.get('resourceVersion'):
            raise RuntimeError('conditional deletion stopped: missing resource version')
        result = remove(current)
        if result.returncode == 0:
            report('deleted')
            return
        output = result.stdout + result.stderr
        reason = None
        for stream in (result.stdout, result.stderr):
            try:
                status = json.loads(stream)
            except (ValueError, TypeError):
                continue
            if isinstance(status, dict) and status.get('kind') == 'Status':
                reason = status.get('reason')
        if reason == 'Conflict' or '(Conflict)' in output:
            category = 'conflict'
        elif ('isolated cleanup test delete failure' in output
                and (reason in ('Forbidden', 'Invalid') or '(Forbidden)' in output
                     or ('ValidatingAdmissionPolicy ' in output and 'denied request:' in output))):
            category = 'isolated-admission-denial'
        elif reason == 'NotFound' or '(NotFound)' in output:
            # Re-read: disappearance is safe, but a replacement must be rejected.
            category = 'not-found'
        else:
            report('unexpected-error')
            raise RuntimeError('conditional deletion failed: unexpected API error')
        report(category)
        if attempt + 1 < attempts:
            pause()
    raise RuntimeError('conditional deletion retry limit reached')


def deployed_helm_revision(history):
    deployed = [entry for entry in history if entry.get('status') == 'deployed']
    if len(deployed) != 1:
        raise ValueError('expected one deployed Helm revision')
    entry = deployed[0]
    return dict(revision=int(entry['revision']), chart=entry['chart'])


def restore_helm_revision(command, helm, release, namespace, snapshot, original_values):
    """Restore the saved chart and values without rendering the current chart."""
    command(helm + ['rollback', release, str(snapshot['revision']), '-n', namespace,
                    '--wait', '--timeout', '180s'])
    restored = json.loads(command(helm + ['get', 'values', release, '-n', namespace, '-o', 'json']).stdout)
    deployed = deployed_helm_revision(json.loads(command(helm + ['history', release, '-n', namespace, '-o', 'json']).stdout))
    if restored != original_values or deployed['chart'] != snapshot['chart']:
        raise ValueError('deployment restoration mismatch')
