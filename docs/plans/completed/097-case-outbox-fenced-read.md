# ExecPlan 097: Move the fenced case-outbox read into Rescue

Status: Completed

## Purpose / Big Picture

Rescue owns reading the locked case event and its current case-outbox
lease. Delivery still runs the same worker policy and quietly discards
a missing or lost lease.

## Non-Goals / Out of Scope

Do not change SQL, add a lock, change lock strength or sequence, mutate
data, split mixed CTEs, or change notification writes, claim, retry,
acknowledgement, observation, scheduling, push, erasure, API, schema,
providers, deployment or ASOS-078/079.

## Progress

- [x] 2026-12-15: Verify and isolate #120 at 77fb02b.
- [x] 2026-12-15: Characterize actual case-before-job locking and fence misses on #120.
- [x] 2026-12-15: Move the paired locked read through the existing Cases transaction.
- [x] 2026-12-15: Verify native/race, real PostGIS and committed server checks.

## Surprises & Discoveries

A single statement locks the case and shares the region. Code must not
claim an order between those locks. Only after that statement completes
does the next query lock the exact outbox job row. A blocked worker can
be identified by the PostgreSQL PID captured from its actual transaction,
not by waiting a fixed period or inspecting another session.

## Decision Log

- 2026-12-15: Move both existing queries as one fenced read port. Keep
  Delivery's distinction between a quiet lost lease and a technical error.
  The port reports not found on the existing no-row paths.

## Outcomes & Retrospective

Cases owns the paired fenced read in the original unit of work. Real
PostgreSQL reported the worker session waiting for the holder of its case
while the same holder still acquired the exact job lock with NOWAIT.
After release, the original lease completed once. Missing and mismatched
events were benign and preserved both live leases. Existing stale,
replaced and expired leases and response behavior still passed.

## Context and Orientation

[ADR 0014](../../adr/0014-backend-context-boundaries.md) assigns the case
outbox to Rescue. `LockNotificationCase` and `ReadFencedNotification` are
in `backend/db/queries/notification_jobs.sql`. The original binding is
`Queue.Work` in the notification PostgreSQL adapter. Keep the same
transaction used by the response work and acknowledgement.

## Architecture

Cases runs the exact combined case UPDATE/region SHARE lock first. It
then runs the exact outbox row-locking query using the existing job ID,
event ID, lease token, leased status and strict expiry. The returned
metadata remains the same: kind, event type, urgency, case, source time,
generation, optional deadline and dispatch/observation/signal flags.
Missing rows report false; Delivery translates that to the existing
lease-lost sentinel inside the unit of work and benign return outside.
Technical errors are preserved.

## Plan of Work

Characterize real lock order and misses using a valid synthetic message
job, then move both reads together without moving any writes.

## Concrete Steps

1. Hold a case row, start the real delivery worker path, and capture its
   actual bound transaction PID. Verify PostgreSQL reports the holder as
   blocking that PID, then take the exact job lock with NOWAIT on the
   holder. Release both and confirm the original delivery succeeds once.
2. Verify a missing event and mismatched existing event leave both
   real leases and inbox unchanged. Preserve the existing expired,
   replaced and completed lease tests and real response metadata behavior.
3. Bind the paired Cases read inside the same unit of work. Compare the
   exact SQL, rerun the two PostGIS suites, configured worker smoke,
   Go/race and exact committed server gate.

## Validation and Acceptance

Verified on macOS arm64 with Go 1.27.3, disposable PostgreSQL/PostGIS
18/3.6, API, admin and Mailpit. Real providers, push delivery and erasure
processing were off.

- On #120 with only the characterization and on the candidate,
  `go test ./internal/integration -run '^Test(OperatorResponse|Notification)Integration$' -count=1 -v`
  passed with `ASOS_OPERATOR_RESPONSE=1 ASOS_NOTIFICATIONS=1`. The actual
  database PID, explicit blocking witness and exact job NOWAIT probe
  verified ordering across statements, without assuming internal
  case/region lock order. Both fence misses kept the original leases.
- Both stacks mounted exact read-only Linux arm64 API/worker binaries
  built with Go 1.27.3, `CGO_ENABLED=0` and `go build -trimpath -buildvcs=false`.
  Disposable PostgreSQL, admin and Go scratch used RAM because the Docker
  VM disk was full. Evidence covers database locking/transactions, not
  restart durability or a deployed image.
- The adapter test failed against the old owner and passed after
  transfer. It pins the exact fence arguments and all returned metadata,
  the lease-lost sentinel and original technical errors.
  `GOTOOLCHAIN=go1.27.3 GOPROXY=off go test -count=1 ./...` passed in
  `backend/`. Race checks passed for the app, architecture, notification
  worker and adapter, Cases commands and queries, and the unit of work.
  Both SQL queries and generated functions, worker delivery flow, write
  adapters and mixed CTEs matched #120.
- Separate `TestNotificationWorkerCompose` passed with the real
  configured worker enabled and push off. A synthetic dispatch
  completed once on its first lease and left one inbox notice.
- The first lint run found a redundant conversion in the adapter test
  after Event became an alias. Removing it changed no production code;
  the adapter race test passed again. `make pr-check` passed on verification
  commit `aa5115a`: migrations, backend lint/tests, 119 OpenAPI operations,
  generated SQL/admin wire parity and all 44 admin tests. The final
  plan-only amend uses the same exact-head gate.

No hosted, device, live provider or pilot evidence is in scope.

## Risks and Mitigations

Preserve the existing lock statement boundary, exact job-fence
predicates and response metadata; do not expand locks, let go between
the reads, or turn a technical error into a quiet miss.

## Idempotence and Recovery

This change moves no writes. Missing, expired and replaced leases still
avoid delivery effects. A source revert needs no data migration or repair.

## Interfaces and Dependencies

One narrow transaction-bound Cases read port over the existing job
fence and plain metadata, with no new dependencies or configuration.

## Artifacts and Notes

Verified base: `77fb02bd45dad0cda95bb153ed34a94997e24324` (#120).
This refactors existing ASOS-022/024 behavior.
