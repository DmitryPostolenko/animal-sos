# ExecPlan 115: Characterize the TrackMedia ownership boundary

Status: Completed

## Purpose / Big Picture

Expose exactly what the existing mixed PostgreSQL statement guarantees
before proposing a change in ownership.

## Non-Goals / Out of Scope

No production Go, SQL, schema, storage provider, pilot, deployment or other
cross-owner statement change.

## Progress

- [x] 2026-12-16: Register the exact existing source and invariants.
- [x] 2026-12-16: Prove the PostgreSQL behavior on the canonical runtime.
- [x] 2026-12-16: Verify the same probes on the candidate with no production changes.

## Surprises & Discoveries

Intake revocation can clear media fields and live leases before tracking.
The bound Store probe distinguishes what the TrackMedia statement can select
from what a normal intake actually leaves visible to it.

## Decision Log

- 2026-12-16: Keep this slice tests and design only. A new statement can
  change snapshot, lock and conflict behavior even in the same transaction.

## Outcomes & Retrospective

Both targets proved input union before conflict, only newly linked rows
driving scheduling, volatile update time and an unchanged earlier deadline.
A scoped failure after tracking and before the database journal write
restored original physical registry tuples and left no authenticated file.
Retry committed once; receipt replay and repeat serializable recovery did
not rewrite links or registry tuples. Both types recovered their own keys.
No runtime handoff is proposed for this plan.

## Context and Orientation

Read ADR 0014, ExecPlan 104 and the Erasure intake code. Canonical base
0996d63f3843d80d3e6bfd4942fe0578a1274daa (#138).

## Architecture

Erasure owns durable job-to-object links. Rescue.Media owns the cleanup
registry, including its delete_after mutation.

## Plan of Work

Use concrete case/account intake, serializable recovery and a real direct
bound Store probe for the statement's full input set and conflicts.

## Concrete Steps

1. Prove exact key union, target scope and returned-row scheduling.
2. Force journal failure after the write and prove physical rollback.
3. Record alternatives and the next enforceable handoff design.

## Validation and Acceptance

Run exact baseline/candidate synthetic PostGIS, native/race, exact committed
make pr-check, and verify no runtime source changes.

## Risks and Mitigations

No external media access. Do not infer selected keys or updated timestamps
from the job receipt alone. Distinguish test preparation from product paths.

## Idempotence and Recovery

Existing receipt/replay remains authoritative. The CTE independently skips
already-linked keys through ON CONFLICT DO NOTHING.

## Interfaces and Dependencies

No public API or new runtime port in this slice.

## Artifacts and Notes

See [the exact mixed-site registration and future handoff design](../../erasure-track-media-boundary.md).
Base and candidate real PostgreSQL ran both named tests (four direct/intake
cohorts and serializable recovery). Native and focused race passed with Go
1.27.3 on macOS arm64. The disposable Linux PostGIS harness compiled the
test package from each source tree with no provider or external object
store. Candidate changes only tests, their CI selector and documentation:
no production binaries or runtime composition changed, so no separate
archive binary rebuild is required. The committed local check is a
delivery gate, not release, hosted or real storage evidence.
