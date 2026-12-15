# ExecPlan 082: Move the report decision into Moderation

Status: Completed

## Purpose / Big Picture

Moderation decides a pending report and records its notice. Staff still
authenticates the actor, locks current scope, checks fresh step-up and replay,
and records the authoritative receipt and audit. Keep all writes in one
PostgreSQL transaction.

## Non-Goals / Out of Scope

Do not change report intake, appeals, manual replies, sanctions, SOS state,
database schema, SQL, wire contracts, the package layout, delivery behavior,
or any pilot/ASOS-078–079 step. No new dependencies or deployments.

## Progress

- [x] 2026-12-15: Verify main at 94d65d8 and isolate the source tree.
- [x] 2026-12-15: Characterize late audit failure and scoped decision replay
  on PostGIS with the pre-change #105 API.
- [x] 2026-12-15: Move the pending transition and notice behind the Moderation
  contract; add fake-port application tests for outcomes and failures.
- [x] 2026-12-15: Verify native tests, targeted race checks, PostGIS behavior
  and the committed-head server PR suite.

## Surprises & Discoveries

The existing integration test rejected the notice insert, not a subsequent
receipt/audit failure. Its out-of-scope replay covered a manual reply, not the
decision receipt. The decision notice is not a case outbox job.
The application inventory requires a non-route entry for the Moderation
command; the Staff route row is unchanged.

## Decision Log

- 2026-12-15: Keep the transaction and lock order from ADR 0006 and the
  target ownership in ADR 0014. Move just the new-decision command; Staff
  controls which authorized receipt to replay.

## Outcomes & Retrospective

Moderation applies a pending decision and inserts one notice. Staff retains
locking, permission checks, step-up, replay, the receipt and audit.
The late audit fault leaves none of the attempted writes, and the same key
then returns the one committed decision to both retrying requests. Neither
a moved case nor a revoked grant allows a previously authorized replay.
No change to product, deployment or pilot acceptance.

## Context and Orientation

[ADR 0014](../../adr/0014-backend-context-boundaries.md) and
[ExecPlan 081](081-backend-context-boundaries.md) define the ownership seam.
The operation
is `POST /api/v1/admin/reports/:id/decision` (route `/reports/:id/decision` within
the staff API group). Preserve `uphold`/`dismiss`, current authorization,
CSRF, fresh step-up, decision fields, errors, and existing tests. See the
[specification](../../specification.md#85-complaints-and-blocking) for the
separate report and sanction behavior. Before this slice, Staff sequenced
the writes exposed by the Moderation storage contract.

## Architecture

Moderation receives the already locked report's ID, status and reporter
with the actor and decision input. Its application checks the transition,
inserts one decision, sets report status, writes one reporter notice and
reads the result through a transaction-bound adapter. Do not expose the
three storage steps in the cross-module contract. Staff keeps replay and
maps the transition denial to the existing API response. A plain storage
error at any stage aborts the outer transaction.

## Plan of Work

First prove rollback after notice insertion and revocation on replay in
`backend/internal/integration/reports_test.go`. Then change only the
Moderation domain/application, its staff PostgreSQL adapter, the existing
contract, and the Staff decision call and tests. Extend the operation map
and standards without changing operation registration.

## Concrete Steps

1. Add a scoped temporary audit write failure. Confirm 503, unchanged report,
   and no decision, automatic notice, receipt or success audit. Remove the
   fault; retry the same key and assert exactly one committed set.
2. Revoke the original moderator's grant while a different regional grant
   keeps the session valid. Confirm the original decision replay returns
   not found and is audited, with no duplicate effects.
3. Relocate the write sequence into the Moderation application. Keep read
   replay separate; preserve all SQL and transaction/authorization order.
4. Run native checks, real disposable PostGIS integration and committed-head
   server PR checks; record environment and results.

## Validation and Acceptance

Verified from an isolated, then-clean checkout on macOS arm64, Go 1.27.3 and
Docker Compose, with PostgreSQL/PostGIS 18/3.6 and Mailpit:

- `git diff --check` and `GOTOOLCHAIN=go1.27.3 GOPROXY=off go test -count=1 ./...`
  under `backend/` passed. Targeted `go test -race -count=1` passed for
  Moderation and Staff application packages and `platform/unitofwork`.
- `TestReportModerationIntegration` and `TestModerationActionsIntegration`
  passed, with `ASOS_REPORT_MODERATION=1` and `ASOS_MODERATION_ACTIONS=1`, on
  two disposable projects: test-only baseline at `94d65d8` and the candidate.
  Both executions confirmed the named late-audit and moved-region subtests
  ran; an integration skip would fail the validation.
- Server `make pr-check` passed on verification commit `9f0419c`:
  migration replay and integrity, backend lint and unit tests, OpenAPI and
  TypeScript contracts, sqlc parity, and all 44 admin tests. Re-run the
  committed-head check after completing the plan; record that head in the PR.
- All 15 embedded SQL statements in the report adapter match the baseline.
  No OpenAPI, generated bindings, migration or staff transport changed.

No mobile/device, provider, hosted CI or live pilot proof is claimed.

## Risks and Mitigations

A technical failure must not become a committed denial: the late audit
fault exercises that boundary. An idempotency key is not permission: apply
the current scope and step-up checks before reading or returning a receipt.
Keep the Staff-to-Moderation input tied to the same report lock and pool.

## Idempotence and Recovery

Do not add a migration. Rolling back the deployment restores the previous
code without changing persisted state, keys, or receipts. A failed request
with a clean retry remains safe and a successful authorized replay creates
no further notice or audit of success.

## Interfaces and Dependencies

Keep the existing PostgreSQL/PostGIS and same composition entrypoints.
Use the pre-existing Moderation review store bound to the Staff transaction.
Add no HTTP endpoint, driver type to an application contract, external
provider, or coordinator.

## Artifacts and Notes

Baseline main and origin/main: `94d65d8f1c472406db0171e6875aa82baaf2214e`.
ASOS-078 and ASOS-079 remain unchanged.
