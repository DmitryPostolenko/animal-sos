# ExecPlan 140: Give Rescue case coordination on account suspension

Status: Completed

## Purpose / Big Picture

Rescue owns the immediate effect of a Staff account suspension on open case
coordination. Staff still authorizes every affected case and stores the
receipt and audit; Identity changes the account and its existing session
revocation. Everything keeps the same transactional outcome.

## Non-Goals / Out of Scope

No policy, schema, SQL semantics, public ABI, credentials, task workflow,
moderation warnings, report/appeal, other sanctions, app behavior, separate
transactions, cache, deployment or pilot changes.

## Progress

- [x] 2026-12-17: Trace the competing owners, exact locking and rollback on #163.
- [x] 2026-12-17: Characterize the base and move only case coordination.
- [x] 2026-12-17: Compare paired local behavior and verify native race checks.

## Surprises & Discoveries

Identity already owns the status write. Staff still uses raw Case Access
operations to choose release or handoff. Moderation locks the relevant case
rows despite holding the account and scope logic, not the case lifecycle.
The original operation asks for the transaction clock even with no cases.

## Decision Log

- 2026-12-17: Rescue selects the same ordered and locked cases. Staff checks
  its existing scope/version in place, then supplies the same ordered case
  IDs to one Rescue operation, without making a decision about release or
  handoff. Bind both phases to the original Staff transaction.
- 2026-12-17: Preserve all lower statements, exact scope/error order and
  revocation and handoff operations. No eventual projection is involved.

## Outcomes & Retrospective

The SQL ownership guard failed on #163 while Moderation owned the
selector. The Rescue adapter now owns the same 256 raw SQL bytes and
the guard also checks the original transaction, target binding and scan.
Focused tests cover both coordination branches, one clock read even with
no cases, immediate failure propagation, the shared Staff transaction, and
no coordination/status/receipt when a later case fails scope or version.

The same four isolated API/Admin/PostGIS suites passed on exact #163 and
the candidate: Staff authorization, moderation actions, operator response,
and case messages. Both runs had the same 62 named tests and subtests with
no skips. The existing last-active-admin guards, immediate token/chat and
assignment revocation, late audit rollback, same-key race, and regional
restoration passed. The public schema, generated SQL, product rules and
affected statements have no diff. Native and real race checks passed.
Exact commit validation and PR review are separate merge gates.

## Context and Orientation

The workflow is `backend/internal/modules/staff/application/moderation_account.go`.
The original coordination select is in Moderation's PostgreSQL Staff adapter.
The active assignment, clock and handoff operations are in the Cases Staff
adapter. The account status write and triggers stay in Identity. The
incoming request, response, request keys and trust boundaries are unchanged.

## Architecture

A narrow Cases contract exposes locked case summaries and one accepted
coordination command. Staff binds it with its existing pgx transaction, checks
every summary before writing, and dispatches Identity only on success. Rescue
reuses the exact existing revoke and no-assignment handoff operations, including
missing-row handling and one clock read.

## Plan of Work

Move the original selection into Cases, retain Staff scope/version checks,
and implement its owned per-case effects with the original read and write
semantics. Narrow the remaining broad Case Access contract.

## Concrete Steps

First verify the current route and preserve the ownership witness. Use
owner commands and transaction binding tests without a new distributed
workflow. Compare the exact original selector and existing underlying SQL
and use the same real Staff account and case guard scenarios.

## Validation and Acceptance

Compare baseline and candidate Staff authorization, moderation actions,
operator response and case message suites with isolated PostgreSQL/PostGIS.
Keep late audit rollback, unchanged last-admin and scoped replay, immediate
chat revocation, same-key race and current case/task results. Focused tests
must cover assigned release, unassigned handoff, empty set clock read and
technical error ordering. Run native race, format/diff and exact make pr-check.

## Risks and Mitigations

The selector must remain ordered with the same row locks and criteria.
Do not check scopes while applying case effects: deny before any coordination
if one case fails. Keep the existing account lock, MFA, replay, version,
coordination, Identity and receipt/audit order. Never start or commit
another work unit inside the owner binding.

## Idempotence and Recovery

No data or key changes. Repeat requests use the old Staff receipt and
current scope. Revert one code-only slice if needed.

## Interfaces and Dependencies

Staff supplies the participant ID to select and lock, and returns only the
authorized case IDs and actor to Rescue's same-transaction command. Only
the existing assembly may bind implementations.

## Artifacts and Notes

All runtime evidence uses synthetic services and rows. No hosted, provider,
store, pilot or device behavior is implied.
