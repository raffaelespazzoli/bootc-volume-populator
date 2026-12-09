#!/usr/bin/env bash
# Build and push the controller image (timestamped tag + :latest).
# Converter workers use the public image-builder-cli pin; entrypoint is a chart ConfigMap.
# Usage (from repo root):
#   ./hack/build.sh
# Optional env:
#   IMAGE_ORG  quay org/prefix (default: quay.io/raffaelespazzoli)
#   TAG        image tag suffix (default: UTC timestamp)
set -euo pipefail
cd "$(dirname "$0")/.."
# shellcheck disable=SC1091
source hack/dev-env.sh
export XDG_RUNTIME_DIR="${XDG_RUNTIME_DIR:-/run/user/$(id -u)}"
export GOTOOLCHAIN="${GOTOOLCHAIN:-go1.27.3}"

IMAGE_ORG="${IMAGE_ORG:-quay.io/raffaelespazzoli}"
TAG="${TAG:-$(date -u +%Y%m%d%H%M%S)}"
CTRL_REPO="${IMAGE_ORG}/bootc-volume-populator-controller"
CTRL="${CTRL_REPO}:${TAG}"
CTRL_LATEST="${CTRL_REPO}:latest"

mkdir -p bin

echo "building binary"
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 GOAMD64=v1 go build -trimpath -o bin/bootc-volume-populator ./cmd/bootc-volume-populator

echo "building $CTRL (+ :latest)"
podman build -f Dockerfile -t "$CTRL" -t "$CTRL_LATEST" .

echo "pushing $CTRL"
podman push "$CTRL"
echo "pushing $CTRL_LATEST"
podman push "$CTRL_LATEST"

echo "pushed:"
echo "  $CTRL"
echo "  $CTRL_LATEST"
