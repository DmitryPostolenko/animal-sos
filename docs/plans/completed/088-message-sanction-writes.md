# ExecPlan 088: Move staff message sanction writes to their owners

Status: Completed

## Purpose / Big Picture

Rescue.Messaging owns the message state change, Rescue owns retiring the
target case-message delivery job, and Delivery owns deleting the delivered
inbox notification. Staff keeps current authority and coordinates the
existing workflow in one physical transaction.

## Non-Goals / Out of Scope

Do not change message send, history, cursor rules, moderation policy, mobile
or Staff permissions, other case jobs, worker runtime, media or account
sanctions, SQL, migrations, public contracts, UI, providers, deploys or
ASOS-078/079.

## Progress

- [x] 2026-12-15: Verify and isolate #111 at 593a280.
- [x] 2026-12-15: Characterize rollback of both delivered inbox removal and
  held lease retirement on #111.
- [x] 2026-12-15: Move the three existing statements into narrow owner adapters.
- [x] 2026-12-15: Verify both PostGIS cohorts, native and race tests, SQL
  parity and the server gate.

## Surprises & Discoveries

Hiding changes the cached-history revision by trigger, leaves a done job as
done, and deletes only the message inbox projection. A held lease must stay
invalid even after a later restore makes the message visible again. Restore
does not enqueue or deliver the retired notification again.

## Decision Log

- 2026-12-15: Follow the separate message sanction from ADR 0014, after
  ExecPlan 087. Keep the Staff workflow and existing ordering. Bind each
  owner's narrow operation through API composition, not a common writer
  repository or a second transaction.

## Outcomes & Retrospective

Staff invokes three narrow owner ports in the original transaction. A late
audit failure restored the original message, revision and receipt together
with either the delivered inbox notice or the held job lease. A successful
retry committed once. The retired job's old worker could not recreate its
notice while hidden or after restore. An unrelated pending job stayed
pending. No wire, policy or worker behavior changed.

## Context and Orientation

[ADR 0014](../../adr/0014-backend-context-boundaries.md) assigns
`case_messages` and case-specific `outbox_jobs` to Rescue and
`in_app_notifications` to Delivery. Only
`POST /api/v1/admin/messages/:id/moderation` (`moderate_message`) is in
scope. The preceding [media slice](087-media-moderation-write.md)
and current report/account readers are not moving.

## Architecture

Staff checks current authorization, fresh MFA, retention and regional scope;
locks the case then message; reads the replay receipt; and evaluates the pure
Moderation transition policy. Its first write supplies the already locked
message ID and resulting state to Messaging. For a resulting hidden or removed
state only, Staff calls the narrow Cases superseder followed by the narrow
Delivery deletion, using only the already locked event ID. Staff records the
existing receipt and audit. Store results contain state and timestamp; no
message text, actor, rationale, pool or transaction enters a sibling contract.

## Plan of Work

Record the current API response, cursor invalidation, delivered and leased job
behavior before edits. Move only the existing statements and bind the new ports
on the same transaction. Leave the scoped read adapter in place.

## Concrete Steps

1. Deliver a real synthetic inbox notice. Fail the staff audit only after the
   hide, revision trigger, notice deletion and receipt. Assert 503 restores
   all effects, the old cursor and delivered notice. Retry the same key and
   assert one durable sanction. Replay after restore without a fresh write.
2. Acquire an actual worker lease on a separate message. Fail the audit
   after retirement and prove the original lease, message and receipt were
   restored. Retry the hide with the same key and check that the lease was
   cleared before invoking the stale worker. Try that worker both while
   hidden and after restore; neither attempt may recreate the notice.
3. Move the three exact statements. Preserve message update, job supersede,
   inbox delete, receipt, then audit. Check boundary sequencing and error
   propagation in the Staff application.
4. Verify PostGIS, race checks, parity and the final committed head.

## Validation and Acceptance

Verified on macOS arm64, Go 1.27.3 and disposable Docker Compose with
PostgreSQL/PostGIS 18/3.6, API, admin and Mailpit. Synthetic tests drove the
real inbox delivery code. Background delivery and push were disabled.

- On unchanged #111 plus the new characterization tests, and again on the
  candidate, ran all three suites via `case-publication-test` with
  `ASOS_MODERATION_ACTIONS=1 ASOS_CASE_MESSAGES=1 ASOS_NOTIFICATIONS=1`:
  `go test ./internal/integration -run '^Test(ModerationActions|CaseMessages|Notification)Integration$' -count=1 -v`.
  Both late faults, fresh retry, current state on replay, scope/MFA, old
  cursor invalidation and both stale-worker attempts passed. The job had
  been superseded and its lease cleared before the stale worker ran.
- `GOTOOLCHAIN=go1.27.3 GOPROXY=off go test -count=1 ./...` passed under
  `backend/`. Targeted race tests passed for Staff, Messaging, notification
  jobs, API wiring and unit of work. The Staff owner-order test failed
  before the switch and passed after it. `git diff --check` was clean.
- The three embedded statements are byte-identical to #111 and exist only
  in their respective owner adapters. The rest of the old Moderation
  adapter is unchanged. No migrations, generated files, contracts, UI or
  infrastructure changed.
- `make pr-check` passed on verification commit `89ac6aa`: migration
  integrity and replay, backend lint and tests, all 119 OpenAPI operations,
  SQL and admin wire parity, and 44 admin tests. Repeat on the final plan
  amend and report the exact-head evidence in the PR.

No hosted, device, provider or live pilot acceptance is claimed.

## Risks and Mitigations

Maintain case-before-message locking and run replay before policy. To protect
against stale workers even after restore, retire only the existing
`case_message` job states and clear both lease fields. Avoid changing retry
or denial semantics. Pass technical errors back for transaction rollback.

## Idempotence and Recovery

No schema or data migration is needed. A failed audit leaves the key
retryable. Successful replay rechecks authority and current message state
without changing notifications or adding an audit. Rollback is a source
revert.

## Interfaces and Dependencies

Use transaction-bound Messaging, Cases and Delivery contracts from the API
composition root, with no new dependencies or configuration.

## Artifacts and Notes

Verified base: `593a280f6858b08c0f0a937e1294b15a098e838f` (#111).
