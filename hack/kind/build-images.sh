#!/usr/bin/env bash
set -euo pipefail
export GOTOOLCHAIN=go1.27.3

# docker_manifest_digest reads Docker-Content-Digest for an HTTP fixture tag.
# The fixture registry has no credentials; the request is local and unauthenticated.
docker_manifest_digest() {
  local tag=$1 hostport rest repo ref url accept headers digest
  hostport=${tag%%/*}
  rest=${tag#*/}
  repo=${rest%:*}
  ref=${rest##*:}
  if [[ "$repo" == "$rest" || -z "$repo" || -z "$ref" ]]; then
    echo "cannot parse image tag for digest lookup" >&2
    return 1
  fi
  url="http://${hostport}/v2/${repo}/manifests/${ref}"
  accept="Accept: application/vnd.oci.image.index.v1+json, application/vnd.oci.image.manifest.v1+json, application/vnd.docker.distribution.manifest.list.v2+json, application/vnd.docker.distribution.manifest.v2+json"
  headers=$(curl -fsSI --max-time 30 -H "$accept" "$url" || true)
  digest=$(printf '%s\n' "$headers" | tr -d '\r' | awk 'tolower($1)=="docker-content-digest:" {print $2; exit}')
  if [[ ! "$digest" =~ ^sha256:[0-9a-f]{64}$ ]]; then
    headers=$(curl -fsS --max-time 30 -D - -o /dev/null -H "$accept" "$url" || true)
    digest=$(printf '%s\n' "$headers" | tr -d '\r' | awk 'tolower($1)=="docker-content-digest:" {print $2; exit}')
  fi
  if [[ ! "$digest" =~ ^sha256:[0-9a-f]{64}$ ]]; then
    echo "registry digest missing for ${repo}:${ref}" >&2
    return 1
  fi
  printf '%s\n' "$digest"
}

source hack/dev-env.sh
state_dir=$BOOTC_FIXTURE_STATE_DIR
test -s "$state_dir/kubeconfig"
mkdir -p "$state_dir/bin"
CGO_ENABLED=0 go build -trimpath -o "$state_dir/bin/bootc-volume-populator" ./cmd/bootc-volume-populator
CGO_ENABLED=0 go build -trimpath -o "$state_dir/bin/fixture-worker" ./cmd/fixture-worker
# Kind builds the simulated writer image and writes product-chart values with
# worker.mode=fixture plus source.allowedImage / source.insecureRegistry.
cp Dockerfile "$state_dir/Dockerfile"
cp test/images/fixture/Containerfile "$state_dir/Dockerfile.fixture"
tool=${BOOTC_CONTAINER_TOOL:-podman}
case "$tool" in
  podman)
    podman build -f "$state_dir/Dockerfile" -t localhost:5001/controller:v1 "$state_dir"
    podman build -f "$state_dir/Dockerfile.fixture" -t localhost:5001/fixture:v1 "$state_dir"
    podman push --tls-verify=false --digestfile "$state_dir/controller-digest" localhost:5001/controller:v1
    podman push --tls-verify=false --digestfile "$state_dir/worker-digest" localhost:5001/fixture:v1
    ;;
  docker)
    docker build -f "$state_dir/Dockerfile" -t localhost:5001/controller:v1 "$state_dir"
    docker push localhost:5001/controller:v1
    docker_manifest_digest localhost:5001/controller:v1 > "$state_dir/controller-digest"
    docker build -f "$state_dir/Dockerfile.fixture" -t localhost:5001/fixture:v1 "$state_dir"
    docker push localhost:5001/fixture:v1
    docker_manifest_digest localhost:5001/fixture:v1 > "$state_dir/worker-digest"
    ;;
  *)
    echo "unsupported container tool: $tool" >&2
    exit 1
    ;;
esac
controller_digest=$(<"$state_dir/controller-digest")
worker_digest=$(<"$state_dir/worker-digest")
installation_id=$(<"$state_dir/installation-id")
[[ "$controller_digest" =~ ^sha256:[0-9a-f]{64}$ && "$worker_digest" =~ ^sha256:[0-9a-f]{64}$ ]]
[[ "$installation_id" =~ ^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$ ]]
# Controller preflight uses the in-cluster Service (hack/kind/registry-service.sh);
# node pulls of worker digests still use localhost:5001 via the containerd rewrite.
cat > "$state_dir/values.json" <<JSON
{
  "installationId": "$installation_id",
  "retryLimit": 0,
  "logLevel": "info",
  "controller": {
    "image": "localhost:5001/controller@$controller_digest",
    "resources": {
      "requests": {"cpu": "50m", "memory": "64Mi"},
      "limits": {"cpu": "500m", "memory": "256Mi"}
    }
  },
  "worker": {
    "mode": "fixture",
    "image": "localhost:5001/fixture@$worker_digest",
    "bindPrivilegedSCC": false,
    "resources": {
      "requests": {"cpu": "50m", "memory": "64Mi"},
      "limits": {"memory": "256Mi"}
    }
  },
  "source": {
    "allowedImage": "kind-registry.bootc-fixture-system.svc:5000/fixture:v1",
    "insecureRegistry": true
  },
  "storageClassName": "bootc-fixture-csi",
  "trustBundleSecretName": ""
}
JSON
printf 'Digest-pinned kind values written to %s/values.json\n' "$state_dir"
