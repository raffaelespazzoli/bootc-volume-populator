# Technology review — per-attempt contract — 2026-11-01

**Verdict: accept the AD-8 design update. No new technology mismatch found. F4 is narrowed, not fully closed; exact output mapping and recovery implementation remain gated.**

Read AD-8, related AD-4/AD-6/AD-7 rules, the technical design lifecycle and attempt contract, prior technology reviews, and the previously retrieved `/tmp/architecture-lib-controller.go` ([pinned v3.2.0 source](https://github.com/kubernetes-csi/lib-volume-populator/blob/v3.2.0/populator-machinery/controller.go)). No versions changed and no runtime tests were performed.

- **Worker versus prime ownership:** Provider callbacks own worker creation and observation (source lines 800–829); library-owned pod creation is a separate mode. The design correctly makes a fresh worker per new attempt a provider rule, permits reuse of the prime, and requires idempotent reconciliation. It does not assert automatic fresh workers or primes from the library.
- **Completion:** `PopulateCompleteFn` returning false or an error returns before PV handoff (816–829). A successful current-attempt result can therefore gate handoff as specified. PV claimRef reassignment follows (927–958), and normal cleanup waits for prime `Lost` (965–967). Retaining the successful pod result or an equivalent persisted result is compatible with that sequence; temporary credential cleanup remains independent.
- **Retries:** Per-attempt tag resolution, digest-only worker input and fresh worker UID are application contracts rather than library promises. Reconciliation of the same attempt retains its digest. Serial writers and clean restart after a changed digest avoid mixing partial outputs. Durable state and how datasource edits/rotation affect a new attempt remain explicit open decisions.
- **Output:** The documents correctly distinguish raw artifact format from Kubernetes Filesystem/Block volume mode. They do not claim a verified CLI flag for direct block-PVC writing. The exact file/device destination and output checks remain prototype/worker-planning gates; existing Image Builder documentation evidence does not prove that integration.

No new blocking findings. Preserve the unresolved converter least-privilege/VM-boot gate and the remaining F4 questions; this review is not implementation approval.
