# 125: Characterize the existing stalled-case sweep

Status: Completed

## Purpose / Big Picture
Pin the existing stalled-sweep behavior before considering any ownership change.

## Non-Goals / Out of Scope
No runtime, SQL, schema, policy, threshold, worker, provider, hosted, pilot or deployment change.

## Progress
- [x] Verify exact original production source and run the characterization on local PostGIS.
- [x] Confirm the candidate, exact preflight and unchanged runtime provenance.

## Surprises & Discoveries
The stalled sweep has its own transaction after inbox processing. It does not own or acknowledge a leased job. The absence check includes resolved tasks for the current generation and activity version.

## Decision Log
Use the real bound worker operation with synthetic PostgreSQL rows. Prove row locks explicitly, not by sleeping. Do not infer same-statement CTE visibility from a prior-statement rollback witness.

## Outcomes & Retrospective
The original PostgreSQL selector and signal path are now characterized.
No production ownership, storage or behavior moved. The first fixture run
needed the same fresh bounded cleanup context as the shared case fixture.

## Context and Orientation
Read [the bridge](../../backend-context-bridge.md), the worker's `Outbox.Stalled`, `LockStalledCases` and the reciprocal `RecordOperatorSignal`.

## Architecture
Tests and documentation only. Keep snapshots, clock, query order, task/event semantics and current deployment untouched.

## Plan of Work
Exercise threshold bands, absent or stale assignments, stable bounded selection, physical effects and all-or-nothing sweep failure.

## Concrete Steps
Run OperatorResponse and Notification against exact original production bits, then repeat on the tests-only candidate. Run native/race, exact preflight, worker smoke and production-byte provenance.

## Validation and Acceptance
A selected case gets a current-generation/version task with original activity time plus its threshold. A later signal failure restores earlier effects. A live excluded lock is skipped and becomes selectable after release.

## Risks and Mitigations
No claims about lock order inside the SQL, cross-service isolation, or exactly-equal clock instants based on a read from a different statement.

## Idempotence and Recovery
The current key rejects a duplicate, including a resolved row. A new activity version can produce a new task. Failure rolls back the sweep; there is no stalled-job receipt.

## Interfaces and Dependencies
No changes.

## Artifacts and Notes
Exact canonical baseline #148: `e0c955f183fc3a40ef3becce435b634f4fed6e2e`.
Both baseline and candidate passed real local PostGIS
`TestOperatorResponseIntegration` and `TestNotificationIntegration`.
SQL fixtures proved nondefault windows, oldest then UUID with a 16-row
batch, and skips of a held case, region and reporter. A later signal
failure observed the first physical task and staff event before rolling
back the batch; a later sweep succeeds once, without inbox or outbox
effects. Native Go 1.27.3/macOS passed 67 packages and focused race passed
five. Exact production source is identical, so the preverified exact
Linux API/worker artifacts from the same canonical tree were mounted
read-only on both runs. Exact-head `make pr-check` and a separate configured
worker smoke are local gates, not pilot or deployment evidence.
