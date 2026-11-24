# ASOS-013 — Case publication and transactional outbox

Status: Completed. Date: 2026-11-24.

## Purpose / Big Picture

An authenticated reporter can publish a confirmed SOS in an enabled region.
A lost response or concurrent retry recovers the original case without another
publication event or dispatch job. Depends on ASOS-012 and covers the server
portion of FR-REPORT-01–05 and AC-04–06.

## Non-Goals / Out of Scope

Mobile publication and draft retention are ASOS-015. Browsing and updates are
ASOS-014. Dispatch processing, notifications and photos are later tasks.

## Progress

- [x] 2026-11-24: Reviewed the contract, authentication and coverage helpers.
- [x] 2026-11-24: Added the schema, request validation, authorization and transaction.
- [x] 2026-11-24: Passed Docker verification for publication and retries.

## Surprises & Discoveries

Identity already records Terms and Privacy versions. The publish command also
needs a versioned assertion that the reporter accepted the current UGC rules.

## Decision Log

- 2026-11-24: Publish only on opt-in local stacks with enabled coverage. Public
  config exposes the effective service mode and current UGC rules version.
- 2026-11-24: Bind the HTTP key and durable draft ID to the normalized command
  via separate domain-scoped HMAC digests. Rebuild the response from committed
  authorized state. Retain the HTTP key for 24 hours and the draft digest for
  the lifetime of the case.
- 2026-11-24: Serialize one account's creation commands with its existing
  identity row lock. Reuse the ASOS-012 region lock in the publication
  transaction. Keep exact location and report text in separate tables.

## Outcomes & Retrospective

Docker verified one publication after a lost response or concurrent retry and
a full rollback after an outbox insert failure. The API returns an authorized,
uncached owner view. ASOS-014 adds safe reads and edits. ASOS-015 connects the
mobile draft to publication.

## Context and Orientation

Go/Gin API, pgx/sqlc and real PostGIS run in Docker. Existing email sign-in
records accepted versions and uses the account lock for session revocation.

## Architecture

The POST /cases handler validates a normalized command and uses one pgx
transaction to authorize, check policy and replay, resolve coverage, and insert
the case, private data, event, outbox job and result reference. Return 201 only
after commit. The outbox job points to the event rather than copying private data.

## Plan of Work

Add the schema and generated queries, then implement parsing, protected
publication, configurable reporting and Docker integration scenarios.

## Concrete Steps

Add migration 0005 and case queries. Register POST /cases and test with
Mailpit sessions, synthetic regions and real database constraints.

## Validation and Acceptance

Run the contract, SQL generation, lint, backend and Docker integration checks.
Verify no-photo creation, validation and authorization, two kinds of replay
and conflict, a concurrent retry and transaction rollback.

## Risks and Mitigations

Keep exact positions and user text out of logs, events and outbox. Recheck
session state under lock. Limit new submissions per reporter and leave
the local default in read-only mode.

## Idempotence and Recovery

A failed transaction leaves no success record or job. Preserve case rows on
application rollback. Use the same draft and HTTP key after an unknown result.

## Interfaces and Dependencies

Mobile bearer sessions, published Terms and UGC versions, PostGIS region
coverage, ParticipantCase and a queued outbox event reference.

## Artifacts and Notes

[Verification evidence](../../test-evidence/asos-013-case-publication.md).
