# ExecPlan 114: Bind the departing sender outbox deletion to Cases

Status: Completed

## Purpose / Big Picture

Cases supplies the existing sender-scoped case-outbox deletion at account
cleanup batch slot 3.

## Non-Goals / Out of Scope

No authorization, retention, recovery scheduling, provider, release, schema,
case-erasure statement or other account-erasure operation changes.

## Progress

- [x] 2026-12-16: Characterize exact #137 on disposable PostgreSQL.
- [x] 2026-12-16: Bind the existing statement and retire the last exception in the bounded ledger.
- [x] 2026-12-16: Verify native/race, disposable candidate and real runtime mounts.

## Surprises & Discoveries

Account cleanup's audit scrub does not look up jobs. The account outbox DELETE
does look up sent case messages, which must still exist until slot 8.

## Decision Log

- 2026-12-16: Preserve the original statement, typed UUID, batch runner and
  savepoint; use a distinct sealed sender-scoped contribution if proven.

## Outcomes & Retrospective

Cases supplies only the original third statement. The slot-four fault
observes physical target job removal after report, audit and inbox effects,
while source message/event and peer jobs still exist. Exact rollback restores
captured tuples including xmin and commits only the original retry state.
Retry deletes the target job and retains the redacted event, third-party case,
and both peer-message and non-message job controls.

## Context and Orientation

See [existing batch evidence](../../erasure-observation-batch.md) and ADR 0014.
Exact base is 90314b9e65d420db70041afdaa5b9d8c46355f9a (#137).

## Architecture

Only the worker's account cleanup invokes this batch after the inactive-account
lock and once no unerased authored case remains. Recovery reapplies intake and
preserves the existing job path. Return no SQL or driver through business ports.

## Plan of Work

Prove the physical boundary on main, move the exact statement, then enforce
producer, wiring, exact use and unchanged original batch.

## Concrete Steps

1. Seed departing-sender and other-sender jobs on one third-party case.
2. Fault the following statement only after audit/inbox/outbox effects.
3. Check rollback, durable retry, exact outcome and negative scope control.

## Validation and Acceptance

Run real Cleanup/Recovery on baseline and candidate, exact runtime Staff/Web
smoke, native/race, archive binary comparison and committed make pr-check.

## Risks and Mitigations

Do not confuse sender selection with case ownership or event actor. No claim
of global SQL coverage.

## Idempotence and Recovery

Existing savepoint, timeout, retry and replay behavior remain unchanged.

## Interfaces and Dependencies

Use only the bounded infrastructure contribution pattern from slots 2 and 4.

## Artifacts and Notes

Original guard exception digest: 5090ff4628cfc25d321e372d545419e2875250de0ad64786c4a8c57cc587bf19.

The byte-exact SQL SHA-256 is 0c2fbd92b33ccffec387fff7d712bedec356c462b2c4ce81b5aaa48bdf5ee46b.
Substitution reconstructs the original cleanup_sql.go byte-for-byte. The
bounded Go guard reports 29 Rescue and zero foreign sites. Its separate
reciprocal registration, database-native effects and scope limits remain.

Local Go 1.27.3/macOS arm64 native and focused race passed. Baseline and
candidate ran disposable real PostGIS Cleanup and Recovery. Staff and Web
passed with read-only candidate Linux arm64 API and worker binaries.
Archived binary comparison and exact committed make pr-check are local
delivery gates, not hosted, live provider, signed pilot or deploy evidence.
