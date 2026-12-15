# ExecPlan 107: Route erasure chat revision to Rescue.Messaging

Status: Completed

## Purpose / Big Picture

Rescue.Messaging owns invalidating history cursors when an account with
previously authored chat starts erasure. Erasure coordinates the workflow.

## Non-Goals / Out of Scope

No case-only intake changes, message redaction, cursor policy, moderation
trigger, cleanup increments, SQL migrations, providers, pilot or deployment.

## Progress

- [x] 2026-12-15: Verify #130 and characterize real historical chat.
- [x] 2026-12-15: Verify baseline and candidate, then exact committed local gate.

## Surprises & Discoveries

A released assignee cannot read the chat. The reporter still has a legitimate
cursor for the previous history, so no authorization bypass is required.

## Decision Log

- 2026-12-15: Keep the original direct revision update behind a narrow owner
  command bound to the same intake transaction.

## Outcomes & Retrospective

Messaging now performs the exact history UPDATE within the existing intake transaction.

## Context and Orientation

[ADR 0014](../../adr/0014-backend-context-boundaries.md) assigns case
conversations and their access rules to Rescue.Messaging.

## Architecture

For each case with retained messages by the departing account, advance
chat revision after any release/hide and before Identity marks the account.

## Plan of Work

Prove current behavior on #130, move the exact UPDATE, rerun local checks.

## Concrete Steps

1. Release a real assignee who wrote a message. Capture the reporter cursor.
2. Observe the +1 before Identity from PostgreSQL, then fail the later journal.
3. Verify rollback restores cursor/session and same-key retry invalidates once.
4. Verify direct Cleanup, serializable Recovery, exact binaries and full gate.

## Validation and Acceptance

Use existing real Staff and web/mobile suites and disposable PostGIS for
Cleanup and Recovery. Compare SQL and adjacent production statements.
Run native Go, focused race and committed make pr-check.

## Risks and Mitigations

Do not simulate history with an operator role. Exercise the current
reporter's authorized poll; another independent chat is the no-touch control.

## Idempotence and Recovery

Case-only intake never performs the account chat revision change. Same-key
requests and recovery keep the existing receipt behavior and do not repeat it.

## Interfaces and Dependencies

One Messaging owner command takes the case ID and uses the same transaction.
No API, schema or runtime dependency changes.

## Artifacts and Notes

Base: f3206b5104ec8e4181ba66055b8fc5162ce8ab57 (#130).

The exact baseline and candidate passed Staff, web/mobile proof, Cleanup
and serializable Recovery in disposable PostGIS. A real reporter cursor
from after assignment release worked before and after the deliberately
late journal fault. Before Identity marking, PostgreSQL observed the
single advance on that listed case. Rollback restored the physical rows
and old cursor; successful retry made the old cursor invalid while a fresh
query retained the reporter's message. The unrelated history kept its
physical case row and cursor. Replay retained the same committed revision.
Recovery independently advanced the former participant's historical case
7→8, never changing the separate case-only intake's revision.
Native Go and focused race passed. Final committed PR checks and exact
archive binary parity use only local fixtures.
