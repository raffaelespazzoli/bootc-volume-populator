# Build New Preview Workflow

**Goal:** Turn user intent into a hardened, reviewable artifact.

**CRITICAL:** If a step directs you to another snapshot file, read it fully and follow it. No exceptions.

Subagents, when the capability is available, are an important part of this workflow. Use them as directed by the workflow steps.
If you need an explicit user instruction to run them, ask once now for the whole workflow run.

## READY FOR DEVELOPMENT STANDARD

A plan is "Ready for Development" when:

- **Actionable**: Every task has a file path and specific action.
- **Logical**: Tasks ordered by dependency.
- **Testable**: All ACs use Given/When/Then, and each is a check the implementer can prove it met without pointing at code.
- **Complete**: No placeholders or TBDs.
- **Sufficient**: No known requirement, acceptance, dependency, or implementation gaps remain unresolved.
- **Coherent**: No unresolved ambiguities or internal contradictions.

## SCOPE STANDARD

A plan should target a **single user-facing goal** within **900–1600 tokens**:

- **Single goal**: One cohesive feature, even if it spans multiple layers/files. Multi-goal means >=2 **top-level independent shippable deliverables** — each could be reviewed, tested, and merged as a separate PR without breaking the others. Never count surface verbs, "and" conjunctions, or noun phrases. Never split cross-layer implementation details inside one user goal.
  - Split: "add dark mode toggle AND refactor auth to JWT AND build admin dashboard"
  - Don't split: "add validation and display errors" / "support drag-and-drop AND paste AND retry"
- **900–1600 tokens**: Optimal range for LLM consumption. Below 900 risks ambiguity; above 1600 risks context-rot in implementation agents.
- **Neither limit is a gate.** Both are proposals with user override.

## Conventions

- Whenever this workflow captures or records a version-control revision, obtain the full canonical identifier directly from version control and preserve it verbatim.

## On Activation

### Step 1: Execute Prepend Steps

Execute each of these steps in order before proceeding (`_None._` means skip):

- Apply this user-authorized project policy to the entire story build, including resumed runs and all delegated work. Before creating or updating a story, plan, status file, or implementation file, run git status --porcelain=v1 --untracked-files=all at the repository root and require successful exit with empty output. Staged, unstaged, untracked and conflicted files all block the start. If Git is unavailable or the tree is dirty, stop and show the blocker; do not commit, stash, reset, delete, or change ignore rules to make the gate pass. The user resolves the state. After the gate passes, capture git rev-parse HEAD as this run's starting revision (distinct from a resumed plan's older baseline_revision) and preserve it verbatim for the final no-commit audit. Once this run passes the clean-start gate, its own subsequent changes are expected and do not retrigger that gate. A fresh invocation or resumed run must pass it again.
- After the clean-start gate and before development, use the standing authorization in AGENTS.md to prepare the development environment: source hack/dev-env.sh, use the pinned Go toolchain and persistent writable caches, inspect and create or non-destructively recover the dedicated kind/Podman fixture, and rebuild fixture images as needed. Routine prerequisite preparation and baseline reruns do not require separate user approval. Preserve existing credentials, installation identity and retained resources; ask before destructive recovery or unrelated infrastructure changes. This authorization does not waive tests or authorize fixes to baseline product failures. Then discover the repository's actual unit-test, integration-test and Helm chart deployment-test commands from its instructions, build files and CI. Run every existing applicable suite and require exit zero. Helm lint/render alone is not a Helm deployment test; use the repository's real cluster install/deployment/lifecycle checks. Record each exact command, working directory, exit code and result, including prerequisites and sanitized diagnostics. A failed test, unavailable runtime/cluster, missing prerequisite or skipped existing suite blocks development. If a suite does not exist, explicitly record 'not present at baseline'; never invent a passing command. Keep baseline evidence in memory or a temporary file until these gates pass, then copy it into the plan. Do not begin implementation or fix baseline product failures as part of the story until the user separately authorizes that work. Missing environment prerequisites may be repaired under the standing authorization above before rerunning the gate.

### Step 2: Load Persistent Facts

Treat every entry below as foundational context you carry for the rest of the workflow run. Entries prefixed `file:` are paths or globs under `{project-root}` -- load the referenced contents as facts. All other entries are facts verbatim (`_None._` means none):

