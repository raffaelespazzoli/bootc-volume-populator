#!/usr/bin/env bash
set -euo pipefail
cd /home/rspazzol/git/bootc-volume-populator
export BOOTC_FIXTURE_CLUSTER_NAME=bootc-story17-final
export BOOTC_FIXTURE_STATE_DIR=/tmp/bootc-story17-final-fixture
source hack/dev-env.sh
name=$BOOTC_FIXTURE_CLUSTER_NAME
state_dir=$BOOTC_FIXTURE_STATE_DIR
source_state=/home/rspazzol/.local/state/bootc-volume-populator/fixture
./hack/kind/setup-storage.sh
# Copy only the existing fixture configuration; fresh identity/key remain local
# to this new cluster. No image builds, registry publication, or old-key reads.
python3 - "$source_state" "$state_dir" <<'PYVALUES'
import json, pathlib, re, sys, urllib.request
source, target = map(pathlib.Path, sys.argv[1:])
values = json.loads((source/'values.json').read_text())
assert not values.get('sourcePullSecretName'), 'fresh fixture must not depend on an existing credential Secret'
assert values.get('credentialRevisionKeySecretName') == 'bootc-revision-key'
for image in (values['controller']['image'], values['worker']['image'], values['resetImage']):
    match = re.fullmatch(r'localhost:5001/([^@]+)@(sha256:[a-f0-9]{64})', image)
    assert match, 'existing fixture images must be digest pinned'
    repo, digest = match.groups()
    request = urllib.request.Request('http://127.0.0.1:5001/v2/'+repo+'/manifests/'+digest, method='HEAD',
        headers={'Accept':'application/vnd.oci.image.manifest.v1+json, application/vnd.docker.distribution.manifest.v2+json'})
    with urllib.request.urlopen(request, timeout=20) as response:
        assert response.headers['Docker-Content-Digest'] == digest
values['installationId'] = (target/'installation-id').read_text().strip()
assert values['installationId'] != json.loads((source/'values.json').read_text())['installationId']
assert values['fixture']['image'].split(':5000/')[0] == (target/'registry-ip').read_text().strip()
(target/'values.json').write_text(json.dumps(values,indent=2)+'\n')
PYVALUES
printf 'Fresh fixture prepared at %s (context kind-%s). Existing fixture and registry preserved.\n' "$state_dir" "$name"
