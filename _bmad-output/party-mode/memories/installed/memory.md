---
topic: Bootc Volume Populator deferred architecture decisions
updated: 2026-10-27T15:00
---


- (dynamic) The user is discussing deferred architecture decisions for bootc-volume-populator. They chose lib-volume-populator provider callbacks with a separate conversion pod because the controller and PVC may be in different namespaces. Winston and Vex open by disputing namespace boundaries and credential scope; Boundary keeps retry and deletion identity in view.
- (moment) The user reframed the converter debate: understand the pipeline and use current Image Builder as the concrete executable example, potentially proving converter and PVC namespace topology together. The room now separates a chosen prototype executable from an approved production converter.
- (dynamic) User wants RWX admission + gated loglevel=debug (raw guest logs, accept credential risk). Asking one-shot impl vs story planning after etl7 Fedora planning failures and diagnosticWriter filter discovery.
- (moment) User clarified product should be volume-agnostic; tests may assume Trident. Asked whether story 1.8 covers RWX (it does not) and for every production storage assumption.
- (outcome) Sofia added Stories 1.15 (RWX + storage-agnostic) and 1.16 (gated logLevel debug) after 1.14 before 1.9; no multi-class matrix.
- (dynamic by bmad-agent-architect) User proposes FlightCtl-style privileged nested bootc-image-builder in controller namespace instead of AD-18 VM; claims privilege ban is tenant-only and wants rule rewrite if needed; wants immediate spike vs story.
- (outcome) User directed: cut spike story for privileged controller-ns bootc-image-builder→raw PVC, and rewrite privilege rule as tenant-forbidden / controller-ns allowed with named blast radius.
- (outcome) Cut Story 1.17 spike (privileged controller-ns bootc-image-builder→raw PVC). Amended AD-4/AGENTS/tech-design: privilege ban is tenant+controller; measured elevation OK for controller-ns workers. AD-18 not retired pending spike memo.
- (moment) User paused party to commit Story 1.17 + AD-4 privilege amendment before planning the spike.
- (outcome) Committed 3b26d03: story 1.16 logLevel + story 1.17 spike/AD-4 privilege amendment. fedora-image-test.yaml left untracked. Ready to plan 1.17.
- (moment) Story 1.17 plan ready for approval: FlightCtl-style bootc-image-builder --type raw to FS PVC on etl7; privilege ladder; decision memo; no controller integration.
- (outcome) User approved Story 1.17 frozen plan; implementation starting.
- (outcome) Story 1.17 spike: etl7 raw PVC success with privileged-only (no hostPath); tenant linux-bridge SCC residual risk; decision memo hybrid. Uncommitted.
- (dynamic) User wants full project conversion to container-only (no virtual appliance) after 1.17 proved bib→raw PVC; room opening on keep/change/add story triage vs AD-18 retirement
- (moment by bmad-agent-po) Sofia framed keep vs retire: 1.1/1.3/1.5–1.8/1.14–1.15 keep; 1.13/1.16 appliance-shaped; 1.17 becomes conversion proof; missing AD+SCC+worker+rewire 1.9–1.12
- (outcome) User ordered full adopt of container-only worker path; dismissed tenant-SCC objection as baseless because privileged workers run only in operator namespace
- (dynamic by bmad-tea) Murat still drawing a line between product placement (operator ns) and cluster residual (linux-bridge admitting tenant privileged creates)
- (outcome) User ordered: board cuts on existing stories first, then add new stories (1.18+)
- (outcome by bmad-agent-po) Cuts landed: 1.9–1.12 rewritten for container worker; 1.13/1.14-appliance/1.16 historical; 1.17 foundation; new stories still pending
- (dynamic) User asked for inventory report of virtual-appliance-related files with no reason to exist under container adopt; decide after report
- (moment by bmad-agent-architect) Appliance surface report filed: ~85 A + ~70 B delete candidates; 400+ C archive; MIXED rewrite; gate deletes until bib worker exists
- (outcome) User approved appliance inventory buckets as-is and ordered proceed: cut adopt stories, then remove dead surface with fixture-only interim until bib lands
- (outcome by bmad-agent-po) Cut 1.18 AD adopt, 1.19 bib integration, 1.20 chart SA/SCC; 1.9 after includes them; inventory cleanup running fixture-only interim
- (outcome) Appliance surface removed under fixture-only interim; go test ./... and helm render exit 0 after finishing dangling test fixes
- (dynamic) User asking whether controller already deploys bib converter pod; answer is fixture-only interim, 1.19 not done
- (outcome) User ordered: move story117 harness into main project; build only controller+converter images; rewire controller to launch converter
- (dynamic) User opened a deep dive on the AD-14 request-state ConfigMap: what's in request.json, which statuses are tracked, and why PVC annotations aren't enough.
- (moment) User asked when request ConfigMap is deleted and why failed tenant PVCs stick on populate-target-protection; room tying that to AD-16 library finalizer retain vs ConfigMap Retire gate.
