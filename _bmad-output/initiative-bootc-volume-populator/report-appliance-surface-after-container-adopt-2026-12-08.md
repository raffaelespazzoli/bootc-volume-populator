# Report: virtual-appliance surface after container-worker adopt

Date: 2026-12-08  
Context: Full adopt of operator-namespace privileged `bootc-image-builder` → raw PVC (Story 1.17). AD-18 Quay appliance / Pod-hosted QEMU / prior KubeVirt VM workers are retired as the **product** conversion path.  
Purpose: Inventory what still exists for the old worker shapes so we can decide delete / archive / rewrite. **No deletions in this report.**

Inventory method: repo-wide name/path search + tracked-file counts (`git ls-files`). Story 1.17 tree is present but largely **untracked** at report time.

---

## Verdict (for decision)

| Fate | Meaning | Approx. scale |
| --- | --- | --- |
| **Delete candidates** | Product/build/test code whose only job is QEMU appliance or KubeVirt VM conversion workers | ~85 product/packaging files + ~70 appliance/VM-only tests |
| **Archive-keep** | Historical evidence, contracts, tickets — keep so past gates remain auditable | **400+** under `docs/`, architecture companions, walkthroughs |
| **Rewrite (not delete)** | Shared controller/provider/chart/state that still *branches* into appliance/VM | ~25–40 files |
| **Keep** | Story 1.17 bib path; fixture kind worker; external **consumer** VM boot of populated PVC | Small |

Two retired conversion runtimes (do not conflate with consumer boot or Story 1.17):

1. **KubeVirt VM + cloud-init payloads** (pre–1.13 / story14–15)  
2. **Pod-hosted QEMU + Go guest appliance** (Story 1.13 / AD-18 packaging)

---

## Category legend

| Code | Meaning |
| --- | --- |
| **A** | Product/build/chart packaging for appliance or VM worker only |
| **B** | Tests that only (or primarily) exercise those workers |
| **C** | Historical docs / evidence / tickets |
| **D** | Story 1.17 container bib path |
| **E** | External consumer boot of a populated PVC (not the conversion appliance) |
| **MIXED** | Shared code that references appliance/VM — rewrite bindings |

---

## 1. Delete candidates — product / packaging (**A**)

Tracked counts in parentheses.

| Path | Files | What it is | Suggested fate |
| --- | --- | --- | --- |
| `internal/appliance/` | 20 | QEMU guest lifecycle, serial diagnostics, fw_cfg, planning | **delete** |
| `cmd/appliance-launcher/` | 1 | Outer Pod binary that launches QEMU | **delete** |
| `cmd/appliance-worker/` | 2 | In-guest conversion binary | **delete** |
| `build/appliance/` | 3 | Outer + guest Containerfiles, systemd unit | **delete** |
| `build/worker-appliance/` | 2 | Fedora bootc + cloud-init OS image | **delete** |
| `hack/worker-appliance/` | 11 | Quay/containerDisk publish, virt-customize, OCI compose | **delete** |
| `hack/prototype/vm/` | 11 | Early KubeVirt disposable-VM experiment | **delete** or archive-as-code (evidence already in `docs/`) |
| `hack/prototype/appliance-pull/` | 4 | Pod+QEMU pull probe | **delete** (evidence: `docs/appliance-pull-probe-evidence.json`) |
| `internal/worker/payload/` | 6 | Live cloud-init guest Python payloads | **delete** |
| `internal/worker/payload-legacy/` | 4 | Legacy payloads | **delete** |
| `internal/worker/payload-storage-v1/` | 6 | Storage-v1 payloads | **delete** |
| `internal/worker/appliance.go` | 1 | Builds appliance ConfigMap/Pod (KVM resources) | **delete** |
| `internal/protocol/appliance.go` (+ test) | 2 | Schema-4 appliance result slot | **delete** (replace with bib result schema later) |
| `internal/protocol/vm.go` (+ test) | 2 | Schema-2/3 KubeVirt guest result slot | **delete** |
| `internal/verify/appliance.go` (+ test) | 2 | Appliance slot verification | **delete** |
| `internal/state/appliance.go` (+ test) | 2 | `ApplianceInvocation` types | **delete** / replace |
| `internal/state/vm.go` (+ test) | 2 | `VMInvocation` / VMI identities | **delete** |
| `internal/provider/appliance.go` | 1 | Appliance observe/complete | **delete** |
| `internal/provider/appliance_recovery.go` | 1 | Appliance cessation/recovery | **delete** |
| `internal/provider/appliance_test.go` | 1 | Appliance provider tests | **delete** |
| `internal/command/verify_appliance.go` | 1 | Verifier role for appliance wire | **delete** |

