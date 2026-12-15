# ExecPlan 091: Move the case-outbox staff requeue write into Rescue

Status: Completed

## Purpose / Big Picture

Rescue owns resetting a failed case-outbox job's retry budget. Staff
continues to authorize and coordinate the operator action in one physical
transaction. Delivery still owns its separate push requeue.

## Non-Goals / Out of Scope

Do not change job list or detail projections, staff scope, MFA, worker
leases, worker retries, automatic processing, push grant checks or push
SQL, task resolution, API, schema, UI, providers, deployments or
ASOS-078/079.

## Progress

- [x] 2026-12-15: Verify and isolate #114 at 2a854b8.
- [x] 2026-12-15: Characterize late rollback, deadline and stale jobs on unchanged #114.
- [x] 2026-12-15: Move the exact case-outbox write into the Cases adapter.
- [x] 2026-12-15: Verify PostGIS, Go/race tests, exact SQL parity and the
  server gate on the committed revision.

## Surprises & Discoveries

The operator job kind is a projection: both a case outbox job and a push
job can appear as notification delivery. The scoped database source,
not the external kind, chooses the writer. The existing optional parent
case/region share lock precedes the write that locks the job row; the
source lookup itself does not acquire a job lock.

## Decision Log

- 2026-12-15: Take only the Rescue case-outbox requeue after ExecPlan 090.
  Retain the current policy, SQL and lock order; keep Delivery's sibling
  branch with its current predicates.

## Outcomes & Retrospective

Cases owns the exact case-outbox retry update; Delivery's push update,
grant predicate and Staff read/lock adapter are unchanged. The late audit
failure restored the original failed status, attempts, error, availability
and receipt. Same-key retry committed one reset without shortening the
future response deadline. A real reporter edit fenced the old dispatch
generation; an actual release removed the message's audience. Neither
stale job could be retried with a fresh key. A recorded key still read its
current scoped projection without another write.

## Context and Orientation

[ADR 0014](../../adr/0014-backend-context-boundaries.md) assigns the case
outbox to Rescue and push jobs to Delivery. The preceding
[manual operator task slice](090-case-operator-task-resolution.md)
is separate. This plan covers only the outbox source of
`POST /api/v1/admin/jobs/:id/requeue` (`requeue_job`).

## Architecture

Staff checks current scope, session, CSRF and MFA. It gets the source from
the existing scoped lookup, shares the associated case and region lock when
present, then evaluates replay. A fresh case-outbox write passes the durable
job and case IDs to a Cases writer bound to the same transaction. A fresh
push write remains in Delivery. Staff requires one changed row, re-reads
the same scoped projection and records the receipt and audit. Replay reads
the current projection and invokes neither owner.

## Plan of Work

Freeze the current path using a worker-created response evaluation with
a future deadline and the existing push sibling. Move only the embedded
case-outbox update and preserve every predicate and the row count.

## Concrete Steps

1. Set a real future response job to exhausted. Make its availability
   earlier than the recorded deadline to distinguish the deadline guard.
   Fail the Staff audit only after the actual retry reset and receipt.
   Verify the 503 restores the failed row and original Staff records.
2. Retry the same key and confirm one reset with the original associations,
   generation, deduplication key and deadline. Replaying an old key
   reads current scope and state; a fresh key must not resurrect a stale
   generation or message audience. The push requeue and its grant rules
   must still pass.
3. Move the exact update and bind owner writers. Verify the same cases
   on the candidate, together with native and committed-head checks.

## Validation and Acceptance

Verified on macOS arm64, Go 1.27.3 and disposable PostgreSQL/PostGIS 18/3.6,
API, admin and Mailpit. Background delivery, providers and cleanup were off.

- On #114 with only characterization tests and on the candidate, ran
  `go test ./internal/integration -run '^Test(OperatorResponse|CaseLifecycle|Notification)Integration$' -count=1 -v`
  using `ASOS_OPERATOR_RESPONSE=1 ASOS_CASE_LIFECYCLE=1 ASOS_NOTIFICATIONS=1`.
  All three cohorts passed, including the actual future deadline and late
  rollback, stale generation and audience checks, and existing push expiry
  and live-grant checks. A draft test fixture had a local name collision;
  that was corrected before the passing baseline, without production edits.
- The same local runtime setup was used for both revisions: Linux arm64
  API/worker binaries built with Go 1.27.3, `CGO_ENABLED=0` and
  `go build -trimpath -buildvcs=false`, verified mounted read-only.
  Postgres data and Go compiler scratch used disposable tmpfs due to Docker
  disk pressure. This proves transactional HTTP behavior, not restart
  durability or a production image.
- `GOTOOLCHAIN=go1.27.3 GOPROXY=off go test -count=1 ./...` passed under
  `backend/`. Race checks passed for Staff, Cases commands and queries,
  notification jobs, API wiring and unit of work. Owner routing and one-row
  guards failed in the new test before changing the owner path as expected,
  and passed afterward. `git diff --check` was clean.
- The case-outbox and push SQL, live push grants and remaining Staff job
  reads/locks were compared with #114 and are byte-identical. No schema,
  generated contract, client or infrastructure changed.
- `make pr-check` passed on verification commit `34437d9`: migrations,
  backend lint and tests, 119 OpenAPI operations, SQL/admin wire parity and
  all 44 admin tests. Only scratch service storage was moved into tmpfs.
  The checked source and suite commands were unchanged. Repeat on the
  final plan-only amend and record exact-head evidence.

No hosted, device, provider or live pilot acceptance is claimed.

## Risks and Mitigations

Preserve parent share locks before the job write and scope before replay.
Do not reset a broader set of failed jobs, shorten future response windows,
change retry budgets elsewhere or re-grant a stale audience. Preserve
technical errors and the one-row conflict guard.

## Idempotence and Recovery

A late failure restores the original failed job and key; a successful
same-key replay does not retry a second time. No data or schema migration
is needed.

## Interfaces and Dependencies

One transaction-bound Cases requeue writer, with the existing Delivery
push operation kept separate. No new library, service or configuration.

## Artifacts and Notes

Verified base: `2a854b81be8d95f05c5a545edcafa2048a62313c` (#114).
