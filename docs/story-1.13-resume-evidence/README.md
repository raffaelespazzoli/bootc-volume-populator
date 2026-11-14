# Story 1.13 resumed target evidence

These are sanitized records from the continuing etl7 acceptance run after host
reboot cleared the earlier `/tmp` evidence. They do not replace or erase failed
commands or claim that missing snapshots were recovered.

- `reboot-inspection.json` records exact retained diagnostic requests and their
  protected completion results.
- `story113-review-diag3-*/recovery-result.json` records consumer boot and cessation
  for those preserved outputs; the full diagnostic gap remains explicit.
- `post-review-immediate-recovery.json` rechecks the two earlier post-review
  Immediate results. Their previously observed full audit passes were not rerun.
- `diag4-positive-results.json` records full diagnostic audits of
  fresh WFFC cases, including guest measurements and consumer results.
- `resumed-matrix-result.json` assembles the passed rows and
  rejection cases; `restoration.json` records candidate restoration.
- `coexistence-result.json` and `coexistence-restoration.json`
  record the final retained-runtime acceptance and restoration checks.

Scripts here are one-run acceptance orchestration, not product entry points.
They create named test resources and are not safe to rerun blindly. Read their
journals and retained object identities before resuming. The first orchestration
attempts failed before cluster creation because `inspect.py` shadowed Python's
standard library; it was renamed to `inspect-retained.py`. Those failed logs are
preserved.

Larger API snapshots and console evidence are saved under the ignored, persistent
workspace directory `bin/story113-resume/`. No credentials or user disk contents
are included. The main acceptance index and evidence narrative remain the summary
authority; no `result.json` is inferred from logs or resource disappearance.
