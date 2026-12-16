# ExecPlan 119: Introduce the first Rescue composition boundary

Status: Completed

## Purpose / Big Picture

Move the existing conversation construction into a direct Rescue wiring
package and record what still prevents independent context storage.

## Non-Goals / Out of Scope

No folder migration, wire or SQL changes, Staff access changes, new database,
internal network, provider, deployment or signed pilot.

## Progress

- [x] 2026-12-16: Verify exact #142 conversation behavior and existing imports.
- [x] 2026-12-16: Bind only the conversation assembly under Rescue.
- [x] 2026-12-16: Verify real candidate, executable baseline, native and race.

## Surprises & Discoveries

No new business implementation was needed. The existing Cases and
Messaging roots already expose enough to consolidate their local assembly.

## Decision Log

- 2026-12-16: The first slice takes one real conversation composition,
  not an umbrella rename or a new generic context facade.

## Outcomes & Retrospective

The API hands only the existing conversation construction to direct
Rescue wiring, with the same config, account binder and pool. Exact
#142/candidate compiled APIs both demonstrated the original Case lock,
one message/event/outbox/receipt unit and replay, plus the existing
outbox rollback, participant grants and scoped Staff audit rollback.
The checked import inventory grew by four intentional construction edges;
the adjacent data couplings and next claim gate are documented.

## Context and Orientation

ADR 0014 and ExecPlan 081 define the target. Exact base is
e7dce4fe8f1bcb8e2bd9005d491cfc437c0301a2 (#142).

## Architecture

Conversation construction lives in Rescue assembly. Participants supplies a
typed active-account binder; Cases supplies its existing case lock. The
existing Messaging use case, Case lock and PostgreSQL unit remain unchanged.

## Plan of Work

Reprove exact current behavior, move only one composition, pin observable
import/constructor boundaries, and record the next gated steps.

## Concrete Steps

1. Test the actual API blocked by the original Case lock and replay.
2. Move only the conversation constructor, keeping its errors and order.
3. Guard direct Rescue assembly and cross-capability dependency baseline.

## Validation and Acceptance

Actual compiled baseline/candidate APIs, message and scoped Staff history
cohorts, exact archived binary parity, native/race, committed make pr-check.

## Risks and Mitigations

No exported alternate driver or business contract, no query or registration
order change, and no new cross-context implementation imports.

## Idempotence and Recovery

Original idempotent receipt, grants and rollback remain. Revert the
constructor arrangement without migrating state.

## Interfaces and Dependencies

Rescue wiring is direct, imports only the two same-context assembly roots
and the injected Participants contract, and is not a general facade.

## Artifacts and Notes

See the [bridge](../../backend-context-bridge.md) and [exact import baseline](../../../backend/internal/architecture/testdata/context-dependencies.md).
Exact baseline and candidate were built against local synthetic PostGIS and
Mailpit, with no push/provider or hosted operations. The actual configured
Linux arm64 runtime reported its read-only mounts and passed the same
TestCaseMessagesIntegration suite. Native 67 and focused race 12 passed on
Go 1.27.3/macOS arm64. Exact archive parity and committed make pr-check are
local delivery checks; no separate database or pilot claim is made.
