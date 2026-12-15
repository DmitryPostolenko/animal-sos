# ExecPlan 085: Give Delivery the responder review notice write

Status: Completed

## Purpose / Big Picture

Move only the responder-decision inbox write behind a Delivery contract.
Participants still decides the responder review and Rescue still releases
incompatible assignments. Staff still owns authorization, replay, receipt,
audit and the transaction that commits all their writes.

## Non-Goals / Out of Scope

Do not change verification, geography, pause or assignment policy; Staff
scope, CSRF, step-up, replay or audit; notification SQL, timestamp,
deduplication, push triggers or providers; migrations, wire contracts, UI,
deployment, or ASOS-078/079 and the live pilot. Do not move any other SQL,
capability, or transaction boundary.

## Progress

- [x] 2026-12-15: Verify merged main at af85079 and isolate the branch.
- [x] 2026-12-15: Characterize the complete cross-owner transaction on
  unchanged #108, including the late audit rollback and same-key retry.
- [x] 2026-12-15: Move the notice write to Delivery and test the typed command.
- [x] 2026-12-15: Verify native backend and targeted race checks, the
  characterization and candidate PostGIS suites, and the committed-head server gate.

## Surprises & Discoveries

The current Responders persistence adapter directly owns the only call to
the generated `RecordResponderDecisionNotice` query. Its event is the review
ID, recipient is the applicant, and creation time is the original review time.
The insert's existing database trigger can enqueue eligible push jobs; this
slice preserves it and exercises no provider.

## Decision Log

- 2026-12-15: First profile/assignment slice of ADR 0014 after ExecPlan 084.
  Retain the ordering: Staff authorizes and checks replay, Participants
  applies the review, Rescue rechecks and revokes incompatible assignments,
  Delivery writes the inbox entry, Staff stores the receipt and audits, then
  the outer transaction commits. Make no asynchronous delivery or new UOW.

## Outcomes & Retrospective

Notifications is now the sole module that calls `RecordResponderDecisionNotice`.
The API composition joins it to Staff's existing transaction. The late audit
fault sees the narrowed paused profile, compatible held assignment, two
incompatible releases with their events, jobs and handoff tasks, the inbox
entry and Staff receipt; on failure all of those writes roll back together.
Same-key retries commit one review, notice, Staff receipt and audit and return
the original review timestamp. The compatible paused assignment stays active.
No behavior or pilot acceptance change.

## Context and Orientation

[ADR 0014](../../adr/0014-backend-context-boundaries.md) defines data ownership.
[ExecPlan 084](084-moderation-report-reply.md) completed the
previous manual-reply slice. This slice only changes the notice write
reached by `POST /api/v1/admin/responders/:id/review`. The existing
application review and assignment tests exercise area approval, selective
releases, current scope, stale proof and same-key replay.

## Architecture

Participants calls a narrow Delivery command with only the persisted review
ID, applicant ID and original `reviewed_at` after Rescue has processed
incompatible assignments. The API composition root supplies a binder for
the very same Staff transaction. Delivery calls the unchanged generated
query. It receives no reason, reviewer, qualification, coordinates or case
data and does no network I/O. Participants does not write the inbox table.

## Plan of Work

Extend the existing three-case area review fixture and run it against
unchanged #108 on disposable PostGIS. Introduce the transaction-bound
Delivery command, update Participants' dependency and move the SQL caller.
Register the command in the operation map without changing the Staff route.

## Concrete Steps

1. Inject a Staff audit fault only when the narrower paused profile, review,
   one held assignment, two releases and their events/tasks/jobs, exact
   inbox event and receipt are already observable in the transaction.
2. Prove 503 restores the original profile/proposal and all assignments
   without new jobs, notices, review, receipt or audit. Retry the same key
   after removing the fault, then prove committed counts and immutable
   review identity/time on replay.
3. Move only the notice writer, verify the tiny typed payload/order and
   propagation of storage errors, and rerun with the candidate.
4. Verify the query and wire files are unstaged and unchanged. Save
   exact-head evidence from the committed local server suite.

## Validation and Acceptance

Verified on macOS arm64, Go 1.27.3 and Docker Compose with disposable
PostgreSQL/PostGIS 18/3.6 and Mailpit:

- `git diff --check` and `GOTOOLCHAIN=go1.27.3 GOPROXY=off go test -count=1 ./...`
  from `backend/` passed. Targeted `go test -race -count=1` passed for
  Responders and Notifications commands, Staff application and `platform/unitofwork`.
- Assignment policy, responder verification, volunteer onboarding and
  notification integration cohorts all passed on unchanged #108 source with
  the new test and on the candidate. The runner required the late audit
  rollback and the separate failed notice insertion subtests to run and pass.
  The same-key commit test checks the original recipient and review timestamp.
- The named query and generated binding are unchanged; only the Notifications
  adapter calls it. There are no migration, wire contract, provider,
  infrastructure or UI changes. The existing push trigger remains intact.
- Server `make pr-check` passed on verification commit `dc4fb0c`: migrations,
  backend lint and unit tests, OpenAPI and TypeScript contract checks, sqlc
  parity and 44 admin tests. Repeat on the final commit after moving the plan
  and record exact-head evidence in the PR.

No hosted, device, push provider or live pilot proof is claimed.

## Risks and Mitigations

A fresh transaction or delayed notification could commit a review without
its notice or make a rolled-back notice visible. Bind the writer to Staff's
existing transaction, propagate its raw storage error, and verify the guarded
late failure. Preserve the exact recipient, timestamp and database trigger.
A paused responder is not automatically incompatible with a current assignment.

## Idempotence and Recovery

No schema or data rollback step is needed. A failed transaction consumes no
review key; an authorized successful replay reads the existing review without
repeating releases, notices, receipt or audit. The existing insert remains
deduplicated by event, recipient and channel.

## Interfaces and Dependencies

Reuse the existing Staff transaction callback, qualified-area port, Rescue
revocation port and generated inbox query. No new dependency, protocol,
database or provider.

## Artifacts and Notes

Verified base and remote main: `af85079b5275de9f17dcd5b870f7d85417e2466e`.
ASOS-078/079 and their acceptance gates remain unchanged.
