# ExecPlan 106: Route erasure case access to Rescue

Status: Completed

## Purpose / Big Picture

Cases owns the visibility, moderation state, version and erasure marker of
its case. Erasure continues to coordinate the intake and journal.

## Non-Goals / Out of Scope

Do not change Staff visibility policy, chat revision, media or object
tracking, workflow order, migrations, retention, deployment, or pilot.

## Progress

- [x] 2026-12-15: Isolate exact #129 and add characterization.
- [x] 2026-12-15: Verify real baseline and candidate, then exact committed gate.

## Surprises & Discoveries

Staff checks current case version and the existing intake receipt, not
whether a deletion marker is already present. A synthetic unassigned
case with an earlier mark and no receipt exercises that supported edge.

## Decision Log

- 2026-12-15: Move the case update only; keep the database cap and time binding.

## Outcomes & Retrospective

Cases now performs the exact UPDATE within the existing intake transaction.

## Context and Orientation

[ADR 0014](../../adr/0014-backend-context-boundaries.md) assigns case
state to Rescue. Existing transactional triggers remain in place.

## Architecture

Use the original callback transaction and recorded request timestamp.
The mark follows any assignment release and precedes the optional
review, media retirement, inbox removal and outbox retirement.

## Plan of Work

Freeze Staff behavior on #129, then move the exact UPDATE and rerun
Staff, Cleanup and serializable Recovery.

## Concrete Steps

1. Witness an exact fresh marker and case time in the assigned-case flow.
2. Seed an unassigned open case at the cap with an earlier marker.
3. Fail the main journal after the physical update; compare old state.
4. Retry and replay without changing time, version, or other cases.
5. Run native/race and verify the exact committed snapshot and binaries.

## Validation and Acceptance

Require real disposable PostGIS, unchanged SQL bytes, untouched Rescue
guard and adjacent SQL, and exact build and local PR gates.

## Risks and Mitigations

Testing the cap on an assigned case conflates it with the prior release.
Use direct physical fields and ensure the late fault actually fired.

## Idempotence and Recovery

Only the original intake receipt short-circuits requests. Replay and
rollback behavior remain unchanged. No data repair is needed to revert.

## Interfaces and Dependencies

The Cases owner accepts the case ID and exact request time. App binds
it without new transactions or storage dependencies.

## Artifacts and Notes

Base: e0e2c644fee98d312d4d503ec5f541231829e18a (#129).

The exact baseline and candidate passed Staff, web/mobile proof, Cleanup
and serializable Recovery on disposable PostGIS. The assigned Staff
late-journal witness required the new case marker and updated_at to
equal the recorded request time, after all existing media/inbox/outbox
effects. The unassigned capped case retained a distinct earlier marker,
set updated_at to the fresh job time, rolled back completely on late
failure, and retried once. Same-key replay and a different author's
case preserved their physical tuples. Native Go and focused race passed.
The exact committed gate and archived binary parity were run locally,
without live accounts, object providers, deployment or pilot.
