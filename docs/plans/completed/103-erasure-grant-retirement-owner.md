# ExecPlan 103: Route account-erasure grant retirement to Workforce

Status: Completed

## Purpose / Big Picture

Workforce owns the existing revocation of all active staff grants for an
account entering Erasure. Previously revoked and other accounts' grants
remain untouched. One transaction still fences the departing account
and preserves the privacy journal triggers.

## Non-Goals / Out of Scope

Do not change the single-grant role command, replay-by-grant CTE, timestamps,
cleanup, other owners' SQL, routes, schema, dependency versions, providers,
deployment or ASOS-078/079. Keep the 25 Rescue sites and four exceptions.

## Progress

- [x] 2026-12-15: Verify and isolate #126.
- [x] 2026-12-15: Characterize live grants, ordering, rollback and replay on #126.
- [x] 2026-12-15: Move only the existing UPDATE into Workforce on the same transaction.
- [x] 2026-12-15: Repeat the three real cohorts and run native/race checks.
- [x] 2026-12-15: Verify the committed local gate and repeat on the plan-only completion.

## Surprises & Discoveries

Account status change already revokes the staff session. The grant trigger
journals each NULL-to-revoked grant separately; it does not own that session
write. Compare the main file by ID and auxiliary rows by kind and grant ID.
During recovery the main account record precedes its triggered grant
records, so this UPDATE uses the recovery database clock. Do not substitute
the source grant timestamps for that existing behavior.

## Decision Log

- 2026-12-15: Bind one Workforce command to Erasure's existing unit of work.
  Move the exact SQL, keeping the database clock and statement order.

## Outcomes & Retrospective

Workforce owns the exact account-wide UPDATE; Erasure still orders the
workflow in its existing transaction. The ordinary single-grant role
command and the separate replay-by-grant operation are unchanged. No
wire, schema or release change.

## Context and Orientation

[ADR 0014](../../adr/0014-backend-context-boundaries.md) and the
[table inventory](../../../backend/internal/architecture/testdata/context-ownership.md)
assign privileged grants to Workforce. The
[recipient-inbox slice](102-erasure-recipient-inbox-owner.md)
established the preceding bound Delivery write. [Migration 0021](../../../backend/db/migrations/0021_deletion_retention.sql)
journals each qualifying grant transition.

## Architecture

Erasure marks the account, calls Delivery to clear the recipient's inbox,
then calls a bound Workforce command with the account ID. Use the same
`pgx.Tx` for Staff, account confirmation and serializable recovery.

## Plan of Work

First reproduce existing behavior with two active grants and a real MFA
staff session on a synthetic assignee. Exercise rollback after the
underlying grant trigger and independently verify direct intake and replay.
Then transfer the write and run the same evidence on the candidate.

## Concrete Steps

1. Seed two target grants, one historic target row and an active sibling
   account grant. Hold a synthetic real Push lease.
2. Require the mark, session fence and recipient purge to precede each
   grant update. Fail the main DB journal insert only after both actual
   grant-journal events; verify full rollback and no durable main file.
3. Retry the same request, confirm two grant transitions exactly once,
   preserve the controls, and prove replay is unchanged.
4. Transfer the exact UPDATE, verify the actual transaction wiring and
   rerun real tests, native/race checks and the exact committed local gate.

## Validation and Acceptance

`TestStaffDeletionIntegration`, `TestDeletionCleanupIntegration` and
`TestReplayRestoredSnapshot` passed on #126 with characterization-only
fixtures and on the candidate (macOS arm64, Go 1.27.3, disposable PostGIS
18/3.6):

- The Staff suite used read-only exact Linux API/worker binaries. A
  synthetic assignee had a real MFA Staff session, two live moderator
  scopes and a real leased push job. A scoped BEFORE UPDATE witness
  required Identity's status and staff-session fences and both Delivery
  cascades before either grant update. The late database fault fired
  only after both actual grant-journal rows and the matching Staff
  receipt/audit were visible, before a durable main file.
- The failed request restored the original physical grant and session
  rows, account, assignment, inbox, Push lease, decryptable synthetic
  token and receipt state; the existing Staff and mobile sessions
  remained usable. Same-key retry performed exactly two updates,
  created one main receipt/file, and left each grant's one journal row.
  Replay was physically unchanged. The historical target grant and the
  other account's live grant kept their complete rows and tuple versions.
- The direct cleanup fixture exercised a target and peer grant.
  Serializable recovery exercised two target grants and an untouched
  peer, proved the recovery-clock timestamps, compared both tuple
  versions on repeat and kept the preexisting replay-by-grant control.
- Native `GOTOOLCHAIN=go1.27.3 GOPROXY=off go test -count=1 ./...`
  passed 65 tested packages. Focused architecture, app, Workforce,
  Erasure, Delivery and unit-of-work race checks passed. Rescue remains
  at 25 protected writer sites and four exact registered foreign sites.
- The sole relocated SQL literal has exact byte parity with #126.
  Ordinary role revocation, separate journal replay SQL, cleanup,
  migrations, generated SQL and wire contracts stayed unchanged.

Committed `make pr-check` passed on `8b5d222`: PostGIS migrations,
backend lint/tests, all 119 OpenAPI operations, generated SQL/admin wire
parity and 44 admin tests. Only this plan moves or changes on the final
commit, which repeats the full gate. Its archived Linux API and worker
are compared with the actual tested read-only mounts. These synthetic
mounts are not evidence of crash durability or hosted/provider acceptance.
No real account, deployment, pilot or provider was used.

## Risks and Mitigations

Do not reuse the ordinary role command or backdate grants with a Go
timestamp. Inspect real grant-journal rows, not just a 401 or absent
projection. All fixtures use synthetic identities and local services.

## Idempotence and Recovery

Previously revoked grants keep their timestamps. Existing same-key and
ordered journal recovery behavior remain unchanged. No migration or
data repair is necessary to revert the move.

## Interfaces and Dependencies

Add one Workforce contract accepting the departing account ID. Erasure
receives a transaction binder from the app; no extra transaction or wire
interface.

## Artifacts and Notes

Verified base: `f29a7823994e42ae2d6b7bf929aa5ed28cfd6f59` (#126).
