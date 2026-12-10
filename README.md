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
administrator setup, commands, limits and retained-resource recovery. Planning
and acceptance authority live in `_bmad-output/initiative-bootc-volume-populator/`.

`make test` runs the offline Go race tests; it does not contact a cluster. Live
API, integration and Helm lifecycle checks remain separate kind targets
documented in the fixture guide.

Real conversion on a target cluster is validated manually by the project owner
and is not part of CI; the owner's install values and sample manifest live in
`hack/manual/`.
