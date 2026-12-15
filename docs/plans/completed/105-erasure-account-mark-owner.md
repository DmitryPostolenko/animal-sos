# ExecPlan 105: Route erasure account marking to Identity

Status: Completed

## Purpose / Big Picture

Identity owns the account status and region write that starts confirmed
account erasure. Erasure still coordinates all participants in one unit of work.

## Non-Goals / Out of Scope

No generic sanctions or restoration logic, predicate, migration, trigger,
wire or receipt change, provider, live data, deployment or pilot.

## Progress

- [x] 2026-12-15: Isolate canonical #128 and add characterization.
- [x] 2026-12-15: Verify the baseline, move the exact SQL, verify candidate and committed gate.

## Surprises & Discoveries

A suspended account's existing region is copied to the job before the
account field is cleared. Web proof is independent of any supplied
session. Both the proof and account write roll back on a late journal fault.

## Decision Log

- 2026-12-15: Use a distinct Identity erasure command, not Staff's regular status path.

## Outcomes & Retrospective

Identity owns the original UPDATE in the original intake transaction.

## Context and Orientation

[ADR 0014](../../adr/0014-backend-context-boundaries.md) assigns accounts
to Identity within Participants. Existing database triggers fence
sessions, devices, families and pending media work.

## Architecture

The existing transaction first marks the target through Identity, then
Delivery clears the recipient inbox and Workforce revokes active grants.
Central composition binds the Identity adapter for each entry point.

## Plan of Work

Characterize current Staff, web and offline recovery. Move only the exact
UPDATE. Repeat synthetic checks, including direct intake/cleanup.

## Concrete Steps

1. Give a suspended account a genuine region and a case-less notice.
2. Inject the late DB journal error only after the mark and inbox purge.
3. Verify rollback preserves region and proof. Retry using the same proof.
4. Move the unchanged statement and compare baseline/candidate evidence.

## Validation and Acceptance

Require exact SQL parity, native Go and race, Staff and web proof,
Cleanup and Recovery tests on disposable PostGIS, exact archived
binary parity and committed make pr-check.

## Risks and Mitigations

Do not infer a NULL region from HTTP output or change proof authority.
Compare direct persistence and the independent journal file by record ID.

## Idempotence and Recovery

The original Staff receipt and serializable recovery semantics remain.
Web proof may retry after rollback but cannot be reused after commit.

## Interfaces and Dependencies

One Identity erasure contract takes the account ID. No stored-data
migration or new runtime dependency.

## Artifacts and Notes

Base: 250217fdec7656c65bb3dffb559a1901c8b0b414 (#128).

Baseline #128 and candidate passed Staff, web/mobile proof, Cleanup, and
serializable Recovery on disposable PostGIS. A target with a physical
suspension region hit the forced failure only after NULL was stored and
the recipient notice removed. Rollback restored the region, status,
proof and notice without a main journal file. The same proof raced once
to acceptance and preserved the original region in the job; an unrelated
account's existing authorized session stayed usable. Staff's real
device/lease and separate Workforce timing controls remained green.
Native Go (65 packages) and focused race checks passed. The committed
snapshot runs make pr-check; its archived binaries are compared with
the tested read-only API and worker. No live account, object service,
provider, deployment or pilot was used.
