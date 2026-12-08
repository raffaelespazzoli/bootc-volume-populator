# External PVC boot helpers

Helpers that boot an external consumer VM from an already-populated PVC.
They are outside the provider conversion lifecycle and remain useful after
appliance/KubeVirt worker retirement.

`consumer.py` creates a short-lived KubeVirt VM that uses only the bound
original PVC as its root disk, waits for a multi-user serial marker, then
stops that exact test VM.
