#!/usr/bin/env bash
set -euo pipefail
source test/integration/common.sh
python3 test/integration/cleanup.py "$state_dir" "$system" "$tenant"
