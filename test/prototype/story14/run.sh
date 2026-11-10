#!/usr/bin/env bash
set -euo pipefail
: "${BOOTC_STORY14_VALUES:?Path to the pinned etl7 values file is required}"
: "${BOOTC_STORY14_REQUEST:?A fresh request name is required}"
: "${BOOTC_STORY14_EVIDENCE:?A fresh evidence directory is required}"
# Reserve a fresh writable evidence root before any remote mutation.
[[ -f "$BOOTC_STORY14_VALUES" && -r "$BOOTC_STORY14_VALUES" ]] || { echo 'Values file is not readable' >&2; exit 1; }
mkdir -- "$BOOTC_STORY14_EVIDENCE"
probe="$(mktemp "$BOOTC_STORY14_EVIDENCE/.write-check.XXXXXX")"
rm -- "$probe"
helm --kube-context etl7 upgrade --install story14 charts/bootc-volume-populator \
  --namespace bootc-volume-upload -f "$BOOTC_STORY14_VALUES" --wait --timeout 180s
python3 test/prototype/story14/request.py --name "$BOOTC_STORY14_REQUEST" --credential explicit
python3 test/prototype/story14/observe.py --name "$BOOTC_STORY14_REQUEST" --evidence-dir "$BOOTC_STORY14_EVIDENCE/population"
python3 test/prototype/story14/consumer.py --claim "$BOOTC_STORY14_REQUEST" --evidence-dir "$BOOTC_STORY14_EVIDENCE/consumer"
