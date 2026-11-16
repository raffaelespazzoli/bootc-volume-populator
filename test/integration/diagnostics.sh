#!/usr/bin/env bash
set -euo pipefail
source test/integration/common.sh
python3 test/integration/diagnostics.py "$state_dir" "$system" "$tenant"
