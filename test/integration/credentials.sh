#!/usr/bin/env bash
set -euo pipefail
source test/integration/common.sh
python3 test/integration/credentials.py "$state_dir" "$system" "$tenant"
