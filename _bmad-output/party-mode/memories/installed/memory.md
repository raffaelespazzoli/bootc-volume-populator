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