**Chart/Make (rewrite keys/targets, do not delete the chart):**

- `charts/bootc-volume-populator/values.yaml` — `worker.applianceImage`, KVM profile, guest-size comments  
- `charts/.../values.schema.json` — appliance enums  
- `charts/.../templates/controller.yaml` — `--appliance-*`, `--vm-appliance-image`  
- `Makefile` — `test-story113`, `test-story14`, `test-story15`, `--vm-values` usage  

**Local only (gitignored):** `bin/appliance-*`, `bin/story113-*`, `bin/appliance-pull-*`, `bin/cloud-release/` — safe to wipe locally.

---

## 2. Delete / rewrite candidates — tests (**B**)

| Path | Files | Suggested fate |
| --- | --- | --- |
| `test/prototype/story113/` | 17 | **delete** (replace with bib suite later) |
| `test/prototype/story14/` | 12 | **delete** harness; **extract** `consumer.py` if still wanted (**E**) |
| `test/prototype/story15/` | 11 | **delete** |
| `test/prototype/test_appliance_*.py`, `test_vm_*.py`, `test_cloud_release.py` | 14 | **delete** |
| `test/prototype/test_story14_review_guards.py`, `test_story15_probes.py`, `test_story16_probes.py` | 3 | **delete** |
| `test/prototype/story16/retries.py` | — | **rewrite** (imports story113 appliance) |
| `test/prototype/story17/cleanup.py` | — | **rewrite** (appliance + `--vm-values`) |
| `test/prototype/story18/diagnostics.py` (+ unit) | — | **rewrite** (`appliance`/`vm` runtimes) |
| `test/helm/render.sh` | — | **rewrite** (drop appliance mode asserts; keep fixture) |

---

## 3. Archive-keep — evidence / contracts / tickets (**C**)

Do **not** delete for “cleanliness.” These prove past gates.

| Area | Approx. | Notes |
| --- | --- | --- |
| `docs/vm-*`, `docs/appliance-*`, `docs/story-1.13*` | 140+ named matches; story dirs larger overall | Feasibility, interruption, 1.13 resume evidence |
| `docs/story-1.{4–8}-*` incl. `appliance-regression/`, `vm-matrix/` | Hundreds | Historical epic evidence |
| `docs/converter-feasibility*` | — | Pre-AD-18 nested-podman failure history |
| `docs/runtime-packaging.md`, `docs/diagnostics.md` | — | **archive** appliance chapters; **rewrite** living docs |
| `_bmad-output/.../appliance-contracts-v3.md`, `vm-contracts-v2.md`, `vm-worker-architecture.md` | — | Tombstone as historical after new AD |
| Story tickets 1.13 / 1.16 + plans, walkthroughs | — | Board history |
| `AGENTS.md` AD-18 wording | — | **rewrite** when AD supersedes (policy, not delete) |

---

## 4. Keep — container path (**D**) and consumer boot (**E**)

| Path | Cat | Notes |
| --- | --- | --- |
| `hack/prototype/story117/` | D | Untracked at report time; **keep** |
| `docs/story-1.17-*` | D | Spike + memo (**keep**; memo hybrid text is superseded by product decision) |
| Story 1.17 tickets | D | **keep** |
| `hack/prototype/story117/manual/vm.yaml` | E | Consumer boot of bib PVC — **keep** |
| `test/prototype/story14/consumer.py`, `story113/boot.py` | E | Pattern **keep**; rehome before deleting parent trees |
| Story 1.4 external guest-boot ticket | E | **keep** |
| `cmd/fixture-worker/`, `internal/worker/pod.go`, kind fixture tests | — | Not appliance; **keep** until replaced |

---

## 5. Mixed — rewrite, do not wholesale-delete (**MIXED**)

