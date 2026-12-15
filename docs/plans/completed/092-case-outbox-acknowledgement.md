# ExecPlan 092: Move case-outbox acknowledgement into Rescue

Status: Completed

## Purpose / Big Picture

Rescue owns the durable completion of a case-outbox lease. Delivery still
runs the job and decides whether its current inputs produced a deliverable
effect. It asks Rescue to close that exact lease in the same transaction.

## Non-Goals / Out of Scope

Do not move claim, retry, response policy, in-app delivery, push or erasure.
Do not change SQL, lock order, lease duration, error handling, API, schema,
workers' deployment, providers or ASOS-078/079.

## Progress

- [x] 2026-12-15: Isolate verified #115 at 0befae1.
- [x] 2026-12-15: Characterize expiry after an actual inbox write and check response work.
- [x] 2026-12-15: Bind the Cases acknowledgement to the original delivery transaction.
- [x] 2026-12-15: Verify baseline/candidate parity and the committed server gate.

## Surprises & Discoveries

The case/region lock and then the fenced job lock precede delivery. The
acknowledgement checks the clock again after business effects, so a valid
lease at the beginning does not authorize committing it after expiry.

## Decision Log

- 2026-12-15: Move only the existing generated completion query's caller.
  Leave the transaction owner, fencing query, caller timeout, and retry
  behavior in place.

## Outcomes & Retrospective

Cases now owns the generated acknowledgement call. The targeted database
fixture verified that an inbox row was inserted and the lease expired
before acknowledgement. The externally benign result rolled back both
writes, kept the original token and deadline, and did not consume an
additional attempt. After removal of the temporary trigger, the original
lease closed once, cleared its fence, delivered one inbox item and could
not be reused.

## Context and Orientation

[ADR 0014](../../adr/0014-backend-context-boundaries.md) assigns the case
outbox to Rescue. [ExecPlan 091](091-case-outbox-requeue.md)
handled a separate staff retry, not the worker's acknowledgement. The
current worker implementation is in
`backend/internal/modules/notifications/internal/application/job/outbox.go`.
Its durable acknowledgement uses `FinishNotificationJob` from
`backend/db/queries/notification_jobs.sql`.

## Architecture

Keep the existing `Queue.Work` transaction. After the same case/region
and job locks, Delivery applies the same inbox or response effects and
passes the job ID, current lease token and outcome to a Cases adapter
bound to that transaction. The unchanged query requires a leased job
with the same token and `lease_until > clock_timestamp()`. On success
it clears both lease fields, marks `done` or `superseded`, and sets the
existing stale error code only for `superseded`. On zero rows the
application still returns the lease-lost sentinel inside the transaction,
forcing rollback, then suppresses it at the Deliver boundary. Technical
errors and normal retry still behave as before.

## Plan of Work

Characterize the worker so the old code proves failure after effects,
then move the sole acknowledgement call across the Cases contract.
Keep existing message, stale-audience and operator-response tests intact.

## Concrete Steps

1. Claim a real message job inside the synthetic PostGIS fixture. Use a
   targeted inbox-insert trigger to expire that job in the same transaction
   after an actual write. Observe the no-error lease-lost return, verify the
   original lease and empty inbox, remove the trigger and retry the same
   lease. Verify it commits once and persists the cleared fence.
2. Bind the unchanged completion query through the Cases port in the
   existing transaction and wire the owner in the worker composition.
3. Repeat the same real PostGIS tests and the actual Compose worker check
   on the candidate. Compare SQL, run Go/race tests and `make pr-check`.

## Validation and Acceptance

Verified on macOS arm64 with Go 1.27.3, disposable PostgreSQL/PostGIS
18/3.6, API, admin and Mailpit. Real providers, push delivery and erasure
processing were off.

- On #115 with only the new characterization and on the candidate,
  `go test ./internal/integration -run '^Test(OperatorResponse|Notification)Integration$' -count=1 -v`
  passed with `ASOS_OPERATOR_RESPONSE=1 ASOS_NOTIFICATIONS=1`. This covered the late
  zero-row fence, rollback, original-lease retry, stale recipients and
  dispatches, normal retry/exhaustion, operator response and existing push
  retry policy.
- The same runtime setup used read-only mounted Linux arm64 API/worker
  binaries, built with Go 1.27.3, `CGO_ENABLED=0` and
  `go build -trimpath -buildvcs=false`. Docker VM storage was full; the
  first disposable admin container exited before the suite. The passing
  runs used temporary admin /tmp, PostgreSQL and Go scratch mounts in RAM.
  This proves transactional behavior, not restart durability or a
  production-image deployment.
- The Cases contract test failed against the old route, then passed.
  `GOTOOLCHAIN=go1.27.3 GOPROXY=off go test -count=1 ./...` passed under
  `backend/`; targeted race checks passed for the notification jobs,
  Cases commands and queries, application wiring, architecture and unit
  of work. SQL, generated queries and adjacent claim, retry, locks,
  response and push code matched #115; the generated acknowledgement has
  exactly one runtime caller, in Cases.
- A separate isolated Compose run passed `TestNotificationWorkerCompose`
  with the actual worker enabled and push off. A new eligible dispatch
  produced one inbox item and closed its outbox job on the first attempt.
- `make pr-check` passed on verification commit `821e425`: migrations,
  backend lint and tests, 119 OpenAPI operations, generated SQL and admin
  wire parity, and all 44 admin tests. The check used only temporary scratch
  mounts; commands and source remained unchanged. The final plan-only amend
  uses the same exact-head gate.

No hosted, physical-device or provider acceptance is in scope.

## Risks and Mitigations

Do not accept a changed or expired token and do not bypass the late
check, reorder locks or acknowledge in a second transaction. A zero-row
completion is not a retryable technical failure. Preserve the existing
generated query and test both successful and obsolete work.

## Idempotence and Recovery

A lease lost at acknowledgement rolls back the unfinished effects;
a committed lease cannot be used again. No migration is required, so a
source revert restores the previous ownership without data repair.

## Interfaces and Dependencies

One narrow Cases acknowledgement port, using generated SQL in the same
transaction. No dependency, wire contract or configuration changes.

## Artifacts and Notes

Verified base: `0befae1fa82dd796545111cb0c53b8f55e20d511` (#115).
This slice refactors the existing ASOS-022/024 behavior without changing
the product contract or the target context map.
