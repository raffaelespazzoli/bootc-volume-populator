# F6 / AD-10 rubric and input consistency review

Date: 2026-11-01
Verdict: PASS for the API identity decision; no blocking findings.

Reviewed the architecture spine, technical-design API identity and YAML examples, initiative adopted-decision references, and PRD API-contract open question.

- AD-10 consistently records the corrected user-selected group `bootc-volume-populator.redhat-cop.com`, kind `BootcImage`, version `v1alpha1`, plural `bootcimages`, and inherited namespaced scope.
- The derived apiVersion and CRD name agree with those inputs. The PVC reference correctly omits a version field.
- The decision has Binds, Prevents, and Rule, retains stable prior AD identifiers, and binds the independently built CRD, controller, registration, Helm, and examples.
- Existing two-field spec, same-namespace datasource reference, and original-PVC status ownership remain intact.
- Remaining schema details and compatibility/prototype gates stay open; this decision does not claim a generated or installed CRD.

Minor editorial observations: technical-design introduction repeats “while”; the report completion roadmap still says “Close F4–F6” despite F5/F6 being resolved. Neither changes the adopted contract.

Scope: documentation consistency only; no implementation or runtime validation.

Editorial follow-up: introduction simplified and report roadmap now identifies only remaining F4 contracts; F5/F6 stay resolved.
