---
---

# Step 5: Present

## RULES

- NEVER auto-push.

## INSTRUCTIONS

### Mark Plan Built

Change `{plan_file}` status to `built` in the frontmatter.

### Commit and Complete

If version control is available and the tree is dirty, create a local commit with a conventional message derived from the plan title.



### Display Summary

Display a very short completion summary — one or two sentences — including:

- What changed.
- The verification and review result, including whether anything was deferred.
- The commit hash, if one was created.

Do not list changed files, repeat details from the plan, or narrate the process unless the user asks.

Offer applicable next actions in one short line: when version control and a remote are available, create a pull request (and push first if needed); use `bmad-walkthrough`; or make another change.

Workflow complete.

## On Complete

If anything appears below, follow it as the final terminal instruction before exiting; otherwise exit normally.

Final audit only; this is not the first enforcement point for tests or the no-commit rule. Verify the final unit, integration and Helm deployment evidence, the fully populated story Agent Record, the actual plan status and the synchronized sprint-status.yaml. Verify Git HEAD still equals this run's recorded starting revision and report that changes remain uncommitted for the user. If HEAD changed unexpectedly, stop and report it without resetting or rewriting history. Never turn a failed or missing gate into built/done and never commit. Summarize passed checks, blockers if any, and the files the user should review and commit.

