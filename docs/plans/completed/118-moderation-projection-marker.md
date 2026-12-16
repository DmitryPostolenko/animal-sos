# ExecPlan 118: Bind the delivered marker to Moderation

Status: Completed

## Purpose / Big Picture

Moderation supplies the exact delivered marker write. Delivery still selects
the pending rows, supplies the inbox insert and runs the original statement.

## Non-Goals / Out of Scope

No snapshot or lock-order split, separate database, recipient access policy,
push/retention changes, schema, provider, deployment or signed pilot.

## Progress

- [x] 2026-12-16: Verify exact #141 with the four real PostgreSQL witnesses.
- [x] 2026-12-16: Bind only the fixed marker and verify real compiled worker composition.
- [x] 2026-12-16: Verify local native/race, real database and runtime smoke.

## Surprises & Discoveries

None beyond ExecPlan 117's PostgreSQL observations: same-statement activity
filter and conflict advancement remain intentional legacy behavior.

## Decision Log

- 2026-12-16: Move only the owned UPDATE source. Pending eligibility and
  locks remain in Delivery as explicitly registered joint operation debt.

## Outcomes & Retrospective

Both exact baseline and candidate passed all four synthetic PostgreSQL
cohorts, including actual locked polls and the suspension snapshot. The
configured worker independently projected a real warning and advanced its
marker; it did not rely on a manual poll or external delivery provider.

## Context and Orientation

[Moderation projection boundary](../../moderation-projection-boundary.md)
describes the original behavior. Exact base is
cf4faba18358230697bf9b8eac17bcdcf93fb3a8 (#141).

## Architecture

Moderation supplies a sealed immutable suffix through application
composition. Only the existing Delivery PostgreSQL adapter assembles it
with the exact original pending and INSERT prefix. Execute once on the
same pool and return the same marker count.

## Plan of Work

Reprove the baseline, transfer the literal, and run equal PostgreSQL and
worker evidence. Pin exact prefix, trusted assembly, owner references and
composed statement bytes.

## Concrete Steps

1. Verify the exact original SQL and four synthetic witnesses.
2. Add the owner factory and wire it at the configured Delivery worker.
3. Re-run four PostgreSQL probes and an actual worker process smoke.
4. Verify exact committed local gate and archived binary parity.

## Validation and Acceptance

Native/race, real PostgreSQL baseline/candidate, actual configured worker
with push off, read-only binary parity and exact committed make pr-check.

## Risks and Mitigations

Invalid or absent owner contribution fails before touching a database. No
raw driver or callback enters any public application or domain contract.
The bounded registration is not a global writer guard.

## Idempotence and Recovery

The original inbox conflict and marker behavior, retry, rollback, activity
snapshot and worker cadence are unchanged.

## Interfaces and Dependencies

A concrete immutable infrastructure seal only. Push/retention use their
existing constructors and do not take the seal.

## Artifacts and Notes

Full SQL SHA-256 remains
22dea1f28effba287d1c5f8ae1cb958dc08798958ebc7a3086ea95d07ed41b9e.
The Moderation suffix SHA-256 is
8d4d69160ce2d2b75ded38eaedf9d4c1db966bf685ff9cdd2d45d6662820703d.
The targeted guard pins actual source, assembly and references and checks
that the old worker and typed limit reach one original pool Exec. The
ordinary case notification and both moderation writes were observed in the
configured worker smoke using standalone synthetic local PostGIS and push
off. Staff/Web also passed against the candidate mounted binaries.
Native 67 and focused race 11 passed on Go 1.27.3/macOS arm64. Archive
parity and the exact committed make pr-check are local delivery gates,
not provider, signed pilot, hosted or deploy evidence.
