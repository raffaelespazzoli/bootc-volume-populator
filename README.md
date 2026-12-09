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

For offline verification, use Python 3.11 or newer and install the pinned prototype
requirements in a virtual environment:

```sh
python3 -m venv /tmp/bootc-prototype-tests
/tmp/bootc-prototype-tests/bin/python -m pip install -r hack/prototype/requirements.txt
PATH="/tmp/bootc-prototype-tests/bin:$PATH" make test
```

`make test` includes the Go race tests and every offline Pod/VM harness and disk
verification suite. `make test-prototype` runs only the offline Python suites;
neither command starts a VM or contacts a cluster. Live API, integration and Helm
lifecycle checks remain separate targets documented in the fixture guide.
