#!/usr/bin/env bash
# Regression: an empty stdout must never hide a failed formatting tool.
set -euo pipefail
fake_bin=$(mktemp -d)
trap 'rm -rf "$fake_bin"' EXIT
cat > "$fake_bin/gofmt" <<'SH'
#!/bin/sh
exit 23
SH
chmod +x "$fake_bin/gofmt"
if PATH="$fake_bin:$PATH" make fmt-check >"$fake_bin/log" 2>&1; then
 echo 'fmt-check swallowed gofmt failure' >&2; exit 1
fi
grep -Fq 'Error 23' "$fake_bin/log"
cat > "$fake_bin/gofmt" <<'SH'
#!/bin/sh
exit 0
SH
cat > "$fake_bin/go" <<'SH'
#!/bin/sh
[ "$1" != vet ] || exit 0
exit 24
SH
chmod +x "$fake_bin/go"
for target in fmt-check lint; do
 if PATH="$fake_bin:$PATH" make "$target" >"$fake_bin/log" 2>&1; then
  echo "$target swallowed goimports failure" >&2; exit 1
 fi
 grep -Fq 'Error 24' "$fake_bin/log"
done
