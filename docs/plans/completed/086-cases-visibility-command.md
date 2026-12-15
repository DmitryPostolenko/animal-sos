# ExecPlan 086: Move case visibility orchestration into Rescue

Status: Completed

## Purpose / Big Picture

Rescue owns the coordinated case writes for staff hide, restrict and restore.
Moderation still supplies the pure decision policy, and Geo still owns the
safe public point calculation. Staff retains the current authorization and
projection workflow and commits all writes in the original transaction.

## Non-Goals / Out of Scope

Do not change visibility or eligibility policy, assignment outcomes, report
or appeal decisions, other moderation sanctions, SQL, migrations, wire
contracts, UI, deployments, providers or ASOS-078/079. Do not change the
Staff account-suspension coordination paths or the live pilot.

## Progress

- [x] 2026-12-15: Verify merged main at b0f3108 and isolate the branch.
- [x] 2026-12-15: Characterize approved and ordinary assignment behavior,
  old receipts and late audit rollback on unchanged #109.
- [x] 2026-12-15: Move the visibility recipe into Cases while retaining Staff's
  authorization and current staff detail on replay.
- [x] 2026-12-15: Verify native backend, targeted race, PostGIS baseline and
  candidate, and the committed-head server gate.

## Surprises & Discoveries

The original Staff recipe receives exact coordinates only to project a
public point, and a matching replay returns the current staff projection
rather than a saved response snapshot.
The architecture check rejects returning a function with a PostgreSQL
driver argument. The final binder receives the current transaction and
returns only the typed command. The visibility-only SQL stays in a Cases
mutation adapter rather than expanding the Staff read adapter allowlist.

### Existing ordinary-responder gap, not changed

The ordinary-responder matcher requires listed visibility. In the
characterization test, restrict keeps the active assignment but its
ordinary assignee loses case detail and chat access with 404 responses.
Restore returns access to the same assignment. The approved assignee
still has chat access while restricted. This discrepancy needs a separate
product decision about access and handling of the retained assignment.

## Decision Log

- 2026-12-15: Follow the visibility-only slice in ADR 0014 after ExecPlan 085.
  Keep Staff's scope, MFA, case lock, version, idempotency, receipt and audit
  ordering. Cases owns business writes and does not give Staff the exact
  point for the visibility recipe. Keep the existing Staff case detail
  projection itself unchanged.

## Outcomes & Retrospective

Cases now applies the visibility change, linked assignment release, events,
public position, and handoff or dispatch. The API binds its dependencies to
the original Staff transaction. Staff retains authorization, case locks,
version/replay, receipt, both audits and the private projection. A late
private-read audit failure rolls back the hide and its side effects. The
same key can retry, and a later replay reads the current restored projection
without repeating business writes. No policy or pilot acceptance change.

## Context and Orientation

[ADR 0014](../../adr/0014-backend-context-boundaries.md) defines the target.
[ExecPlan 085](085-delivery-responder-decision-notice.md) completed
the previous cross-owner write slice. The only HTTP entry point in scope is
`POST /api/v1/admin/cases/:id/moderation`. Account, message, media and
report moderation continue using their existing operations.

## Architecture

Staff passes the already locked case ID, region, status and version, plus
the authorized actor ID and action, to one Cases command bound to the same
transaction. Cases reads current visibility and the exact point internally,
uses the injected pure Moderation policy, and calls Geo only when the
existing relisting rule requires a public point. It owns version headroom,
revocation, visibility/location writes, the moderation event and the
handoff or dispatch. Staff retains both audits, the receipt and the current
private projection. Do not expose the underlying visibility storage calls
through a Staff-facing contract.

## Plan of Work

Characterize approved and ordinary assignees, rollback and replay with
disposable PostGIS. Transfer the Cases recipe and keep production SQL and
authorization byte-for-byte where applicable. Register the owner command in
the operation map without editing the HTTP route row.

## Concrete Steps

1. Verify an approved assignee retains chat when restricted. Reject a stale
   version and inject a late private-read audit failure after hide has
   changed visibility, released the assignment, made events/jobs/task,
   stored the receipt and written the moderation audit. Assert all those
   writes roll back and current access survives.
2. Retry the same hide key, verify closed private access and handoff, then
   restore and verify publication and dispatch. Replaying the old hide
   key must return current restored state without new business writes.
3. Verify the ordinary helper's current access through restriction and
   restore in a separate fixture. Document the gap, not a policy fix.
4. Move the recipe and test no-op, denied action, max-version headroom,
   sensitive/restricted projection, sequence and raw storage errors.
5. Save the exact local checks for the completed plan.

## Validation and Acceptance

Verified on macOS arm64, Go 1.27.3 and Docker Compose with disposable
PostgreSQL/PostGIS 18/3.6 and Mailpit:

- `git diff --check` and `GOTOOLCHAIN=go1.27.3 GOPROXY=off go test -count=1 ./...`
  from `backend/` passed. Targeted `go test -race -count=1` passed for
  Cases commands, Staff application and `platform/unitofwork`.
- Case/content moderation, report moderation and volunteer onboarding
  integration cohorts passed on unchanged #109 with the new tests and on
  the final candidate. The runner required the named late rollback, current
  projection replay, scope/fresh MFA and ordinary assignment subtests.
- The three embedded visibility SQL statements are byte-identical to the
  base, and the generated case queries are unchanged. No OpenAPI, migrations,
  UI or infrastructure changed. Shared account-suspension reads, clock
  and handoff still use the existing adapter.
- Server `make pr-check` passed on verification commit `885b850`: migration
  integrity/replay, backend lint and unit tests, OpenAPI and TypeScript
  checks, sqlc parity and all 44 admin tests. Repeat on the final commit
  after moving the plan and record exact-head evidence in the PR.

No hosted, device, provider or live pilot proof is claimed.

## Risks and Mitigations

Do not convert a storage failure after release into a committed denial.
Retain the existing no-op before the version limit check and reserve two
increments for hide with a release. Only the previous allowlisted public
projection may call Geo. Replay must recheck current scope and continue to
produce the current staff detail with no new business writes.

## Idempotence and Recovery

No schema or data recovery step is needed on rollback. The receipt and
both audits remain in the same transaction as case writes. A late failure
leaves the same key retryable; a successful reread adds only the existing
private-read audit.

## Interfaces and Dependencies

Same Staff transaction, Moderation policy, Geo contract and case/revocation
adapters. No new library, protocol, integration or provider.

## Artifacts and Notes

Verified base and remote main: `b0f310808f42100d07b4385290031f60a390b145`.
ASOS-078/079 and their acceptance gates remain unchanged.
