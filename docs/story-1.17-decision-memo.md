# Story 1.17 decision memo

Date: 2026-12-03  
Spike: privileged controller-ns `bootc-image-builder --type raw` → PVC  
Evidence: `docs/story-1.17-spike.md`, `docs/story-1.17-spike-evidence.json`

## Recommendation: **hybrid (feasibility proven; do not wholesale-adopt yet)**

### What is proven

- FlightCtl-style nested/`bootc-image-builder` execution **can** produce verified **raw** on a controller-namespace Filesystem PVC on etl7 under a dedicated privileged SCC/SA.
- The long-lived product controller can remain non-privileged.
- emptyDir for `/store` + amd64 manifest digest pinning are required practical details.

### What is not proven / residual risk

- Tenant-namespace privileged admission on etl7 via `linux-bridge` SCC — product adoption needs a stronger install-time guarantee (custom SCC exclusivity, namespace PSA/SCC bindings, negative tests in CI).
- Remount/readback under restricted profiles fails SELinux on ontap-san; verifier currently needs the elevated worker SCC.
- Measured minimum for this path: **`privileged: true` without hostPath** (`privileged-only` passed). Still privileged — not least-privilege absolute.
- No Block volumeMode proof; no controller/provider integration; no kind≠OpenShift confusion.

### Options

| Option | Meaning |
| --- | --- |
| **Keep** appliance/AD-18 path | Continue guest isolation as default product worker |
| **Adopt** privileged nested-builder Pod | Replace appliance with controller-ns privileged bib worker after follow-up AD + tenant isolation hardening |
| **Hybrid** (recommended now) | Keep appliance as current product path; treat privileged bib PVC writer as a **proven alternate** behind an explicit follow-up AD and security work (tenant SCC lockdown, measured minimal profile, Block mode, provider integration) |

### Explicit non-actions

- Do **not** silently retire AD-18 / appliance contracts from this spike alone.
- Do **not** enable privileged workers in Helm defaults without the follow-up AD and tenant denial proof.

### Suggested follow-up (if pursuing adopt)

1. Cluster policy: ensure only the operator worker SA can use the privileged SCC; prove tenant create denied.
2. Complete privilege narrowing table on etl7.
3. Block volumeMode + library prime handoff spike/story.
4. Architecture AD replacing or amending AD-18 delivery with the nested-builder Pod contract.