| Path | Touch | Fate |
| --- | --- | --- |
| `internal/provider/provider.go` | Branches `Attempt.Appliance` / `Attempt.VM` | Rewrite worker branch to bib Pod |
| `internal/provider/{cleanup,recovery,reset,retry,diagnostics,...}.go` | Call appliance cessation | Strip appliance/VM branches |
| `internal/state/record.go` | Embeds Appliance/VM fields | New attempt schema |
| `internal/command/controller.go` | `--worker-mode=fixture\|appliance`, KVM flags | Add bib mode; drop appliance |
| `internal/protocol/outcome.go`, `internal/verify/disk.go` | Shared GPT/outcome vs VM slots | Keep helpers; drop VM/appliance slots |
| `charts/bootc-volume-populator/` | Shared install | Rewrite values/templates |
| Architecture / technical-design / PRD addendum | Still describe AD-18 as product | Rewrite after AD |
| `hack/prototype/converter-*.{sh,yaml}`, root prototype harness | Pre-AD-18 nested Podman (failed) | **Ambiguous:** archive-keep with feasibility docs **or** delete as dead experiment — **not** Story 1.17 |

---

## 6. Ambiguous decisions for the human

1. **Delete experiment code under `hack/prototype/vm` and `appliance-pull` now**, or leave until Story 1.11 refactor sweep?  
2. **Pre-AD-18 nested Podman prototype** at `hack/prototype/converter-*` — keep next to feasibility docs or delete?  
3. **Consumer boot helpers** — extract to e.g. `test/prototype/consumer/` before deleting story113/14?  
4. **When to delete A/B code** — immediately after AD story, after bib integration greens, or only in 1.11? (Recommendation: **do not delete product A until a bib worker path exists in-tree**, or kind/fixture alone will be the only conversion path.)  
5. **Retention of old attempt schemas** — if any live clusters still have appliance/VM records, deletion of `protocol`/`state` types needs a compatibility story; otherwise hard-cut is fine for prototype-only installs.

---

## 7. Recommended decision buckets (for the next party turn)

| Bucket | Action | Timing |
| --- | --- | --- |
| **Bucket 1 — Safe archive** | Leave all **C** docs/tickets/contracts | Now (no change) |
| **Bucket 2 — Dead packaging/experiments** | Delete **A** under `build/`, `hack/worker-appliance/`, `hack/prototype/vm`, `hack/prototype/appliance-pull`, payload trees | After AD + bib launcher exists **or** explicitly accept fixture-only interim |
| **Bucket 3 — Dead product runtime** | Delete `internal/appliance`, `cmd/appliance-*`, provider/state/protocol/verify appliance+vm packages | Same gate as Bucket 2 |
| **Bucket 4 — Tests** | Delete story113/14/15 + `test_*appliance*` / `test_vm_*`; rewrite story16–18 + helm render | After Bucket 3 or with it |
| **Bucket 5 — Shared rewrite** | Chart, controller flags, provider branch, AGENTS/architecture | Owned by new adopt stories (not a blind `rm`) |

---

## 8. What this report is not

- Not an architecture decision (AD still required to supersede AD-18 in the spine).  
- Not permission to delete without an explicit follow-up.  
- Not a claim that Story 1.17 is product-integrated (spike only).

Source inventory pass: explore agent + local `git ls-files` counts, 2026-12-08.

---

## 9. Decision (2026-12-08)

User **approved buckets as-is** and ordered **proceed**.

| Bucket | Action taken |
| --- | --- |
| 1 Archive | No delete of `docs/` / tickets / contracts |
| 2 Packaging/experiments | Delete in progress (fixture-only interim accepted) |
| 3 Product runtime | Delete + MIXED rewrite to fixture-only in progress |
| 4 Tests | Delete/rewrite in progress; consumer helpers rehomed |
| 5 Shared rewrite | Chart/controller/provider fixture-only now; full bib path = Stories 1.18–1.20 |
| Open Q: converter-* | Retained for now beside feasibility docs |
| Open Q: schema hard-cut | Fail-closed on old appliance/VM records acceptable for prototype |

Stories cut: **1.18** AD adopt, **1.19** bib integration, **1.20** chart SA/SCC.
