# ExecPlan 116: Give Rescue.Media its TrackMedia cleanup leg

Status: Completed

## Purpose / Big Picture

Pin the existing concurrent behavior and make the two table owners supply
their own static legs without changing the PostgreSQL statement.

## Non-Goals / Out of Scope

No new SQL statement, schema, independent database, split snapshot, external
object provider, other ownership slice, deployment or pilot.

## Progress

- [x] 2026-12-16: Prove four PostgreSQL interleavings on exact #139.
- [x] 2026-12-16: Bind only the Media UPDATE leg and enforce the composed operation.
- [x] 2026-12-16: Verify native/race, real PostgreSQL and immutable runtime composition.

## Surprises & Discoveries

A registry row deleted while TrackMedia waits does not prevent its
snapshot-selected tracked link, and TrackMedia does not re-create that row.

## Decision Log

- 2026-12-16: Preserve original one-statement/PostgreSQL isolation behavior.
  Alter source ownership, not execution, clock, result or transaction.

## Outcomes & Retrospective

Baseline and candidate passed all four observed lock interleavings. The
Media worker's committed delete preserved the snapshot-selected link without
recreating the row; its reschedule preserved the worker's token reset and
allowed TrackMedia to expedite the updated row. An actual uncommitted
same-key track call blocked a second call; commit preserved the winner's
registry tuple, and rollback let the waiter write the only surviving tuple.

## Context and Orientation

[TrackMedia boundary](../../erasure-track-media-boundary.md) and ExecPlan 115
document the initial registration. Exact base #139 is
50a6ff37c34f64bc3c5dfc135a12af0a5423ae4c.

## Architecture

Erasure owns tracking and its returned keys. Media supplies only the final
immutable registry UPDATE leg; the original bound adapter executes the
assembled statement once in the same transaction.

## Plan of Work

Characterize real contention first; compose the unchanged statement and gate
its actual sources, binding, arguments, bytes and single execution.

## Concrete Steps

1. Observe real cleanup worker deletion and reschedule, then duplicate link
   contenders that commit or roll back.
2. Limit and validate a new concrete Media-only contribution.
3. Repeat baseline/candidate PostGIS and check the actual runtime build.

## Validation and Acceptance

Native and race, real Cleanup/TrackMedia/Recovery and Staff/Web, exact
archive binary comparison and exact committed make pr-check.

## Risks and Mitigations

No arbitrary SQL or execution callback. Keep the bounded joint registration;
it is not a global Media writer guard or an extraction claim.

## Idempotence and Recovery

Keep the exact RETURNING and conflict semantics and original serializable
recovery. Ordinary intake still journals after this statement.

## Interfaces and Dependencies

The seal is infrastructure assembly, not an application or domain contract.

## Artifacts and Notes

Full SQL SHA-256 dc585498b03c95bb91344d325cf4a57b195d353bfc437e581740d532629be5e6
matches the exact #139 statement; the captured transaction receives one Exec
and the same typed original UUID arguments. The separate Media leg has
SHA-256 269f37fa1646473a53ff0bef3ebe3a1aaeb8b992c30edd95da2c2e254e152f9e.
The unchanged bounded Rescue guard and reciprocal signal remain separate.

Exact #139 and candidate real isolated PostGIS verified ordinary Cleanup,
both intake/selection variants, the four pg_blocking_pids-witnessed
interleavings, and serializable recovery. Candidate Staff and Web ran against
the mounted read-only Linux arm64 API and worker. Native Go 1.27.3/macOS arm64
(67 tested packages) and focused race (15) passed. Exact archive parity and
committed make pr-check are local gates; no external object storage, provider,
hosted, signed pilot or deploy evidence is claimed.
