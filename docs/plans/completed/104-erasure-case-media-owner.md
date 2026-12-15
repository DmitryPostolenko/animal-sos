# ExecPlan 104: Route case media retirement to Rescue.Media

Status: Completed

## Purpose / Big Picture

Rescue.Media changes the state of its own attachments when Erasure starts
case intake. Storage object removal remains an independent worker concern.

## Non-Goals / Out of Scope

No object deletion, storage dependencies, TrackMedia CTE, migrations,
worker changes, contract changes, provider or pilot activity.

## Progress

- [x] 2026-12-15: Isolate #127 and characterize Staff intake on it.
- [x] 2026-12-15: Verify baseline Cleanup and Recovery.
- [x] 2026-12-15: Move the exact UPDATE and verify the local candidate.
- [x] 2026-12-15: Verify the exact committed gate.

## Surprises & Discoveries

Hiding a case can already fence unfinished work. The new Staff witness
uses a fully attached ready row so it proves the separate Media update.

## Decision Log

- 2026-12-15: Bind a storage-independent Media port to the original Erasure
  transaction; do not pass a raw transaction through the domain contract.

## Outcomes & Retrospective

The same UPDATE now executes through Rescue.Media in the original transaction.

## Context and Orientation

[ADR 0014](../../adr/0014-backend-context-boundaries.md) assigns case
attachments to Rescue.Media. Erasure coordinates the intake workflow.

## Architecture

Case hide, conditional review, Media mark, Delivery inbox clear and
Cases job retirement keep their existing order and original transaction.
The later mixed TrackMedia SQL stays as it was.

## Plan of Work

First characterize the ready-media transition on #127. Then move one
unchanged statement and repeat the same real PostGIS evidence.

## Concrete Steps

1. Seed attached ready media and future cleanup timestamps.
2. Witness physical retirement and cleanup scheduling before Delivery.
3. Roll back at the main journal guard, retry and verify immutable controls.
4. Repeat Staff, Cleanup and serializable Recovery and the committed gate.

## Validation and Acceptance

Verify the exact legacy SQL, no adjacent SQL changes and the untouched
Rescue writer guard. Native Go, focused race, three disposable PostGIS
suites, exact archived binary parity and committed make pr-check are required.

## Risks and Mitigations

Lease expiry and queued-photo transitions are inadequate witnesses.
Use future cleanup timestamps on real database rows but no object
provider. Never infer physical media deletion from an access failure.

## Idempotence and Recovery

Repeated intake preserves the retired row and already-deleted tuples.
Recovery uses the same bound owner without any object-store access.

## Interfaces and Dependencies

A narrow Media contract takes only the case ID and uses an app-bound
transaction. No new package dependency outside existing modules.

## Artifacts and Notes

Base: f68e555f860df878bf39bb9b875e5bf441e30e79 (#127).

Exact #127 and the candidate passed Staff, Cleanup and serializable Recovery
on separate disposable PostGIS databases without an object provider. Staff's
ready-media and cleanup-row witness preceded the real inbox cascade; the
late pre-file fault restored all relevant rows and the held lease. Retry
tracked three objects and replay did not change the rows. Both controls
kept their exact physical row versions. Native Go and focused race passed.
The final gate uses the committed snapshot and compares its archived API
and worker with the tested read-only binaries.
