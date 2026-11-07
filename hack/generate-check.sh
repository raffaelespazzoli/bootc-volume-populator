#!/usr/bin/env bash
set -euo pipefail
snapshot=$(mktemp -d)
trap 'rm -rf "$snapshot"' EXIT
cp -a api config/crd config/rbac "$snapshot/"
cp -a charts/bootc-volume-populator/crds "$snapshot/chart-crds"
make generate
# Compare generated artifacts even on an uncommitted scaffold.
diff -ru "$snapshot/api" api
diff -ru "$snapshot/crd" config/crd
diff -ru "$snapshot/rbac" config/rbac
diff -ru "$snapshot/chart-crds" charts/bootc-volume-populator/crds
