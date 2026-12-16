# 126: Make Rescue own the stalled-case sweep

Status: Completed

## Purpose / Big Picture
Move stalled-case selection and ordered operator signals behind a Cases command. Delivery still schedules the work and supplies its existing transaction.

## Non-Goals / Out of Scope
No schema, SQL text, configuration, policy, polling, lease, retry, pilot, deployment, or database split.

## Progress
- [x] 2026-12-16: Exact base #149 and the characterization reviewed.
- [x] 2026-12-16: Verify the ownership route and operator scenarios on a full checkout.

## Surprises & Discoveries
The independent signal-contention fixture uses the existing Signal contract; keep it.

## Decision Log
- 2026-12-16: Transfer only the selection and ordered signal loop. Preserve the existing transaction and completion/error behavior.

## Outcomes & Retrospective
Cases owns selection and the signal loop. Delivery retains its scheduling,
timeout and transaction. This is not a storage split or deployment.

## Context and Orientation
See docs/stalled-sweep-boundary.md, ADR 0014, and ExecPlan 125. The SQL uses one selection, row marks and a statement clock; task due time is derived separately from each selected row.

## Architecture
Delivery passes the two windows and batch limit through a typed Cases contract. Cases invokes the same generated PostgreSQL selection, then the existing reciprocal signal in returned order.

## Plan of Work
Add a narrow Cases command and adapter; route the existing Delivery callback through it; keep the contention fixture; update behavior and boundary checks.

## Concrete Steps
Pin the base, add failing owner-level evidence, wire the selector and writer, run focused and full checks, and update the boundary docs before PR review.

## Validation and Acceptance
Unit coverage must verify thresholds, ordering and exact error propagation. Run the existing PostGIS stalled sweep integration for row locks, batch limit, rollback and retry; run architecture checks and the repository PR gate at exact head. Codex Review is required before merge.

## Risks and Mitigations
Do not introduce a second snapshot or convert the sweep to an inbox job. Preserve millisecond conversion in the adapter and full durations for due timestamps.

## Idempotence and Recovery
On a signal failure the caller rolls back the batch; repeat selection uses the existing task suppression. Revert the PR without any schema or data migration.

## Interfaces and Dependencies
Cases exposes StalledSweepRecorder; Delivery binds it to the existing Work transaction and keeps its timeout/error join. No new service dependencies.

## Artifacts and Notes
On the isolated macOS checkout the affected Go packages and the ownership
census passed. The real PostGIS TestOperatorResponseIntegration passed with
nondefault windows, batch cap and row locks; the late-second-signal fault
rolled back the earlier physical writes. Work and Process, existing SQL,
generated code and the reciprocal signal adapter remain unchanged.
Exact-head preflight and review are separate merge gates.
