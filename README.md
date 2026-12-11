# Bootc Volume Populator

Bootc Volume Populator is a Kubernetes volume populator that turns a bootc
container image into a raw-disk PVC for KubeVirt and OpenShift Virtualization.
You create a `BootcImage` that names the image and a PVC whose
`dataSourceRef` points at it. The populator converts the image and binds the
PVC once it holds the disk.

User documentation, including architecture, installation and getting started,
is published at
[raffaelespazzoli.github.io/bootc-volume-populator](https://raffaelespazzoli.github.io/bootc-volume-populator/).

## How it works

The controller uses the unmodified `lib-volume-populator` v3.2.0 provider
callbacks. For each PVC it checks the request, resolves the image to a digest
and selects registry credentials: the install-wide `sourcePullSecretName`
Secret, or anonymous access when that is unset. It then starts a converter
Pod in the controller namespace. The Pod runs the pinned `image-builder-cli`
image privileged, has no API token and writes the raw disk to the library's
PVC prime. After the worker verifies the output, the library hands the volume
to the original PVC. Status, retries (30s, 2m and 5m) and cleanup are reported
through annotations and events on that PVC. The `BootcImage` API has one
required field, `image`.

The populator stops at the populated PVC. It does not manage VMs or install
virtualization.

## Development

See [the kind fixture guide](docs/kind-fixture.md) for prerequisites, explicit
administrator setup, commands, limits, CI lanes, the release procedure and
retained-resource recovery. Planning and acceptance authority live in
`_bmad-output/initiative-bootc-volume-populator/`.

`make test` runs the offline Go race tests; it does not contact a cluster.
`make test-e2e` runs the Go kind integration suite described in the fixture
guide. On kind the worker runs in fixture mode and writes simulated bytes, so
the suite proves the controller, handoff and lifecycle, not real conversion.
`make images` builds the linux/amd64 controller image with `CONTAINER_TOOL`
(default `podman`). Fixture scripts use `BOOTC_CONTAINER_TOOL` (default
`podman`; set `docker` for Docker and kind's default provider).

To preview the documentation site locally, install the pinned MkDocs
requirements in a virtual environment and serve it:

```sh
python3 -m venv .venv-docs
.venv-docs/bin/pip install --require-hashes -r requirements-docs.txt
.venv-docs/bin/mkdocs serve
```

The site is served at <http://127.0.0.1:8000/> and reloads on every edit. If
port 8000 is in use, add `-a 127.0.0.1:8001`.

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
