# 122: Rescue owns the response-deadline decision

Status: Completed

## Purpose / Big Picture
Give Rescue the decision when a current SOS response deadline comes due, without changing the Delivery worker contract with the database or the product.

## Non-Goals / Out of Scope
No dispatch, threshold, stalled sweep, SQL, schema, shared transaction, provider, release, hosted or pilot changes. No topology change.

## Progress
- [x] Confirm #145 against the existing real PostGIS response and worker scenarios.
- [x] Move the decision through the existing Cases transaction binding and verify the exact candidate.

## Surprises & Discoveries
The old candidate query is a scalar SELECT EXISTS; preserve its distinct missing-row interpretation anyway.

## Decision Log
Delivery remains responsible for applicability, fencing, job completion and retries. Only the decision and its ordered effects become one Rescue operation.

## Outcomes & Retrospective
Rescue decides the deadline through the existing Work binding. Delivery still
owns which job to process, the lock/lease fence, acknowledgement and retry.
No database ownership or topology split is claimed.

## Context and Orientation
Read [the context bridge](../../backend-context-bridge.md), the worker's `deliver` and `Queue.Work`, and the Cases transaction-bound outbox adapter.

## Architecture
Keep one borrowed transaction, the existing candidate read, conditional observation and existing atomic operator signal CTE. Define one driver-free typed Cases command.

## Plan of Work
Verify canonical behavior first. Keep Delivery's eligibility-to-process checks, execute the new command and acknowledge only on success. Test branch ordering and failures where the decision now lives.

## Concrete Steps
Run the existing real OperatorResponse and Notification suites on baseline and candidate; compare generated SQL, fencing, transaction binding and recorder location; run native, race and the exact commit gate.

## Validation and Acceptance
Candidates remaining means a no-response signal without modifying the observation. Candidates lost means an observation with the original generation/deadline before a no-candidates signal. Existing fault, duplicate and resumed jobs keep their behavior.

## Risks and Mitigations
Do not conflate an unexpected missing candidate-read row with no available responders, or translate later technical errors into a quiet lost lease.

## Idempotence and Recovery
Delivery rejects stale dispatches and acknowledges prior signals without re-evaluation. The existing dedup key and rollback remain.

## Interfaces and Dependencies
One narrow typed deadline operation on the existing Cases transaction port; no additional driver interface or dependency.

## Artifacts and Notes
Exact baseline: #145 (`465fdfe339d2afef29db31b8e643ec108901c2a7`).
Baseline and candidate passed real disposable PostGIS
`TestOperatorResponseIntegration` and `TestNotificationIntegration`.
The additional target-scoped acknowledgement fault observes the actual
`no_candidates` observation, task, staff event and reporter inbox before
raising. Postgres restores the old observation tuple version and complete
lease; the same token then commits one signal, and the spent token cannot
rewrite it. The existing signal failure, conflict and lock tests remain.
Go 1.27.3/macOS native tests passed 67 packages, with six focused race
packages. Archived Linux API and worker byte comparison and exact
committed `make pr-check` are local delivery gates, not production or pilot
evidence. Source SQL, generated queries and reciprocal write registration
remain unchanged.
