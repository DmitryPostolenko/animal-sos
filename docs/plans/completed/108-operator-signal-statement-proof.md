# ExecPlan 108: Characterize the mixed operator-signal statement

Status: Completed

## Purpose / Big Picture

Prove the existing task, event and private inbox behavior before changing any
ownership. This plan changes only tests and documentation.

## Non-Goals / Out of Scope

No implementation split, migrations, query updates, ownership exceptions,
timing, case locks, provider access, deployment or pilot.

## Progress

- [x] 2026-12-15: Verify and isolate exact #131.
- [x] 2026-12-15: Run real baseline and candidate and verify the exact commit.

## Surprises & Discoveries

An earlier test fails at task insertion. It cannot establish the boundary
after task and event have been supplied to the reporter inbox insert.

## Decision Log

- 2026-12-15: Test event identity through a scoped synthetic trigger and the
  INSERT's own NEW row. Do not assume sibling CTE rows are visible via SELECT.

## Outcomes & Retrospective

The entire production statement stays in place and its late inbox boundary is verified.

## Context and Orientation

[RecordOperatorSignal](../../../backend/db/queries/case_response.sql)
is invoked within the current transaction and case fence. The task conflict
key includes the case, generation, kind and, for stalled, activity version.

## Architecture

The task returns case/kind to the event INSERT. The event uses the statement
clock and returns its ID to the conditional reporter inbox INSERT.
Only no_candidates and no_response produce the private reporter notice.
A stalled task still has a staff event without an inbox row.

## Plan of Work

Characterize a late inbox error on the real paused-candidate deadline and
a real conflicting task key on a retained-candidate deadline.

## Concrete Steps

1. Preserve the actual live child lease and original observation.
2. Fail at the inbox boundary after checking the returned event identity.
3. Confirm no persisted signal/observation/ack effects and retry that lease.
4. Verify conflict and stalled branches, then run unchanged runtime gates.

## Validation and Acceptance

Use real disposable PostGIS OperatorResponse and Notification suites on
the exact baseline and candidate, native Go, focused race, exact final
binary parity, and committed make pr-check.

## Risks and Mitigations

Never infer a returned event from an ordinary SELECT inside its sibling CTE.
Use synthetic payloads only and verify persisted physical rows after failure.

## Idempotence and Recovery

A failed attempt leaves its original lease active. Retry emits one signal.
A spent lease is a no-op. An existing task key suppresses derived effects.

## Interfaces and Dependencies

None. No production behavior or dependency changes.

## Artifacts and Notes

Base: ab7ea8e41cc29d4fa6e0d22e89d4280e2d7ae1e6 (#131).

Both exact #131 and candidate passed OperatorResponse and Notification
against disposable PostGIS. A test-only event trigger substituted a
unique ID for the failed attempt; the targeted inbox BEFORE INSERT
observed that exact RETURNING value, the intended recipient and the
previous statement's already-written observation, then raised a distinct
error. After rollback, the physical task, event and inbox were absent,
the previous observation retained its exact tuple version and the full
live job row was unchanged. Same-token retry committed one linked signal,
used the common statement clock for task and event, and acknowledged;
another delivery with the spent token rewrote nothing.

If a conflicting task is visible during the earlier job read, the worker
already suppresses signal evaluation. To exercise the actual SQL conflict
instead, the synthetic outer BEFORE task trigger inserted the exact key
after that fenced read. The original insert then hit real ON CONFLICT;
the competing row remained and no event or inbox was produced. The real
stalled scan produced one staff event and no inbox. Native 65-package and
focused race checks passed. Exact committed PR check and archived binary
parity use only the local fixture and unchanged production code.
