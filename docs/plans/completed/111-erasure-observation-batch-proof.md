# ExecPlan 111: Characterize case observation deletion in the erasure batch

Status: Completed

## Purpose / Big Picture

Make the existing observation deletion's real rollback boundary observable
before considering any source ownership move.

## Non-Goals / Out of Scope

No production SQL, triggers, migrations, runtime design, exception ledger,
provider, pilot or deployment changes.

## Progress

- [x] 2026-12-15: Verify exact #134 and identify the shared batch order.
- [x] 2026-12-15: Verify both real transaction routes and the exact committed gate.

## Surprises & Discoveries

Observation DELETE is the fourth queued statement. A real case_follows
row provides the fifth statement's precise failure point.

## Decision Log

- 2026-12-15: Use the same target-only, test-only trigger in each route
  and assert the actual PostgreSQL error after its order checks.

## Outcomes & Retrospective

Both original PostgreSQL transaction boundaries were verified without changing the batch.

## Context and Orientation

See [the batch boundary evidence](../../erasure-observation-batch.md) for exact
positions, known limits and the current guarded ownership exception.

## Architecture

Both routes call the same SendBatch; Cleanup owns a savepoint and durable
retry, whereas case retention owns one ordinary transaction.

## Plan of Work

Seed physical observation, event, outbox, follow, task, linked audit
and report rows for a target and an independent control. Witness the
late mutation, force failure, then retry each existing route.

## Concrete Steps

1. Lock and mark a real cleanup target, and prepare an eligible retention case.
2. Observe ordinal five after the original report and case audit scrubs.
3. Compare physical row snapshots and the caller-specific outcome.
4. Remove the fault, retry, and verify unchanged unrelated rows.
5. Run exact disposable and local committed checks.

## Validation and Acceptance

Disposably run DeletionCleanupIntegration and serializable Recovery,
native Go and focused race, exact make pr-check and archived binary parity.

## Risks and Mitigations

Do not equate an empty projected view with physical deletion. Use recent
audit records so ordinary audit pruning does not remove the witness first.

## Idempotence and Recovery

Both callers retain original retry and transaction semantics.
No migration or repair required to undo this test and documentation slice.

## Interfaces and Dependencies

None. Production SQL, generated artifacts and ownership guards stay byte-identical.

## Artifacts and Notes

Base: e85ace40ac77ec3a19f5b58bc9a76b780c0a6086 (#134).

Exact #134 and candidate passed DeletionCleanupIntegration and the
serializable Recovery suite on disposable PostGIS. The test-only BEFORE
follow DELETE asserted the exact observation absence, prior audit/report
scrubs, outbox/inbox absence, later untouched case/event skeleton and
caller timeouts, then raised its distinct SQLSTATE. Physical observations,
jobs, audit reasons, tasks, follow rows and event data rolled back.
Cleanup retained its one durable failed attempt and five-second retry;
retention used an ordinary transaction and created no job. Both retries
left the intended redacted skeleton and untouched unrelated tuple data.
Native Go and focused race passed. Exact committed PR and archived
runtime binary checks were run locally without changing production.
