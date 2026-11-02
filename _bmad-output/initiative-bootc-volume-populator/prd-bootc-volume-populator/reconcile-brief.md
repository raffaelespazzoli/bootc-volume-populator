# Brief reconciliation: Bootc Volume Populator

Input: `_bmad-output/initiative-bootc-volume-populator/brief-bootc-volume-populator/brief-bootc-volume-populator.md`

Compared with the PRD draft and its addendum on 2026-10-27.

## Covered

- The core user outcome is retained: provide a Bootc image reference and get a persistent, bootable PVC consumed through an existing OpenShift Virtualization workflow.
- The separate manual conversion/artifact handoff problem is reflected in the vision.
- User groups, Helm installation, Kubernetes-native source/populator behavior, status/events, least privilege, and the v1 scope boundary are represented.
- VM creation/launch, OpenShift Virtualization installation, non-Bootc conversion, and general-purpose image building remain out of scope.
- The brief's unresolved target version, registry credentials, architecture/compatibility, and storage details appear as assumptions or open questions.
- The brief's QCOW2 assumption is explicitly exposed as an open decision alongside the user's later request for raw output.

## Gaps or intent that could be made more explicit

1. **Prototype sequencing:** The brief recommends prototyping bcvk first because its `to-disk` flow appears closest to the need, while explicitly withholding production approval until a privilege and storage proof of concept passes. The addendum covers bcvk and the uncertainty, but does not preserve the brief's “prototype bcvk first” recommendation. The current research implication instead says Image Builder has the clearest documented raw output; these are different decision criteria and should remain visibly distinct if the team wants to choose a prototype candidate.
2. **OpenShift 4.20 integration rationale:** The brief identifies `dataSourceRef` as the expected source interface and says OpenShift 4.20 enables volume population by default and includes a validator but no populator implementation; earlier releases differ. The PRD keeps the 4.20+ version assumption and leaves API fields open, but it does not retain this compatibility rationale. The addendum could carry it for architecture planning.
3. **Chart registration behavior:** The brief's success criteria call out that Helm installation registers the data source and populator components. FR-11 covers Helm install/configure/upgrade/uninstall, but its testable consequences do not explicitly require registration/availability of the source API and populator components after install.
4. **Internal evaluation horizon:** The brief says the artifact is for internal evaluation and implementation planning rather than public launch or commercial positioning. The user confirmed “internal project,” and the PRD frames the document for project/downstream planning, but that release horizon is not stated as an assumption or scope boundary.

## Reconciliation notes

- Do not silently restore the brief's QCOW2 assumption: the user specifically requested raw output, and the PRD appropriately leaves raw-only versus raw/QCOW2 unresolved pending confirmation.
- The brief's initial bcvk direction was explicitly a prototype recommendation, not an architecture commitment. The PRD's open conversion-engine question is consistent with that caveat; the recommendation itself is the missing detail noted above.
- The broad adoption goal is retained, but its target, pilot cohort, and measurement period still need the user/project owner's response to the pending success-metrics question.
