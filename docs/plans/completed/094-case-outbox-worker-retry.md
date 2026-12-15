# ExecPlan 094: Move case-outbox worker retry into Rescue

Status: Completed

## Purpose / Big Picture

Rescue owns the fenced retry write for its case outbox. Delivery still
decides when to request it after a failed delivery, computes the retry
delay, and reports the combined errors.

## Non-Goals / Out of Scope

No change to claim, acknowledgement, lock order, Staff requeue, push
outcome and backoff, erasure, SQL, schema, API, worker configuration,
providers, deployments or ASOS-078/079.

## Progress

- [x] 2026-12-15: Verify and isolate #117 at 3b13ecb.
- [x] 2026-12-15: Characterize expired, replaced and current retry leases on #117.
- [x] 2026-12-15: Move only the generated retry caller and bind it to the same pool.
- [x] 2026-12-15: Verify integration, native, race and the committed server gate.

## Surprises & Discoveries

The worker retry query reports an execution error, not an affected-row
count. An expired token, replaced token or already released lease is
therefore a successful no-op, not a request to claim again. The retry
runs after rollback, using the original pooled connection boundary, not
inside the delivery transaction.

## Decision Log

- 2026-12-15: Reuse the Cases pooled worker lease adapter for the retry
  write; keep its operation separate from Staff requeue and the
  transaction-bound acknowledgement. Preserve the existing retry policy
  and schedule in Delivery.

## Outcomes & Retrospective

Cases owns the retry write, outside the failed delivery transaction.
Whole-row snapshots stayed identical after retry with the expired,
replaced and spent token. The live retry set the exact supplied delay
and existing failure code, kept its event and attempt count, cleared both
lease fields and allowed one later delivery. Existing failure after the
inbox insert, deterministic scheduling/backoff and terminal exhaustion
continued to pass.

## Context and Orientation

[ADR 0014](../../adr/0014-backend-context-boundaries.md) assigns the case
outbox to Rescue. [Claim](093-case-outbox-claim.md) already
uses the Cases pool adapter. The worker calls `RetryNotificationJob` from
`backend/db/queries/notification_jobs.sql` after an independent delivery
transaction. [Push](../../backend-operation-map.md#notifications) uses a
separate query and shares only the deterministic jitter helper.

## Architecture

On technical delivery failure, Delivery makes the same cancellation
check, computes `RetryDelayMillis` from the original job ID and attempt,
requests the same five-attempt policy and joins errors as before. Cases
executes the unchanged pooled retry statement using the same job ID,
lease token and delay. The SQL requires the leased state, matching
token and strict unexpired deadline; it retains the attempt count,
sets the existing availability/status/error, and clears both lease
fields. Delivery never retries a reported lease loss.

## Plan of Work

Characterize the real pooled retry operation before moving its writer,
then verify the worker uses the owner port without changing policy or
transaction timing.

## Concrete Steps

1. Claim a real message job. Force its lease deadline into the past and
   verify a retry with that exact expired token returns success without
   changing any column. Reclaim under a new token and repeat the retry
   with the old token; again verify the whole row is unchanged.
2. Retry the current token, confirm availability is moved by the exact
   supplied delay, attempts stay unchanged and the pending row has the
   fixed error and no lease. Repeating with a different delay under the
   spent token must leave the row unchanged. Preserve the existing real
   rollback/backoff/exhaustion and response controls.
3. Move the sole generated call. Compare the SQL, run the same PostGIS
   tests, actual worker smoke, Go and race checks and `make pr-check`.

## Validation and Acceptance

Verified on macOS arm64, Go 1.27.3 and disposable PostgreSQL/PostGIS
18/3.6, API, admin and Mailpit. Remote providers, push delivery and
erasure processing were off.

- On #117 with only the new characterization and on the candidate,
  `go test ./internal/integration -run '^Test(OperatorResponse|Notification)Integration$' -count=1 -v`
  passed with `ASOS_OPERATOR_RESPONSE=1 ASOS_NOTIFICATIONS=1`. It covered
  direct fenced retries, the actual failed delivery rollback and worker
  backoff/exhaustion, and unrelated response and Staff controls.
- Both stacks mounted exact read-only Linux arm64 API/worker binaries,
  built with Go 1.27.3, `CGO_ENABLED=0` and `go build -trimpath -buildvcs=false`.
  Disposable PostgreSQL, admin and Go scratch were moved to RAM because
  Docker scratch storage was full. This is evidence of transactions,
  not storage durability or a deployed image.
- A unit test failed against the old owner path and passed after the
  transfer. It pins the original job token, exact jitter from its
  attempt, budget, outer context, retry after failed work, error joining
  and cancellation. `GOTOOLCHAIN=go1.27.3 GOPROXY=off go test -count=1 ./...`
  passed under `backend/`; focused race checks included the worker,
  shared notification domain, Cases, app, architecture and unit of work.
  The generated SQL and neighboring claim, acknowledgement, response and
  push behavior matched #117, with one retry caller in Cases.
- A separate `TestNotificationWorkerCompose` run passed with the real
  worker enabled and push off; one synthetic eligible dispatch closed on
  its first lease and produced one inbox item.
- `make pr-check` passed on verification commit `1ee0b58`: migrations,
  backend lint and tests, 119 OpenAPI operations, generated SQL and admin
  wire parity, and all 44 admin tests. Only disposable scratch mounts
  changed. The final plan-only amend uses the same exact-head gate.

No hosted, device, provider or pilot evidence is in scope.

## Risks and Mitigations

Do not broaden the token/deadline predicate, retry a release, restart a
stale job, start another transaction or move the shared PushOutcome
helper. Preserve the original technical errors and absence of a
rows-affected requirement.

## Idempotence and Recovery

A retry may transition its current lease only once. An expired, replaced
or already-consumed token cannot alter the schedule or attempt count.
No data migration or repair is required to revert this transfer.

## Interfaces and Dependencies

One narrow Cases retry port with the existing pooled claim binding; the
acknowledgement still binds separately inside the delivery transaction.
No new dependency, service or configuration.

## Artifacts and Notes

Verified base: `3b13ecb86ab4de7d08a2e7014deb5a6e9619cead` (#117).
This refactors existing ASOS-022/024 behavior.
