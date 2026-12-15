# ExecPlan 096: Move response observation into Rescue

Status: Completed

## Purpose / Big Picture

Rescue owns the durable response observation for a case. Delivery still
decides when to record it from current dispatch and candidate evidence
and keeps the same sequence of inbox, observation, scheduling or signaling.

## Non-Goals / Out of Scope

Do not change response policy, thresholds, job lease claim/retry/ack,
deadline scheduling, in-app delivery, push, Staff requeue, erasure,
operator signal or moderation projection SQL, schema, API, providers,
deployment or ASOS-078/079. Do not split the existing mixed CTEs.

## Progress

- [x] 2026-12-15: Verify and isolate #119 at 44112da.
- [x] 2026-12-15: Characterize physical observation state and late task rollback on #119.
- [x] 2026-12-15: Move the sole observation UPSERT caller into the Cases delivery adapter.
- [x] 2026-12-15: Verify baseline/candidate parity and the committed local gate.

## Surprises & Discoveries

The reporter projection can show that no candidate is available before
the physical observation changes. The initial no-candidate write has a
NULL deadline; a last-candidate loss at deadline keeps the existing
non-null due time. A no-response signal with a remaining candidate does
not write an observation at all.

## Decision Log

- 2026-12-15: Bind only the generated observation UPSERT to the Cases
  port on the existing delivery transaction. Preserve nullable due time
  and leave mixed operator signal and moderation projection in place.

## Outcomes & Retrospective

Cases owns the observation UPSERT on the existing delivery transaction.
The immediate no-candidate row kept NULL; waiting and paused-at-deadline
rows kept the same exact non-null deadline and generation. A retained
candidate's no-response signal left the physical row version unchanged.
A distinct task-insert failure after the observed update restored the
original physical waiting row and full lease without any new task, event
or reporter notice. The same token then committed one of each, and
replaying it did not rewrite the row or duplicate the signal.

## Context and Orientation

[ADR 0014](../../adr/0014-backend-context-boundaries.md) assigns response
policy and case-specific outbox work to Rescue. In
`backend/db/queries/case_response.sql`, `StoreResponseState` is a
separate UPSERT from `RecordOperatorSignal`. The latter still creates
an operator task, staff event and reporter inbox entry together.
[ExecPlan 095](095-case-response-scheduling.md) moved only
the deadline job and already bound a Cases adapter to the delivery
transaction.

## Architecture

Delivery preserves all three observation calls and their order and
passes the case ID, current dispatch generation, state and nullable due
time to Cases. The transaction-bound adapter executes the identical
UPSERT. A failure after updating the observation, but before completing
the signal, rolls it back and leaves the original outbox lease intact.
The current lease can retry normally. A no-response signal with an
eligible candidate still writes no observation.

## Plan of Work

Characterize actual stored rows and control paths before moving SQL
ownership, then verify the same synthetic database behavior through
the typed Cases port.

## Concrete Steps

1. Verify physical rows after no-candidate, waiting and expired deadline
   paths; prove no-response does not create a new row version while a
   candidate remains.
2. With a real dispatch and initially waiting observation, pause the
   last candidate and make its existing response job eligible in the
   fixture without changing the business deadline. Fail task insertion
   only after reading the transitioned observation and exact deadline
   inside the transaction. Prove rollback of the observation, unchanged
   lease, no signal event/task/reporter notice, then retry the original
   token and verify exactly one of each.
3. Move only the existing UPSERT caller to Cases and repeat the native,
   real PostGIS and committed server checks.

## Validation and Acceptance

Verified on macOS arm64 with Go 1.27.3, disposable PostgreSQL/PostGIS
18/3.6, API, admin and Mailpit. Real providers, push delivery and erasure
processing were off.

- On #119 with only the characterization and on the candidate,
  `go test ./internal/integration -run '^Test(OperatorResponse|Notification)Integration$' -count=1 -v`
  passed with `ASOS_OPERATOR_RESPONSE=1 ASOS_NOTIFICATIONS=1`. The identical
  tests checked direct stored NULL and deadlines, an unchanged row version
  after no-response, the witnessed late task abort, and the same-token
  retry. Existing deadline, notification and Staff controls passed.
- Both stacks mounted exact read-only Linux arm64 API/worker binaries
  built with Go 1.27.3, `CGO_ENABLED=0` and `go build -trimpath -buildvcs=false`.
  Temporary PostgreSQL, admin and Go scratch used RAM because Docker
  scratch was full. The evidence covers database transactions, not
  restart durability or a deployed image.
- Unit observation routing failed against the old owner and passed after
  the transfer. It pins all three writes and the no-write branch, exact
  source deadline, and no signal or acknowledgement after a failed write.
  `GOTOOLCHAIN=go1.27.3 GOPROXY=off go test -count=1 ./...` passed in
  `backend/`. The focused race checks covered Cases, notification jobs and
  domain, app, architecture and unit of work. SQL/generated code, signal
  and moderation CTEs, worker binding, locks, deadline scheduling and
  claim/ack/retry/push remained unchanged. The UPSERT has one Cases caller.
- The separate `TestNotificationWorkerCompose` test passed with the real
  worker enabled and push off. Its synthetic dispatch acknowledged the
  first lease and left one inbox item.
- `make pr-check` passed on verification commit `4af2e4a`: migrations,
  backend lint/tests, 119 OpenAPI operations, generated SQL/admin wire
  parity and all 44 admin tests. Only disposable scratch mounts changed.
  The final plan-only amend uses the same exact-head gate.

No hosted, device, live provider or pilot evidence is in scope.

## Risks and Mitigations

Do not infer the persisted transition from the public projection, drop
the previous deadline on a paused candidate, add a write to the
remaining-candidate branch, or separate the UPSERT and signal work into
different transactions.

## Idempotence and Recovery

The original lease fences retries and preserves the existing one-signal
behavior. The UPSERT and outer rollback are unchanged; no migration or
data repair is needed to revert this change.

## Interfaces and Dependencies

One explicit transaction-bound Cases observation port over plain fields.
No new dependency, service, setting or wire contract.

## Artifacts and Notes

Verified base: `44112da9d61b995c8f017df544764fd892702aa3` (#119).
This refactors existing ASOS-024 behavior.
