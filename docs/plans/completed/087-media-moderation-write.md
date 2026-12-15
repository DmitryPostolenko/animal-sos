# ExecPlan 087: Move the media moderation write into Rescue.Media

Status: Completed

## Purpose / Big Picture

Rescue.Media owns the state change for a staff media moderation decision.
Staff retains the current authorization, moderation policy check, receipt
and audit. A media block, grant invalidation and the Staff records still
commit in one transaction.

## Non-Goals / Out of Scope

Do not change report, case, message or account decisions, the media queue
or streams, product policy, response DTOs, object storage, schema, SQL,
migrations, UI, deployment, provider settings or ASOS-078/079. Do not move
review reads, grant issuance or retention in this slice.

## Progress

- [x] 2026-12-15: Verify and isolate #110 at 38f8c97.
- [x] 2026-12-15: Characterize late rollback, same-key race, current
  projection replay, current authorization and processing fence on #110.
- [x] 2026-12-15: Move the exact write and bind the Media port to the
  current Staff transaction.
- [x] 2026-12-15: Verify native and race tests, focused PostGIS/media,
  storage-off smoke, exact SQL parity and the server gate.

## Surprises & Discoveries

The same update can invalidate mobile and staff grants. It also invokes a
BEFORE trigger that changes queued or processing media to failed on block;
the current API returns the resulting state rather than echoing its input.

## Decision Log

- 2026-12-15: Take the distinct media sanction after ExecPlan 086 in ADR 0014.
  Keep the existing policy and exact sequence. Inject the writer independently
  of optional object storage so the admin decision remains available when
  upload and stream routes are disabled.

## Outcomes & Retrospective

The Media adapter owns the single existing write. The public response and
scope checks are unchanged. A late audit failure restored the prior media
state, both grants and the receipt count; the same key then committed one
block with one new receipt and audit. A previously successful allow key
returned the current blocked state without new writes. A block during
processing returned failed and cleared the lease via the original triggers.

## Context and Orientation

[ADR 0014](../../adr/0014-backend-context-boundaries.md) assigns the
`case_media` table to Rescue. [ExecPlan 086](086-cases-visibility-command.md)
covered the case visibility decision. This plan covers only
`POST /api/v1/admin/media/:id/decision` (`moderate_media`). Its existing
Moderation adapter reads review scope and locks and also updates the target
media; only the update is moving.

## Architecture

Staff checks credentials, fresh MFA, current regional scope and the case then
media locks, reads the current row, checks the replay digest, then evaluates
the pure `StaffMediaState.Allows` policy. For a fresh allowed decision Staff
calls one Media contract method with the locked media ID, moderation state and
sensitivity. It uses the typed storage result in the existing response and
records the unchanged receipt/audit. The composition root supplies the Media
writer on the current Staff transaction, without a new pool or object store.

## Plan of Work

Characterize behavior on #110 in a private TLS media fixture. Move the existing
`UPDATE ... RETURNING` and no other database calls from the Moderation
adapter to the Media write adapter. Keep the current error mapping.

## Concrete Steps

1. Issue responder and Staff grants, then inject a scoped synthetic audit
   error only after a blocked media state, both grant removals and its
   Staff receipt are visible in the decision's transaction.
2. Assert 503 and read the original ready/allowed state, grant counts and
   Staff records. Prove the old stream still works. Retry the same key and
   prove one block, one receipt and one moderation audit. Replay the prior
   allow key and prove the current blocked state and no new effects.
3. Check a block of processing media returns failed and clears the existing lease.
4. Move the write and bind it without an object store. Run the same tests
   against the candidate along with native backend and committed-head checks.

## Validation and Acceptance

Verified on macOS arm64, Go 1.27.3 and disposable Docker Compose with
PostgreSQL/PostGIS 18/3.6, Mailpit and private HTTPS synthetic media:

- `ASOS_MODERATION_MEDIA=1 ASOS_REPORT_MEDIA=1 go test ./internal/integration -run '^Test(ReportMediaTarget|ModerationMedia)Integration$' -count=1 -v`
  ran in `media-test` on #110 with the characterization tests and on the
  candidate. Late audit rollback, concurrent retry, old allow replay,
  current scope and MFA, and trigger-adjusted processing all passed.
  `ASOS_MEDIA_ACCESS=1 go test ./internal/integration -run '^TestMediaAccessIntegration$' -count=1 -v`
  also passed both existing mobile and Staff stream access scenarios.
- An isolated synthetic HTTP smoke test without any object server
  (`MEDIA_STORAGE_MODE=off`) confirmed that mobile media access stayed off,
  the admin decision and replay returned the fenced state, and Staff
  recorded one receipt and audit.
- `GOTOOLCHAIN=go1.27.3 GOPROXY=off go test -count=1 ./...` passed under
  `backend/`; the targeted Staff application, API wiring and unit-of-work
  race suite passed. The Staff owner-port test failed before the switch as
  expected and passed after it. `git diff --check` was clean.
- The exact embedded `UPDATE ... RETURNING` and the remaining Moderation
  adapter source match #110. There are no schema, generated, API, UI or
  infrastructure changes.
- `make pr-check` passed on verification commit `c75b8f4`: migration
  integrity/replay, backend lint and tests, 119 OpenAPI operations,
  generated SQL and admin wire parity, and all 44 admin tests. Repeat on
  the final plan-only amend and report exact-head results in the PR.

No hosted, device, provider or live pilot proof is claimed.

## Risks and Mitigations

Preserve the current case-before-media lock order and replay-before-policy
sequence. Return the row after PostgreSQL triggers. Pass technical errors
through; a missing receipt or audit must not commit storage side effects.

## Idempotence and Recovery

A post-update error rolls back the media write, grant deletion and Staff
receipt. The same key stays retryable. Successful replay uses current
state and authorization, without repeating the update or audit.
No schema rollback or data migration is needed.

## Interfaces and Dependencies

A typed Media write interface and a constructor that takes the existing
Staff transaction. No new dependency, service, protocol or configuration.

## Artifacts and Notes

Verified base: `38f8c973022437099f7ac3c2e6e885cd9debaa39` (#110).
