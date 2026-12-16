# 124: Rescue records the candidate dispatch outcome

Status: Completed

## Purpose / Big Picture
Let Rescue decide the waiting state and response deadline for an applicable dispatch with candidates. Delivery keeps its existing audience, fence and acknowledgement.

## Non-Goals / Out of Scope
No second candidate read, timing configuration change, SQL, database, providers, deployment, stalled sweep, downstream deadline evaluation or pilot change.

## Progress
- [x] Verify canonical behavior with real PostGIS, including the existing positive deadline and late rollback, and pin actual dual conflicts.
- [x] Transfer the positive decision only, then verify exact source and runtime.

## Surprises & Discoveries
The original CTE returns candidate existence, even when its inbox insertion conflicts. The scheduled deadline also deduplicates without replacing a prior job.

## Decision Log
Pass fenced IDs, generation, source time, urgency and the two configured durations to one Cases command. It derives a single due time and records the observation before scheduling.

## Outcomes & Retrospective
Rescue now owns the full positive outcome, including threshold choice and
the ordered observation and scheduling operations. Delivery keeps its
original materialized candidate set, inbox writes and job mechanics.

## Context and Orientation
[The context bridge](../../backend-context-bridge.md) leaves this outcome after the empty dispatch operation.

## Architecture
An existing transaction-bound Cases adapter invokes one new command. Remove the low-level observation and schedule methods from Delivery's view; leave their internal implementation and its transaction untouched.

## Plan of Work
Strengthen the baseline and move only the positive arm. Contrast waiting/no-candidate, stale/replay and urgent/standard; preserve the existing late acknowledgement witness.

## Concrete Steps
Run the real OperatorResponse and Notification suites on baseline and candidate plus the configured worker. Run native/race, exact commit preflight and archive parity.

## Validation and Acceptance
One exact due is forwarded to both writes, observation precedes scheduling, and both errors propagate before acknowledgement. Existing candidate conflict and schedule conflict leave their physical rows untouched; the waiting observation still commits.

## Risks and Mitigations
Do not infer candidates from rows inserted. Preserve the original timestamp, urgency fallback, unchanged deadline dedup and false/technical-error semantics.

## Idempotence and Recovery
Original fence, acknowledgement, generation and replay rules are unchanged. Code-only revert.

## Interfaces and Dependencies
One driver-free positive-dispatch command on the existing Cases outbox transaction interface. No foreign implementation imports or new storage adapters.

## Artifacts and Notes
Exact canonical baseline #147: `31f8bc9ac06748dad2a7f8568276577f4cfa34e4`.
Both baseline and candidate passed real local PostGIS
`TestOperatorResponseIntegration` and `TestNotificationIntegration`.
Urgent/standard deadlines, stale jobs, worker contention, empty outcome
and the late DONE fault passed unchanged. A true candidate inbox conflict
and deadline-key conflict independently preserve prior physical rows
while the exact waiting observation commits. Native Go 1.27.3/macOS
passed 67 packages, and six focused race packages passed. Worker smoke,
archived binary comparison and exact committed `make pr-check` are local
delivery gates, not release or pilot evidence.
