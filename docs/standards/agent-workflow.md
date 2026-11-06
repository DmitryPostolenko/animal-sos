# Workflow and Git

## Process selection

The default is AGENTS.md → applicable standards → short ExecPlan.
Use the full SDD or Superpowers process only when explicitly selected.
Apply supporting debugging and review skills as appropriate. Do not change
global skills, model settings or the neighboring PrioPick repository.

Carry authorized work through verification. Clarify only material changes to
scope, the product or data. Do not ask again for permission already granted.

## Git

The owner created the private repository through GitHub CLI with an initial
README. All later changes go through a separate branch and PR. Direct pushes to
main and history rewrites are prohibited in the normal workflow. The owner
authorized a one-time English history cleanup on 2026-11-06; its scope is
documented in ExecPlan 005.
Do not use `codex` in branch names, commit messages or PR metadata. Use conventional
subjects. Select one ExecPlan per PR and preserve existing unrelated files.

## Delivery skill

When exec-plan-to-merge is explicitly selected, read the available SKILL.md and
follow its current procedure: branch → validation → commit/push → PR → review → merge.
This document does not replace the skill or shorten its review gates.

- Repeat self-review at the current head after each push.
- Read fresh unresolved, non-outdated threads and inline review comments.
- Fix actual defects and resolve threads only after verifying the fix.
- If the selected workflow requires two waits of 3–5 minutes, complete both.
- An empty thread list does not complete review while the reviewer session is active.
- Do not run additional external review systems outside the selected workflow.
- Record quota, permission or reviewer availability limits from the actual response.
- Immediately before merging, refresh the thread-aware snapshot after all waits and retries.
- After merging, verify remote main, the local fast-forward and clean status.

## Environment

The bootstrap did not copy PrioPick commands or scripts/with-dev-env.sh because
the local toolchain had yet to be selected. Do not install dependencies or
change the global environment solely to write documentation. Start with an
inventory and compatibility matrix.

## Authorization and release

The 2026-11-06 request authorizes the private GitHub repository, adaptation of
technical documents and pushes. A later owner request on 2026-11-06 authorized
P0 execution, including parallel agents with clean context under root
orchestration. Each agent gets a distinct set of files. Git and build
orchestration and final verification remain with root. Work proceeds without
external keys for now. Paid resources, production deployment, publication, real
payments and outgoing notifications require separate authorization under the specification.
