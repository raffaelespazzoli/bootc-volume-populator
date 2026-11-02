# F8 update adversarial review

Scope: AD-12 and its technical-design, security, retry and uninstall interactions. Reviewed 2026-11-01.

Verdict: no actionable findings in the scoped design update.

- Credential preflight explicitly belongs to the controller, including registry authentication and per-attempt digest resolution. Selected/default credentials remain authorized, registry-scoped and excluded from diagnostics; the existing authorization prototype gates remain open.
- Scratch and output claims have distinct ownership and purposes. The provider manages scratch; the library manages the output prime. Both are in the controller namespace, with topology compatibility and WaitForFirstConsumer deadlock avoidance explicitly required.
- Scratch has stable soft ownership markers and attempt association. Writer termination precedes reset/deletion; retries cannot mix incompatible workspace/output; completed output is protected. Uninstall retains scratch consistently with AD-11.
- Capacity preflight does not claim certainty from compressed OCI sizes. Unknown sizing is an actionable preflight failure; sizing, defaults and actual builder file/block mapping remain prototype gates.
- Runtime authentication, storage and out-of-space failures remain worker responsibilities despite controller preflight. Structured failure categories support controller-owned events/annotations without parsing diagnostic logs.

This review validates consistency of the decisions, not runtime feasibility or least-privilege enforcement.
