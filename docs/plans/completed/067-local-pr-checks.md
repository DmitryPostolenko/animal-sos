# ASOS-070 — Local pull request checks

Status: Completed

## Purpose / Big Picture

Catch regressions in pilot work before pushing a branch. Run a short local suite on the exact committed revision. Give developers an explicit command and integrate it with the existing optional hooks.

## Non-Goals / Out of Scope

No hosted CI changes, repository settings, installed hooks, external keys, deployment or production data. The full integration, iOS, load, recovery and signed candidate checks remain separate.

## Progress

- [x] 2026-12-13 — Inspected the existing Make targets and hook installer on 0d75acd.
- [x] 2026-12-13 — Wired committed snapshots to the Docker and mobile checks.
- [x] 2026-12-13 — Verified successful and failing local workflows and cleanup.

## Surprises & Discoveries

Bash 5.2 unwinds function-local variables before a failing subshell's exit trap.
The original failure test passed on macOS Bash 3.2 and left a snapshot on
Linux Bash 5.2. Keep the path in the subshell until the exit trap has run.

A pre-commit hook checks staged content. A push can target a different revision and the checkout can contain unrelated edits.

## Decision Log

2026-12-13 — Use a pre-push hook behind the existing local installation path. Run the same command directly without installation. Compare mobile paths with the branch base and include mobile if the base is unavailable.

## Outcomes & Retrospective

The [local pull request command](../../standards/testing.md#local-pull-request-checks) passed on the implementation commit with mobile checks selected. A temporary bare receiver rejected the broken branch even when an uncommitted fix was present. Existing Git settings and hosted workflow triggers were left unchanged.

## Context and Orientation

ASOS-069 supplies concurrency regressions. See Makefile, .githooks, scripts/install-hooks.sh and infra/compose.dev.yaml. Planned files include scripts/pr-check.sh, .githooks/pre-push and scripts/test-pr-check.sh.

## Architecture

Separate Git revision selection and snapshotting from checks. The local suite runs on a disposable copy without user edits or local settings. Keep PostGIS isolated from the development stack.

## Plan of Work

Select the pushed revision, run whitespace, Go lint and tests, contract, SQL binding drift, migration replay and admin checks, then shared tests and debug assembly for mobile changes. Test deletion and multiple refs, missing bases, failures and a dirty checkout.

## Concrete Steps

Exercise the new make pr-check and make test-pr-check targets after wiring. Run make shell-check and make secret-check plus git diff --check. Compare the manual Actions trigger before and after.

## Validation and Acceptance

An invalid pushed revision must fail even when the working copy is fixed. Uncommitted work cannot contaminate a good commit. A branch changing mobile must run the Android tasks. Database volumes and temporary snapshots must not persist after success or failure.

## Risks and Mitigations

Do not use a shared Compose project for migration checks. Keep cleanup restricted to temporary resources. Avoid repeated work for the same commit in a multi-ref push.

## Idempotence and Recovery

Rerun the command from a local branch. Use the existing hook opt-out or revert this change to remove the new checks. No migration is applied to a user database.

## Interfaces and Dependencies

Use existing Git, Make, Bash, Docker Compose, Android SDK and project JDK. No product route, access, schema or runtime change.

## Artifacts and Notes

On macOS arm64, `PR_BASE=2b5ebfb make pr-check` checked committed revision
0b33ebf in a clean linked checkout. The base included ASOS-069 mobile changes.
Migration coverage, replay and atomic failure, Go lint and tests, OpenAPI, sqlc,
admin typecheck, build and 29 tests passed. Gradle ran the runtime lock check,
host tests and debug assembly. There was no hosted run.

`make test-pr-check` passed with a stand-in suite and a real local Git receiver.
The expanded failure checks passed on macOS Bash 3.2.57 and Linux Bash
5.2.15 in Docker, including failed Git object lookup and paths with spaces.
A separate Docker run with an unregistered migration in a disposable source
copy failed on version coverage as expected. No project containers or volumes
remained after the successful or rejected run. ShellCheck passed. The local
hook depends on installation and is not hosted branch protection.
