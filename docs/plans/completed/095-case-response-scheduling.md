# ExecPlan 095: Move response deadline scheduling into Rescue

Status: Completed

## Purpose / Big Picture

Rescue owns inserting the response-evaluation job for a case dispatch.
Delivery still computes when the evaluation is due and writes the inbox
and response observation in the existing delivery transaction.

## Non-Goals / Out of Scope

Do not change response thresholds, dispatch ordering, observation,
operator signaling, inbox, lease claim, acknowledgement, retry, push,
Staff requeue, erasure, SQL, schema, API, providers, deployment or
ASOS-078/079.

## Progress

- [x] 2026-12-15: Verify and isolate #118 at 691b1a2.
- [x] 2026-12-15: Characterize a late acknowledgement failure and a real
  duplicate key on exact #118.
- [x] 2026-12-15: Bind the sole scheduling query to the existing Cases delivery transaction.
- [x] 2026-12-15: Verify real integration, native/race, SQL parity and committed gate.

## Surprises & Discoveries

Dispatch skips already-evaluated events, so replay alone cannot test the
scheduling query's unique-key conflict path. A fresh event with a
preexisting exact child key, but no response observation, still executes
the schedule call and must not rewrite the existing row.

## Decision Log

- 2026-12-15: Move only the generated response-job insert caller. Bind it
  to the transaction already shared by the inbox, observation and final
  acknowledgement, not to the pooled claim/retry adapter.

## Outcomes & Retrospective

Cases schedules the child evaluation inside the existing dispatch
transaction. The late acknowledgement fixture saw the actual inbox,
waiting observation and exact pending child; all rolled back with the
parent lease unchanged. The original token then committed all three once.
An explicit fresh dispatch with a preseeded exact key executed the
schedule path without rewriting that existing child.

## Context and Orientation

[ADR 0014](../../adr/0014-backend-context-boundaries.md) assigns
case-specific outbox jobs to Rescue. The dispatch worker computes the
deadline in `backend/internal/modules/notifications/internal/application/job/response.go`,
and `ScheduleResponseEvaluation` lives in `backend/db/queries/case_response.sql`.
[Worker acknowledgement](092-case-outbox-acknowledgement.md)
already participates in the delivery transaction.

## Architecture

After the existing case and job locks, Delivery writes the current inbox
audience, records the waiting observation, and requests a child job for
the same dispatch event, generation and due time. Cases runs the exact
scheduled insert via a narrow port bound to the same transaction. The
insert keeps the `evaluate_case_response:<event>` key and
`ON CONFLICT DO NOTHING`. A late acknowledgement error rolls back all
effects and leaves the original lease intact. Delivery still handles
inactive work, no-candidate signals and both thresholds as before.

## Plan of Work

Freeze the current all-or-nothing behavior and the insert's actual
conflict branch before moving the generated query caller.

## Concrete Steps

1. Claim a real dispatch with a current matching candidate. Fail its
   final DONE update only after querying the exact inbox, waiting
   observation and pending deadline job in the same transaction. Verify
   none commits and the original parent row/lease is unchanged. Remove
   the fault and finish with that original token; one child with its
   exact deadline and one inbox item commit once, with no early task.
2. On a separate fresh dispatch, preseed the real dedup key with an
   alternate schedule and no observation. Verify the dispatch writes the
   observation and inbox but preserves the whole preexisting child row.
3. Move only the scheduled insert to Cases and repeat equivalent
   PostGIS, Go and exact-head server checks.

## Validation and Acceptance

Verified on macOS arm64, Go 1.27.3 and disposable PostgreSQL/PostGIS
18/3.6, API, admin and Mailpit. Real providers, push delivery and erasure
processing were off.

- On #118 with only the characterization and on the candidate,
  `go test ./internal/integration -run '^Test(OperatorResponse|Notification)Integration$' -count=1 -v`
  passed with `ASOS_OPERATOR_RESPONSE=1 ASOS_NOTIFICATIONS=1`. Both witnessed
  late rollback after three writes and an actual SQL conflict passed. Existing
  urgent/standard deadlines, stale dispatch, no early task, assignment and
  response behavior remained intact.
- Both stacks mounted exact read-only Linux arm64 API/worker binaries,
  built with Go 1.27.3, `CGO_ENABLED=0` and `go build -trimpath -buildvcs=false`.
  Temporary Go, admin and PostgreSQL scratch used RAM because Docker
  scratch was full. This proves database transaction behavior, not restart
  durability or a production-image deployment.
- The corrected unit recorder captured the observation's due time
  explicitly. Its order and failure assertions failed against the old path
  on #118 and passed after the transfer. `GOTOOLCHAIN=go1.27.3 GOPROXY=off go test -count=1 ./...`
  passed under `backend/`; focused race checks passed for Cases, notification
  jobs/domain, app, architecture and unit of work. SQL, generated code and
  neighboring operations matched #118 with one schedule caller in Cases.
- The separate `TestNotificationWorkerCompose` test passed with the real
  configured worker enabled and push off, recording one inbox item and
  completing its synthetic dispatch on the first attempt.
- `make pr-check` passed on verification commit `9de617c`: migrations,
  backend lint and tests, 119 OpenAPI operations, generated SQL/admin wire
  parity and all 44 admin tests. Scratch mounts alone moved to RAM. The
  final plan-only amend uses the same exact-head gate.

No hosted, device, provider or pilot evidence is in scope.

## Risks and Mitigations

Do not change the due-clock anchor, rewrite a duplicate, or schedule
before an observation or outside the delivery transaction. Preserve the
previous acknowledgement fence, thresholds and obsolete work handling.

## Idempotence and Recovery

A lost or failed acknowledgement cannot commit a new child job. The
stable SQL key prevents duplicate jobs without rewriting prior state;
a successful dispatch replay is also fenced. No migration or repair is
required to revert this transfer.

## Interfaces and Dependencies

One narrow Cases scheduling port over the existing transaction. No new
dependencies, settings, deployment or wire contract.

## Artifacts and Notes

Verified base: `691b1a2f16c4f9818df5ee78a31ed4f2984a6677` (#118).
This refactors existing ASOS-024 behavior.
