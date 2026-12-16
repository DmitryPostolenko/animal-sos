# ExecPlan 117: Characterize the moderation notice projection

Status: Completed

## Purpose / Big Picture

Register the existing joint projection and establish real PostgreSQL proof
before attempting to move source ownership.

## Non-Goals / Out of Scope

No runtime, SQL, schema, provider, operator-signal, deployment or pilot changes.

## Progress

- [x] 2026-12-16: Characterize exact canonical #140 on disposable PostgreSQL.
- [x] 2026-12-16: Pin the exact statement and worker binding with negative tests.
- [x] 2026-12-16: Verify the final tests-only candidate in real PostgreSQL, native and race.

## Surprises & Discoveries

The active-account filter is snapshot eligibility, not a second check on
write. A common-key conflict still advances the notice's delivered marker.

## Decision Log

- 2026-12-16: Register the statement without moving either mutation or
  splitting the PostgreSQL snapshot.

## Outcomes & Retrospective

Exact baseline and candidate passed all four real PostgreSQL cohorts.
Both notice types map to their exact inbox fields. An existing common-key
row and read state kept their physical version while the marker advanced.
A deferred transaction failure observed both writes and restored the old
notice tuple and empty inbox. At an explicit database blocker, the second
poll skipped the locked first sixteen and processed the next sixteen; two
remained. A suspension that committed after a notice was selected did not
retroactively change that statement's snapshot; the next poll filtered it.

## Context and Orientation

[Projection boundary](../../moderation-projection-boundary.md) records exact
source, owner responsibilities and a possible future one-statement seam.
Canonical base is dc976520cf54676c9daf94082c5fb4671903d2a3 (#140).

## Architecture

Moderation owns the intent and marker. Delivery owns inbox representation,
returned poll count handling and cadence. Today one Delivery PostgreSQL
execution performs the exact registered projection.

## Plan of Work

Prove actual source behavior and preserve a cloned fixture in the CI suite.

## Concrete Steps

1. Map both templates and physical inactivity/conflict behavior.
2. Fail the implicit transaction after both writes and retry.
3. Prove the actual competing polls, ordering, batch limit and snapshot.
4. Register the exact operation and verify the committed local check.

## Validation and Acceptance

Run the same real synthetic PostGIS test on exact base and candidate,
native/race and exact committed make pr-check.

## Risks and Mitigations

Use an actual lock witness rather than scheduling sleeps. Distinguish
physical writes from client visibility and snapshot filtering from locks.

## Idempotence and Recovery

The existing unique key preserves published inbox data; already advanced
intents leave the pending queue; failed statements can retry.

## Interfaces and Dependencies

No new runtime interface. This is a bounded test and documentation guard.

## Artifacts and Notes

Raw SQL SHA-256 22dea1f28effba287d1c5f8ae1cb958dc08798958ebc7a3086ea95d07ed41b9e.
The test uses a separate clone of the disposable migrated PostGIS template
so the existing CI Cleanup fixture still starts clean. Exact base and
candidate were verified without any provider or active background worker.
Native Go 1.27.3/macOS arm64 and focused race passed. Changes are limited
to tests, CI test selection and documentation; no business runtime source,
SQL or composition changed, so no archived production binary comparison is
required. Exact committed make pr-check is a local delivery gate, not live,
hosted or signed evidence.