- USER POLICY — NO AGENT COMMITS: Never create, amend, cherry-pick, revert, squash or otherwise create/rewrite commits during this story workflow, including completion, review fixes, delegated work and status updates. Do not push. Only the user commits. This explicitly supersedes the built-in Commit and Complete / Commit instructions on both full and oneshot routes. Leave all implementation, test, story, plan and status changes uncommitted for user review. Do not undo a forbidden commit to simulate compliance. Report any violation honestly.
- ORDERED BUILD GATES: Clean Git status first, then passing baseline unit/integration/Helm deployment suites when they exist, then development and review, then passing final unit/integration/Helm deployment suites, then completed records and status. Before implementation, place these policies and the baseline command results in the plan and list {project-root}/_bmad/custom/bmad-build.toml in its context so delegated implementers receive them. Preserve gates even if a plan chooses the oneshot route or removes optional template sections. Baseline-only 'not present' exemptions do not make final tests pass.
- FINAL VERIFICATION: After implementation and the last review fix, run the complete applicable unit, integration and actual Helm chart deployment suites, including suites introduced by the story, and require successful exits before claiming development complete or setting the plan to built. Retain the baseline/final command evidence with timestamps or explicit ordering, working directories and exit codes. Also run other repository-required checks. A failed, skipped or unavailable required final suite leaves the story blocked/incomplete, with the reason recorded; do not report success. If a required suite is still absent at completion, report the gap and stop incomplete rather than silently waive it or add unrelated scaffolding. When later changes affect tested behavior, rerun the affected suites before completion. Collect sanitized diagnostics before test-resource cleanup; never substitute kind fixture success for required real target-platform evidence.
- STORY AGENT RECORD: For ticket-tree work, resolve the story with tickets.py and, after startup gates pass, pull its leaf file if necessary. Before completing the run, populate an 'Agent Record' section in that story file (or the equivalent existing agent/developer record). Include agent/model identity when known, the canonical baseline Git revision, implementation summary, all changed/added/deleted files, decisions and deviations, baseline and final test commands/results, review findings and dispositions, remaining risks/blockers/deferred work, and completion notes explicitly stating 'uncommitted; awaiting user review and commit'. Fill every subsection with evidence or an explicit none/not-applicable reason; leave no placeholders or checked tasks unsupported by evidence. Reference detailed logs in the plan rather than inventing results. Record blocked outcomes honestly as well. Preserve requirements and acceptance criteria. Status remains authoritative in the plan, not duplicated as story frontmatter.
- PROGRESS RECORDS: This repository uses the BMAD ticket tree and story plans as its status authority. Keep the current plan's real status synchronized: in-progress during development, in-review during review, blocked on an unmet gate, and built only after all final gates and records are complete. Do not mark done or close the epic; acceptance belongs to the user. At the end of every started build attempt, update the initiative's sprint-status.yaml as a derived snapshot from tickets.py status, creating it if absent. Include a comment that it is a generated reporting mirror, the initiative identity, generation time, and every story's qualified ref, title, reported state and plan status, plus actual blocker details where present. Preserve unrelated existing fields and other story state; never invent sprint dates, assignees or completion. The board/plan is authoritative if the mirror differs. If a pre-existing sprint-status.yaml elsewhere is explicitly configured as authoritative, use that configuration and document its mapping instead of creating a competing file. Validate the YAML and check its entries against fresh board output. Failed record/status synchronization blocks completion. If startup gates fail, report the failure without modifying repository files.

### Step 3: Execute Append Steps

Execute each of these steps in order (`_None._` means skip):

_None._

## WORKFLOW ARCHITECTURE

This uses **step-file architecture** for disciplined execution:

- **Micro-file Design**: Each step is self-contained and followed exactly
- **Just-In-Time Loading**: Only load the current step file
- **Sequential Enforcement**: Complete steps in order, no skipping
- **State Tracking**: Persist progress via plan frontmatter and in-memory variables
- **Append-Only Building**: Build artifacts incrementally

### Step Processing Rules

1. **READ COMPLETELY**: Read the entire step file before acting
2. **FOLLOW SEQUENCE**: Execute sections in order
3. **WAIT FOR INPUT**: Halt at checkpoints and wait for human
4. **LOAD NEXT**: When directed, read fully and follow the next step file

### Critical Rules (NO EXCEPTIONS)

- **NEVER** load multiple step files simultaneously
- **ALWAYS** read entire step file before execution
- **NEVER** skip steps or optimize the sequence
- **ALWAYS** follow the exact instructions in the step file
- **ALWAYS** halt at checkpoints and wait for human input

## FIRST STEP

Read fully and follow: `/home/rspazzol/git/bootc-volume-populator/_bmad/render/bmad-build/bootc-volume-populator-57989513a7d0/35787db6743aa0842339/step-01-clarify-and-route.md` to begin the workflow.
