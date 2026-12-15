# ExecPlan 093: Move case-outbox lease acquisition into Rescue

Status: Completed

## Purpose / Big Picture

Rescue owns the atomic selection and acquisition of leases on its case
outbox. Delivery still chooses which inbox work to request, when to ask
for it, and how to handle each returned lease.

## Non-Goals / Out of Scope

Do not change worker retry, acknowledgement, case or event locks during
delivery, Staff requeue, push, erasure, schema, generated SQL, API,
deployment, providers or ASOS-078/079. Do not add a transaction around
the claim or change the serial processing policy.

## Progress

- [x] 2026-12-15: Verify and isolate #116 at b65e95f.
- [x] 2026-12-15: Characterize the exhausted-slot result, future and excluded
  rows, skip-locked contention and reclaim on unmodified #116.
- [x] 2026-12-15: Move only the generated claim caller into Cases and wire its port.
- [x] 2026-12-15: Verify real and unit coverage, SQL parity and the committed gate.

## Surprises & Discoveries

The CTE takes the batch limit before filtering its return values to
leased rows. Marking an exhausted row failed can therefore consume the
only slot and return no lease despite another due row. Preserve this
result; the next poll can take the next job. Selection orders due rows;
the SQL does not promise a multi-row result order.

## Decision Log

- 2026-12-15: Move only the call to the existing atomic claim CTE.
  Delivery retains job kinds, bounds, attempt budget, lease duration and
  the timing of each request. The Cases adapter uses the same pool.

## Outcomes & Retrospective

Cases owns the atomic lease query. In PostGIS, a real expired fifth
lease consumed the first slot, returned no lease and left the next due
job pending. The exhausted row kept five attempts, lost both fence
fields and recorded the existing error. The next poll persisted a first
attempt, event, token and 30-second deadline and delivered one inbox
effect. The historical operator kind and future job stayed pending
without an attempt. Existing skip-lock, re-lease and stale-token behavior
passed on both revisions.

## Context and Orientation

[ADR 0014](../../adr/0014-backend-context-boundaries.md) assigns the case
outbox to Rescue. The existing application claim policy is in
`backend/internal/modules/notifications/internal/application/job/outbox.go`
and the SQL in `backend/db/queries/notification_jobs.sql`. Prior slices
moved [Staff requeue](091-case-outbox-requeue.md) and [worker
acknowledgement](092-case-outbox-acknowledgement.md).

## Architecture

Delivery supplies its ten existing inbox kinds, a clamped limit of 0 to
16, five attempts and a 30-second lease. Its serial sweep still requests
one job before delivery and stops when no lease is returned. Cases runs
the unchanged `ClaimNotificationJobs` pooled query, returning the same
job/event IDs, token and attempt count; no infrastructure type crosses the
port. The statement keeps the due-time check, `FOR UPDATE SKIP LOCKED`,
fresh token and existing exhausted transition. Delivery's later case/job
locks, response and notification writes, acknowledgement and retry are
unchanged.

## Plan of Work

Freeze the PostgreSQL behavior using a real message job that reaches its
fifth claim, plus a second due row and excluded/future siblings. Move
only acquisition and compare the exact SQL and adjacent code.

## Concrete Steps

1. On the existing code, expire the fifth lease. Verify its one-slot
   claim returns no lease, marks failed without increasing attempts,
   clears both fence fields, and sets `ATTEMPTS_EXHAUSTED` while the next
   due row remains pending. The next call must return that row with its
   stored token, event, first attempt and 30-second deadline. Future and
   excluded kinds must remain untouched.
2. Preserve the existing real competing lock, fresh-token reclaim,
   stale-token handling and serial worker tests. Bind the Cases query
   with the same pool.
3. Repeat the real PostGIS tests and a configured worker smoke; run the
   native and race tests, SQL comparison and exact-head server gate.

## Validation and Acceptance

Verified on macOS arm64, Go 1.27.3 and disposable PostgreSQL/PostGIS
18/3.6, API, admin and Mailpit. Providers, push delivery and erasure
processing were off.

- On #116 with only the characterization and on the candidate,
  `go test ./internal/integration -run '^Test(OperatorResponse|Notification)Integration$' -count=1 -v`
  passed with `ASOS_OPERATOR_RESPONSE=1 ASOS_NOTIFICATIONS=1`. It exercised
  actual skip-locked and reclaimed leases, the exhausted slot, the next due
  job, future and excluded work, and unchanged response/Staff controls.
- Both disposable stacks mounted exact read-only Linux arm64 API and
  worker binaries built with Go 1.27.3, `CGO_ENABLED=0` and
  `go build -trimpath -buildvcs=false`. PostgreSQL, admin and Go used a
  temporary RAM overlay because Docker scratch storage was full.
  This verifies transaction/locking behavior, not restart durability or a
  deployed image.
- A unit test failed against the old owner path and passed after the transfer.
  It pins all ten inbox kinds, limits from 0 through 16, the five-attempt
  budget, 30-second lease, result fields and original errors.
  `GOTOOLCHAIN=go1.27.3 GOPROXY=off go test -count=1 ./...` passed under
  `backend/`; notifications jobs, Cases commands/queries, application wiring,
  architecture and unit-of-work race checks passed. The complete generated
  SQL, existing worker loop, Retry/Event/Finish and response/push paths
  matched #116, with only one generated claim caller, in Cases.
- The separate `TestNotificationWorkerCompose` smoke passed with the
  configured worker enabled and push off. A synthetic dispatch acquired its
  first lease and delivered one inbox item through the worker.
- `make pr-check` passed on verification commit `3c91508`: migrations,
  backend lint and tests, 119 OpenAPI operations, generated SQL and admin
  wire parity, and all 44 admin tests. The check used temporary scratch
  mounts only. The final plan-only amend uses the same exact-head gate.

No hosted, device, live provider or pilot evidence is in scope.

## Risks and Mitigations

Do not refactor the CTE into separate statements, wait for locked jobs,
claim a bigger batch in the serial worker, or refill a slot after
exhaustion. Compare the old and new generated query and keep the direct
real transaction tests.

## Idempotence and Recovery

Each successful new lease refreshes the token and increments the attempt
count. A late worker still cannot deliver under an old token. The pooled
CTE remains atomic; no data migration is needed to revert this change.

## Interfaces and Dependencies

One Cases claim port over plain values and the existing pool. No new
library, service, settings or wire contract.

## Artifacts and Notes

Verified base: `b65e95fc79bfd475c1b35b32afa9f07787eda0a7` (#116).
This slice refactors the existing ASOS-022/024 behavior.
