# Bootc Volume Populator

Experimental Go/Kubernetes volume-populator scaffold. The current worker writes
**deterministic simulated bytes**, not a bootable disk. Real bootc conversion,
OpenShift 4.22 support, VM boot, private credentials and automatic retries remain
outside this tracer and require their separate architecture/security gates.

The controller uses the unmodified `lib-volume-populator` v3.2.0 provider
callbacks. A separate nonroot worker writes the PVC prime; a protected ConfigMap
records its UID-bound outcome before library handoff. Final success requires the
expected PV to bind to the original PVC UID. The source API has only required
`image`; registry auth uses optional install-default `sourcePullSecretName`, or
anonymous when unset.

See [the kind fixture guide](docs/kind-fixture.md) for prerequisites, explicit
administrator setup, commands, limits, CI lanes, the release procedure and
retained-resource recovery. Planning and acceptance authority live in
`_bmad-output/initiative-bootc-volume-populator/`.

`make test` runs the offline Go race tests; it does not contact a cluster.
`make test-e2e` runs the Go kind integration suite (simulated conversion)
described in the fixture guide. `make images` builds the linux/amd64 controller
image with `CONTAINER_TOOL` (default `podman`). Fixture scripts use
`BOOTC_CONTAINER_TOOL` (default `podman`; set `docker` for Docker and kind's
default provider).

Pull requests and pushes to `master` run the reusable gates: Go unit and static
checks, Helm chart checks, and the full kind suite. The CI image job builds
linux/amd64 and leaves that image on the runner. Docs-only changes run the
strict MkDocs build instead. Pushes to `master` publish the site to
`gh-pages`.

A tag `v<major>.<minor>.<patch>` or `v<major>.<minor>.<patch>-<suffix>` runs
those gates and then publishes
`quay.io/raffaelespazzoli/bootc-volume-populator-controller`, a digest-pinned
chart index at
`https://raffaelespazzoli.github.io/bootc-volume-populator/index.yaml`,
the docs site and a GitHub Release. A suffix marks the release as a prerelease
and leaves the image tag `latest` unchanged. Any other tag stops before
publication. One-time setup is a Quay repository, Actions secrets
`REGISTRY_USERNAME` and `REGISTRY_PASSWORD`, and GitHub Pages from the
`gh-pages` branch. The procedure is in the kind fixture guide.

Real conversion on a target cluster is validated manually by the project owner
and is outside CI; the owner's install values and sample manifest live in
`hack/manual/`.
