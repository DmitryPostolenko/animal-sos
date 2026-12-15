# ExecPlan 089: Move the staff account status write into Identity

Status: Completed

## Purpose / Big Picture

Participants.Identity owns the account status and suspension-region write.
Staff keeps the current permission, coordination and privileged-record
workflow. Account state, database revocation triggers, Rescue effects and
the receipt and audit still commit in one physical transaction.

## Non-Goals / Out of Scope

Do not change warning, contact, block history, staff grants, role policy,
Rescue coordination, other sanctions, session behavior, SQL, migrations,
wire contracts, UI, providers, deployments, or ASOS-078/079. Do not move
or reimplement existing trigger cascades.

## Progress

- [x] 2026-12-15: Verify and isolate #112 at 164317d.
- [x] 2026-12-15: Characterize current suspension, rollback, regional
  restore, authorization and replay on #112.
- [x] 2026-12-15: Move the exact status and suspension-region write into Identity.
- [x] 2026-12-15: Verify PostGIS, Go/race tests, SQL parity and the server
  gate on the committed revision.

## Surprises & Discoveries

Suspension revokes existing session families through a database trigger and
records the region that authorized the suspension. This region allows a
regional moderator to restore the previously assigned responder after Rescue
has removed the responder's active assignment. Restoring an account does
not restore access or refresh authority to the original family.

## Decision Log

- 2026-12-15: Take the account status-only sanction after ExecPlan 088.
  Move a single Identity statement and keep the current Staff route,
  lock order, prevalidation, Rescue calls and receipt/audit order.

## Outcomes & Retrospective

Identity owns the single existing write, joined to the same Staff
transaction. The late audit failure restored the live token and chat,
original assignment, job and handoff counts, privacy journal entry count,
and receipt. The same key then committed once. Regional restoration used
the stored suspension region for the former assignee and did not reactivate
either original token. An old suspension receipt returned current state
and still required current scope and step-up.

## Context and Orientation

[ADR 0014](../../adr/0014-backend-context-boundaries.md) assigns
`identity_accounts` to Participants. The previous
[message sanction](088-message-sanction-writes.md) is separate.
Only `POST /api/v1/admin/users/:id/status` (`moderate_account`) is in scope.
Scoped reads and the unrelated warning stay in their existing adapters.

## Architecture

Staff retains the global role-change lock, staff authorization, fresh MFA,
target and scope lock, protected staff/last-admin check, and replay in
their existing order. For a fresh suspension it validates all affected
cases before applying the current Rescue releases and handoff. It invokes
the Identity writer only when the status changes, with the locked account
ID, approved status and existing region. The Identity writer runs the exact
existing update inside the current Staff transaction. The receipt and audit
remain after the write and its existing triggers.

## Plan of Work

Freeze account suspension and restore before editing the adapter. Move only
the update and bind it in the composition root. Keep the status guard,
coordination, other scope reads and every downstream SQL effect untouched.

## Concrete Steps

1. Create a real synthetic account token, assigned case and readable chat.
   Cause a late audit error only after suspension, family revocation, case
   release/handoff and receipt. Verify the 503 restores the original token,
   status, assignment, chat, jobs, privacy journal entry count and receipt.
2. Retry with the same key and verify one committed suspended projection and
   one receipt/audit. Restore the account but not its original credentials.
   Replay the old key against current authorization and state.
3. Preserve the regional restore of an assignee who lost the assignment.
   Exercise the protected target guard before replay in the Staff tests.
4. Move the exact write and verify the final committed head.

## Validation and Acceptance

Verified on macOS arm64, Go 1.27.3 and disposable PostgreSQL/PostGIS 18/3.6,
API, admin and Mailpit with background delivery, push and cleanup disabled.

- On #112 with only the characterization tests and on the candidate,
  ran `go test ./internal/integration -run '^Test(ModerationActions|OperatorResponse|CaseMessages|StaffAuth)Integration$' -count=1 -v`
  in `case-publication-test` with the four corresponding flags enabled.
  Both runs passed, including named account rollback, current projection,
  current scope and fresh MFA. The temporary Go test filesystem was in
  tmpfs to avoid the local Docker disk pressure; the database and
  production Go code were unmodified.
- `GOTOOLCHAIN=go1.27.3 GOPROXY=off go test -count=1 ./...` passed under
  `backend/`. Targeted race checks for Staff, Identity, API wiring and
  unit of work passed. The new owner-order assertion failed before the
  switch as expected and later passed. The last-admin guard test rejected
  a matching old receipt on both code versions.
- `git diff --check` passed. The sole moved SQL is byte-identical, the
  remaining Moderation account adapter is unchanged, and no migration,
  generated file, contract, UI or infrastructure changed.
- `make pr-check` passed on `468279e`: migrations, backend lint and tests,
  119 OpenAPI operations, SQL and admin wire parity and all 44 admin tests.
  The exact archived checkout and checks were unchanged; a local-only
  Compose overlay moved backend-check Go scratch and cache into tmpfs.
  Repeat on the final plan-only amend and report exact-head evidence.

No hosted, device, provider or live pilot acceptance is claimed.

## Risks and Mitigations

Do not weaken the last-active-administrator guard or let replay bypass it.
Keep all Rescue prevalidation and release before the Identity write. Do not
turn technical errors into committed denials or change restore scoping.

## Idempotence and Recovery

Late failure rolls back account, assignments, the revocation cascade and
Staff records. The same key can retry. Successful replay returns current
state with no new writes. No schema or data migration is needed.

## Interfaces and Dependencies

One transaction-bound Identity status writer through API composition. Its
input carries no credential, reason, contact, pool or driver type. No new
library or configuration.

## Artifacts and Notes

Verified base: `164317d5d60562fe09db1f6a831a8456a772a7a0` (#112).
