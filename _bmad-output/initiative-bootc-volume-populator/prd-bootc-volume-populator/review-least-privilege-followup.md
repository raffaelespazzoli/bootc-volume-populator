# Least-Privilege Review Follow-up

## Verdict

The revised requirements resolve the previous high-severity inconsistencies. The no-privileged/no-host-namespace/no-hostPath/no-host-block-device gate now matches SM-C1; scoped authorization has negative tests; status ownership and retry mapping are assigned to the selected Kubernetes API contract. The bcvk-first proof of concept checks image input, PVC output, VM boot, and the same security profile, and gives a fallback comparison path. No remaining high or critical issue blocks this security review.

## Remaining medium finding

- **[medium] Clarify whether the proof of concept must run without Podman and host virtualization services.** The user raised Podman as a concern for the populator pod, while the current proof-of-concept criteria check the security profile but do not explicitly say Podman must be absent or identify whether bcvk's ephemeral VM requires a QEMU/virtiofs host stack in the cluster. *Fix:* Add a pass/fail criterion for Podman absence if that is a hard deployment constraint; otherwise record the permitted runtime/host dependencies and their security boundary.
