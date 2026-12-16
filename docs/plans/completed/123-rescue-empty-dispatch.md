# 123: Rescue records the empty dispatch outcome

Status: Completed

## Purpose / Big Picture
Rescue owns the immediate empty-candidate result of a fenced dispatch. Delivery still owns selection and delivery to the candidate audience.

## Non-Goals / Out of Scope
No query, topology, threshold, positive dispatch, response deadline, stalled sweep, push, provider, hosted, pilot or deployment change.

## Progress
- [x] Prove original behavior and acknowledgement rollback with real PostGIS.
- [x] Move the empty outcome only and verify the exact candidate.

## Surprises & Discoveries
A true dispatch result means there was a candidate in the materialized set, even if an inbox insert conflicted; it is not an inserted-row count.

## Decision Log
Bind one typed Rescue command to the existing delivery transaction. Pass the case ID, generation and source event timestamp, not a second eligibility query or a nullable deadline override.

## Outcomes & Retrospective
Rescue records the empty outcome using the existing Cases transaction
adapter. Delivery keeps the candidate snapshot, inbox and positive outcome.
The proof is an ownership change in one process and shared database, not
a storage or deployment split.

## Context and Orientation
See [the context bridge](../../backend-context-bridge.md), the Delivery dispatch and Cases worker transaction binding.

## Architecture
Delivery preserves its original dispatch CTE, gates and final acknowledgement. Cases records the nil-due observation before it emits the existing signal at the source event timestamp.

## Plan of Work
Establish the late-failure witness on #146, then rerun both branches and configured-worker smoke with the changed application/adapter path.

## Concrete Steps
Run synthetic OperatorResponse and Notification, focused Go race tests, the exact commit gate, and compare archived and mounted Linux binaries.

## Validation and Acceptance
Original lease and observation/task/event/inbox rows roll back at late acknowledgement failure. The same token succeeds once. An already evaluated case and a different case remain unchanged.

## Risks and Mitigations
Keep the dispatch CTE's single snapshot. Preserve existing recipient, generation and timestamp, and leave the reciprocal signal statement intact.

## Idempotence and Recovery
Delivery still checks current dispatch and evaluated markers before replaying any effects. A code-only revert requires no state repair.

## Interfaces and Dependencies
One driver-free empty-dispatch command through the original transaction-bound Cases outbox interface.

## Artifacts and Notes
Exact canonical baseline #146: `88f8bcd010c5d8ebcd2b7390a1e6e6370b348fa0`.
The baseline and candidate passed the actual disposable PostGIS
`TestOperatorResponseIntegration` and `TestNotificationIntegration`.
At the immediate dispatch's DONE boundary the scoped trigger sees NULL
observation due time, the exact generation and source-anchored task time,
and the linked staff event and reporter inbox. A fault rolls them all back,
retaining the original lease and unchanged other case. The same token
then commits them; spent and restored evaluated dispatches cannot rewrite
the committed effects. The eligible control still gets its inbox and
original deadline child. Native Go 1.27.3/macOS passed 67 packages; six
focused race packages passed. The compiled local worker, archived binary
parity and exact committed `make pr-check` are local gates, not pilot evidence.
