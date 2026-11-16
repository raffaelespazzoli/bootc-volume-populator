"""Bounded diagnostic finalization; never serialize exceptions or Secret payloads."""
from contextlib import contextmanager
from cleanup_helpers import finish_cleanup


@contextmanager
def diagnostic_run(capture, restore, report):
    """Capture before restore; finalization errors never replace a primary failure."""
    primary = False
    try:
        yield
    except BaseException:
        primary = True
        raise
    finally:
        try:
            finish_cleanup(capture, [], restore)
        except BaseException:
            try:
                report({'passed': False, 'reason': 'DiagnosticFinalizationFailed'})
            except BaseException:
                pass
            if not primary:
                raise RuntimeError('diagnostic capture or restoration failed; see retained evidence') from None


def capture_request(get, save, prefix, system, tenant, name, uid):
    """Collect one original and its recorded resources; Secret metadata only.

    The supplied save must reject canaries. Failures are fixed flags, not raw
    server text. Continue independent reads so one unavailable object does not
    prevent collecting the remaining scoped evidence.
    """
    failed = False
    def collect(label, read):
        nonlocal failed
        try:
            value = read()
            save(label, value)
            return value
        except Exception:
            failed = True
            return None
    def original_metadata():
        metadata = get('pvc', name, tenant)['metadata']
        if metadata.get('uid') != uid:
            raise ValueError('original identity changed')
        return metadata
    claim = collect('original-metadata.json', original_metadata)
    cms = collect('request-records.json', lambda: [
        {'metadata': c['metadata'], 'data': c['data']}
        for c in get('configmaps', None, system)['items']
        if c['metadata'].get('labels', {}).get(prefix+'request-uid') == uid
        and c['metadata'].get('labels', {}).get(prefix+'component') == 'request-state'])
    collect('events.json', lambda: [e for e in get('events', None, tenant)['items']
                                  if e.get('involvedObject', {}).get('uid') == uid])
    if cms:
        import json
        r = json.loads(cms[0]['data']['request.json'])
        a = r.get('attempt') or {}
        runtime = a.get('appliance') or a.get('vm') or {}
        identities = [('pvc', r.get('prime')), ('pvc', a.get('scratch')),
                      ('secret', a.get('credentialCopy')),
                      ('vm' if a.get('vm') else 'pod', a.get('worker')),
                      ('secret', runtime.get('payloadSecret')), ('configmap', runtime.get('configMap')),
                      ('vmi', runtime.get('vmi')), ('pod', runtime.get('verifier'))]
        identities += [('pod', i) for i in runtime.get('launchers', [])]
        for kind, identity in identities:
            if not identity:
                continue
            # Listing permits already-cleaned resources to be absent without
            # treating normal cleanup as failed diagnostic capture.
            def metadata(kind=kind, identity=identity):
                return [({'metadata': obj['metadata'], 'status': obj.get('status', {})} if kind in ('pod','vm','vmi') else obj['metadata'])
                        for obj in get(kind, None, identity['namespace'])['items']
                        if obj['metadata'].get('uid') == identity['uid']]
            suffix = '-observation.json' if kind in ('pod','vm','vmi') else '-metadata.json'
            collect(kind+'-'+identity['name']+suffix, metadata)
    if failed:
        raise RuntimeError('scoped diagnostic capture incomplete')
    return claim
