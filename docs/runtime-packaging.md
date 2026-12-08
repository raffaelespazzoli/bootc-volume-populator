# Runtime packaging and installation trust

Decision date: 2026-12-08 (container converter adopt). Earlier appliance/VM
packaging notes under `docs/story-*` remain historical evidence only.

## Two product images

1. **Controller / reset / verify** — `cmd/bootc-volume-populator` in
   `Dockerfile` (`FROM scratch`). Role selection happens before any Kubernetes
   client or token is created.
2. **Converter** — `build/converter/` on the pinned `image-builder-cli` base.
   Privileged operator-namespace worker; writes verified raw to the PVC prime.

Kind keeps a separate simulated fixture image at
`test/images/fixture/Containerfile`. Build product images with `make images`.

## Installation trust

One read-only installation CA bundle is mounted with `--trust-bundle`. HTTPS
registry clients use only that bundle. A missing, malformed or rejecting bundle
fails closed. TLS verification is never disabled and there is no ambient-root
fallback. Fixture HTTP remains the explicit insecure allowlist (`worker.mode=fixture`).

The accepted attempt copies the bundle into an immutable Secret and records
`trustSHA256`. A rotation or restart keeps using that copy. Other requests read
the current installation bundle. Completed output is not deleted because trust
changed.

## Retired paths

Quay appliance / `hack/worker-appliance` publication and disposable conversion
VMs are not product paths. Schema 2 KubeVirt records remain non-executable
(`StateRecoveryRequired`) and do not delete retained output.
