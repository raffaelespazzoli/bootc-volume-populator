# F8 technology review — AD-12

Reviewed: 2026-11-01. Scope: architecture AD-12 and technical design preflight/storage sections, checked against pinned v3.2.0 controller source at `/tmp/architecture-lib-controller.go`.

Result: no blocking findings for recording the adopted design decisions.

- Controller credential selection, registry authentication and per-attempt digest resolution are explicit, including registry egress and safe handling of default/user credentials.
- Responsibility matches provider mode: the library creates the output prime; provider callbacks manage scratch and the worker. The pinned implementation waits for original-claim node selection for WaitForFirstConsumer and for prime volume assignment before invoking population. The design accounts for compatible topology and avoids requiring scratch binding before its consumer pod exists.
- Capacity validation is conditional on an evidence-backed policy; compressed OCI size is explicitly insufficient. Runtime authentication and out-of-space failures remain worker responsibilities despite preflight.
- Scratch covers both image/container storage and build workspace. File/direct-block mapping, sizing and builder path configuration remain prototype gates, not asserted capabilities.
- Structured worker outcomes avoid using diagnostic log parsing as a protocol. Scratch cleanup/reset obeys writer termination, attempt isolation and uninstall retention.

Remaining implementation/prototype evidence: support matrix and sizing policy; actual Image Builder paths/device behavior; compatible two-volume provisioning and scheduling on target storage; cleanup/retry behavior. This review does not constitute runtime validation.
