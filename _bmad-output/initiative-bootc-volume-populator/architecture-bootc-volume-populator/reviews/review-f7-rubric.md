# F7 lifecycle decision rubric review

Date: 2026-11-01

Scope: AD-11 and its interactions with AD-4, AD-8 and AD-9; technical design lifecycle/security sections; initiative and PRD adopted lifecycle notes. Document review only, not runtime validation.

Verdict: no blocking consistency findings in this update.

- User choices are faithfully recorded: controller replacement adopts workers; normal uninstall retains runtime resources; interrupted PV handoff and retained credential copies are accepted risks; selected Helm packaging defaults govern CRD lifecycle.
- AD-4 explicitly makes controller uninstallation an exception to immediate cleanup. Technical design repeats the exception beside the normal cleanup contract; initiative and PRD lifecycle notes carry it forward. Cleanup remains obligatory once an authorized controller and functioning API are available.
- AD-11 preserves AD-8 worker completion and AD-9 expected-PV binding requirements. Controller replacement does not independently trigger a new conversion attempt.
- Failure diagnostics are bounded and sanitized; unavailable or unsafe logs do not prevent safe failure reporting. No semantic log protocol is introduced.
- Stable installation/request/attempt markers support recovery without Deployment-triggered garbage collection. Relationship checks prevent treating labels alone as authorization; unrelated resources and completed output remain protected.
- Installation identity configuration, marker keys, concrete Helm CRD behavior and recovery checks are explicitly deferred implementation obligations. The design does not claim those mechanisms or target-cluster tests already exist.

Follow-through: validate upgrade adoption, uninstall retention and reinstall cleanup on the supported cluster, including missing original inputs and unavailable worker logs. Keep the architecture draft while the existing converter/security gates remain open.
