# Output reset worker

Build the pinned Go toolchain binary with `CGO_ENABLED=0 go build -trimpath -o bin/reset-worker ./cmd/reset-worker`, then package with the repository `Dockerfile.reset`. The image has no shell or dependencies. Publish the reusable worker image only through the authorized artifact workflow, record its digest, and configure `resetImage`. It uses the existing token-free worker service account and existing Pod permissions. No extra RBAC, capabilities or root are required.
