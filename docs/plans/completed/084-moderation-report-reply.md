# ExecPlan 084: Move the manual report reply into Moderation

Status: Completed

## Purpose / Big Picture

Moderation owns the approved response template for a report's current status
and queues exactly one safe notice for the complaint reporter. Staff keeps
current regional authorization, CSRF, replay, its receipt and audit in the
same caller-owned PostgreSQL transaction.

## Non-Goals / Out of Scope

Do not change report intake, report or appeal decisions, sanctions, SOS state,
delivery, SQL, migrations, wire contracts, UI or deployment. Do not add fresh
MFA as a requirement for manual replies. Leave ASOS-078/079 and the live pilot
paused. A new ownership guard or responder/assignment routing is a separate slice.

## Progress

- [x] 2026-12-15: Verify merged main at 90bec6c and isolate the branch.
- [x] 2026-12-15: Characterize late audit rollback, exact replay, privacy and
  permission behavior against the unchanged #107 API on PostGIS.
- [x] 2026-12-15: Move only the new reply command behind the Moderation contract
  and test the complete template matrix and the storage error path.
- [x] 2026-12-15: Verify native backend tests, targeted race, both focused
  PostGIS runs and the committed-head server gates.

## Surprises & Discoveries

The recipient is the complaint reporter, which can differ from the SOS author.
The reply queues a row in `moderation_notices`, not a case event or case outbox
job. The database-assigned creation time is persisted in the notice and
reread for exact replay.
The Staff audit reason participates in the request digest but never goes into
the notice. A replay can remain valid after the report status changes.

## Decision Log

- 2026-12-15: Follow the manual-reply-only slice in ADR 0014 after ExecPlan
  083. Keep Staff replay separate from the new-write command: replays verify
  current authority and the original digest but do not reapply the template
  matrix against a newer report status.

## Outcomes & Retrospective

Moderation now owns the template matrix and notice write. Staff retains
its authorization, private audit reason, request digest, scoped receipt read
and audit. A late audit failure rolls back the notice and receipt; concurrent
retry commits exactly one. The same receipt survives delivery and reopening
the complaint, while a fresh incompatible template and replay after revoked
scope fail. The notice reaches only the complaint reporter's in-app inbox,
with no case outbox or push job. No product, deployment or pilot acceptance change.

## Context and Orientation

[ADR 0014](../../adr/0014-backend-context-boundaries.md) and
[ExecPlan 083](083-moderation-appeal-decision.md) establish
the boundary. This slice is only
`POST /api/v1/admin/reports/:id/reply`. It accepts `message_key` and a
trimmed operational `reason`; the response stays 202 with notice ID,
`queued` and creation time. See the current
[OpenAPI contract](../../../contracts/openapi.yaml).

## Architecture

Staff resolves scope, locks the report and its current region as required,
and checks actor, operation, idempotency key and full command digest. On a
matching replay Staff calls the notice read bound to original notice ID,
report ID and current complaint reporter ID. On a fresh request Moderation
receives only the locked current report ID/status, its reporter ID and
approved message key. It owns the status/template policy and inserts the
notice through a transaction-bound adapter. Staff records the receipt and
audit (including the private reason) before committing.

## Plan of Work

Run new behavior tests against unchanged #107 source and isolated PostGIS.
Move only the new queue operation and its policy. Keep SQL and the Staff
workflow in place; register the separate Moderation command in the
operation map without changing the HTTP row.

## Concrete Steps

1. After resolving a complaint filed by an assignee, inject a late audit
   failure only when notice and receipt are already visible. Verify both
   roll back, then retry the same key concurrently and get one identical
   notice receipt. Verify the correct recipient and no case outbox changes.
   Project the manual notice in the disposable inbox and confirm it remains
   private and creates no push job.
2. Prove CSRF remains required, the operation works without fresh step-up,
   normalized reason replays, and a different valid reason conflicts.
3. Reopen the report via its independent appeal path. Replay the stored
   receipt without revalidating the template; a new key with the same
   now-incompatible template must fail. Revoke the reply operator's regional
   access while leaving their session active and confirm replay is denied.
4. Move policy and write, add owner tests, run baseline and candidate checks,
   and preserve the evidence from the final commit.

## Validation and Acceptance

Verified on macOS arm64, Go 1.27.3 and Docker Compose with isolated
PostgreSQL/PostGIS 18/3.6 and Mailpit:

- `git diff --check` and `GOTOOLCHAIN=go1.27.3 GOPROXY=off go test -count=1 ./...`
  under `backend/` passed. Targeted `go test -race -count=1` passed for
  Moderation and Staff application packages and `platform/unitofwork`.
- `TestReportModerationIntegration` and `TestModerationActionsIntegration`
  passed on unchanged #107 source with the new tests and on the candidate,
  with `ASOS_REPORT_MODERATION=1` and `ASOS_MODERATION_ACTIONS=1`. The runner
  verified the named late rollback, reason replay, private inbox, reopening
  and scope subtests ran rather than skipped.
- All embedded staff report adapter SQL literals are unchanged. There are
  no changes to contracts, migrations, generated bindings, UI or infrastructure.
- Server `make pr-check` passed on verification commit `eaa52db`: migrations,
  backend lint and unit tests, OpenAPI and TypeScript contract checks, sqlc
  parity and 44 admin tests. Repeat on the final commit after moving the
  plan; record the exact head with its evidence in the PR.

No hosted, device, provider or live pilot proof is claimed.

## Risks and Mitigations

An idempotency key is not permission, and an old template must not be queued
again after the report status changes. Never use the SOS author as the
recipient. A technical failure after creating a notice must abort the
transaction, not become a committed policy denial.

## Idempotence and Recovery

No data change or migration is required on rollback. A failure does not
consume the key. An authorized replay of a committed notice returns the
original ID, state and creation time without a second notice or audit.

## Interfaces and Dependencies

Reuse the existing Staff-bound Moderation review adapter. No new endpoint,
provider, driver in the application contract or external effect.

## Artifacts and Notes

Verified base and remote main: `90bec6c1381a404ed7c2e04d45a6f54bd48fe0c3`.
ASOS-078/079 and their acceptance gates remain unchanged.
