#!/usr/bin/env bash
set -euo pipefail
# Tool versions are explicit; caches can be redirected for restricted environments.
export GOTOOLCHAIN=go1.27.3
case "${1:-}" in
 controller-gen) shift; exec go run sigs.k8s.io/controller-tools/cmd/controller-gen@v0.20.0 "$@" ;;
 goimports) shift; exec go run golang.org/x/tools/cmd/goimports@v0.40.0 "$@" ;;
 *) echo 'usage: tools.sh controller-gen|goimports [args]' >&2; exit 2 ;;
esac
