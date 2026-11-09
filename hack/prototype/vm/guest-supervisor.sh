#!/usr/bin/env bash
set -uo pipefail
# Path overrides permit offline execution of the supervisor without guest writes.
source "${BOOTC_EXPERIMENT_ENV:-/etc/bootc-experiment.env}"
# Serial output descriptors are inherited from the systemd service.
export TERM=dumb
# Outer supervisor survives child failure/timeout and always requests shutdown.
timeout --signal=TERM --kill-after=30 "$BUILD_SECONDS" "${BOOTC_CONVERTER:-/usr/local/bin/guest-convert.sh}"
rc=$?
python3 - "$rc" "${BOOTC_SUCCESS_FILE:-/run/bootc-success.json}" <<'PY'
import json, os, sys
from pathlib import Path
rc = int(sys.argv[1])
result = dict(schemaVersion=1, runId=os.environ['RUN_ID'], source=os.environ['SOURCE_IMAGE'],
              worker=os.environ['WORKER_IMAGE'], exitCode=rc, bytes=0, sha256=None)
if rc == 0:
    try:
        result.update(json.loads(Path(sys.argv[2]).read_text()))
    except Exception:
        result['exitCode'] = 1
print('BOOTC_VM_RESULT ' + json.dumps(result), flush=True)
PY
sync
systemctl poweroff
