# ExecPlan 083: Move the appeal decision into Moderation

Status: Completed

## Purpose / Big Picture

Moderation decides the current pending appeal. It keeps the report unchanged
when it affirms the decision and reopens the report when it grants review.
Staff still owns authorization, scope, step-up, idempotency, receipt and audit
in the same caller-owned PostgreSQL transaction.

## Non-Goals / Out of Scope

Do not change manual replies, report intake or the first report decision,
sanctions, SOS state, migrations, SQL, wire contracts or deployment. Do not
add a notice for appeal decisions. ASOS-078/079 and the live pilot stay paused.

## Progress

- [x] 2026-12-15: Confirm merged main at 42f046c and isolate the branch.
- [x] 2026-12-15: Characterize both outcomes, scoped old receipt replay and a late
  rollback on the unchanged #106 API; add a fresh step-up regression.
- [x] 2026-12-15: Move the appeal command behind the Moderation contract and
  cover both decisions and the two storage steps independently.
- [x] 2026-12-15: Verify native backend and targeted race tests, the full focused
  PostGIS cohort, unchanged SQL and the committed-head server suite.

## Surprises & Discoveries

The existing appeal replay read named `LockAppeal` does not lock the appeal:
Staff already locks the report and the case region when applicable. The
conditional appeal UPDATE requires both the report ID and the current final
decision ID. An appeal outcome has no automatic notice.

## Decision Log

- 2026-12-15: Follow the appeal-only slice in ADR 0014 after ExecPlan 082.
  Keep the existing conditional update as the source of truth for a pending
  appeal on the locked decision. Only a no-row outcome on that update is a
  transition denial. Reopen/audit/receipt failures must abort.

## Outcomes & Retrospective

Moderation applies the pending appeal on the locked report's current decision.
Affirming dismisses the appeal without changing the resolved report or queuing
a notice. Reopening resolves the appeal and clears the report's decision link
in the same transaction as the staff receipt and audit. A late audit failure
rolls those writes back. The same key can succeed once, and a receipt for an
older appeal can never resolve a newer appeal or bypass current MFA or scope.

## Context and Orientation

[ADR 0014](../../adr/0014-backend-context-boundaries.md) and
[ExecPlan 082](082-moderation-report-decision.md) establish the
ownership seam. The staff route is
`POST /api/v1/admin/reports/:id/appeal/decision`. It takes `affirm` or
`reopen_review` plus a reason and returns the current appeal ID and status.
Staff authorizes and locks the report, validates fresh MFA and checks the
same key and digest before dispatching or rereading an authorized receipt.

## Architecture

Moderation receives the report and its current decision ID from the existing
locked read. Its application applies one conditional appeal update; only
`reopen_review` then changes the report to pending and clears its current
decision link. A private transaction-bound adapter issues the existing SQL.
Staff chooses new command versus a report-scoped appeal receipt read, and
records the receipt and audit only on a new successful decision.

## Plan of Work

Characterize existing behavior with a real disposable PostGIS stack before
moving the transition. Add an owner application test, wire the existing
Staff path through the new contract, and record the non-route command in
the operation map without changing HTTP route or owner tests.

## Concrete Steps

1. Before a mobile appeal exists, verify a fresh staff decision fails.
   On reopen, fail a scoped audit insert after appeal, report and receipt
   writes are visible. Assert those writes roll back and retry the same key.
2. A second final decision enables a separate appeal. Replay the first
   reopen with its old key; it must return the first receipt without
   changing the new appeal or report. Affirm the second appeal and verify
   it does not change the report or queue a notice. Deny both old receipts
   after losing current regional scope.
3. Move the command, retain the existing SQL and transaction, and exercise
   invalid action, no pending appeal, first-write failure and late report
   error with fake ports.
4. Record exact local and committed-head evidence.

## Validation and Acceptance

Verified on macOS arm64, Go 1.27.3 and Docker Compose with PostgreSQL/PostGIS
18/3.6 and Mailpit. All source and database fixtures were isolated.

- `git diff --check` and `GOTOOLCHAIN=go1.27.3 GOPROXY=off go test -count=1 ./...`
  from `backend/` passed. A targeted `go test -race -count=1` passed for
  Moderation and Staff applications and `platform/unitofwork`.
- `TestReportModerationIntegration` and `TestModerationActionsIntegration`
  passed on both unchanged #106 source with the new tests and the refactor
  candidate, with `ASOS_REPORT_MODERATION=1` and `ASOS_MODERATION_ACTIONS=1`.
  The runner required the named late rollback, old receipt, fresh step-up and
  scope tests to run and pass, rather than skip.
- All SQL literals in the staff report adapter match the base. No changes to
  OpenAPI, generated bindings, migrations or Staff transport.
- Server `make pr-check` passed on verification commit `0bdb804`: migration
  replay/integrity, backend lint/unit tests, OpenAPI and TypeScript contract
  checks, sqlc parity and 44 admin tests. Repeat on the final commit after
  moving the plan and record exact-head evidence in the PR.

No hosted, device, provider or live pilot proof is claimed.

## Risks and Mitigations

An old receipt is not authority and must not accidentally resolve an appeal
on a newer decision. Test permission revocation and the old receipt while a
new appeal is pending. Do not map storage errors to a durable denial once
an appeal has been written.

## Idempotence and Recovery

No data or migration step changes. Retrying a failed request commits the
decision once; replaying a committed one does not record another receipt,
audit or notice. A rollback restores only the previous code.

## Interfaces and Dependencies

Keep the existing `moderation.Review` bound to the Staff transaction. No
new service, provider, protocol, driver types in application contracts or
external side effects.

## Artifacts and Notes

Verified base and remote main: `42f046c9532ff84b436ec80e3be695e895e16914`.
ASOS-078/079 and their acceptance gates remain unchanged.
