# ASOS-014 — Safe case listing, map and updates

Status: Completed. Date: 2026-11-24.

## Purpose / Big Picture

Make published SOS cases discoverable through safe list and map queries. A
reporter can read their own case and history, and update it with a case version.
This implements the ASOS-014 portion of AC-21, AC-22 and AC-36.

## Non-Goals / Out of Scope

Mobile screens are ASOS-015. Responder eligibility, assignments, messaging,
terminal transitions, moderation workflows and notification delivery have their
own tasks. The map client can cluster the safe points in the pilot.

## Progress

- [x] 2026-11-24: Selected ASOS-014 on the merged ASOS-013 base and checked the API and access rules.
- [x] 2026-11-24: Implemented public and reporter reads and versioned reporter edits.
- [x] 2026-11-24: Passed the contract, backend and Docker integration checks.

## Surprises & Discoveries

The existing case schema stores a version and separate safe and exact points.
The public route also needs cursor binding and an upper bound on the full
permitted viewport before pagination. The disposable case tests need their own send budget
when multiple suites share a Compose source address.

## Decision Log

- 2026-11-24: Reuse the PostGIS public point for all map filtering and ordering,
  and use authenticated encrypted cursors bound to filters or grants.
- 2026-11-24: Implement the access grants available in the current schema.
  A reporter retains read access to a terminal report within the design
  retention window. Assignment-only grants wait for the assignment schema.

## Outcomes & Retrospective

Public queries, participant reads and reporter edits pass with real PostGIS
and Mailpit. The rollout leaves mobile views and responder grants to later
milestones. Regional policy constrains radius results; the API returns a
zoom-in error before paging an oversized viewport.

## Context and Orientation

The Go API, SQLC, PostGIS and Mailpit run in Docker. ASOS-013 introduced the
case tables and an owner projection. The product uses strict OpenAPI DTOs.

## Architecture

Register a public list, grant-dependent detail and history, and private
reported cases. Apply per-operation cursor scopes and separate public DTOs.
A patch locks the active session and case, checks for a committed retry before
checking the expected version, and writes state, event and outbox together.

## Plan of Work

Implement the public viewport and cursor, then join the reads and edits through
the existing case service. Add the new scenarios to the disposable Compose suite.

## Concrete Steps

- Apply the public active filter before PostGIS bounds and count limits.
- Recheck the current account and case access for private reads and retries.
- Update separate public and exact locations within the existing enabled region.
- Verify the wire results, ties, outbox reference and rollback in Docker.

## Validation and Acceptance

Run the contract, SQL generation, lint, backend and integration checks.
Use synthetic cases to exercise access, hidden projections, spatial probing,
viewport limits, pagination, a concurrent stale edit and a replay after revocation.

## Risks and Mitigations

Use only the public point for public spatial work. Return cache-control
protection on projection-dependent responses. Event and outbox records omit
coordinates and private text. Reference the stored case on replay.

## Idempotence and Recovery

Update keys expire after 24 hours. A replay uses current authorization. A new
key with an old version returns VERSION_CONFLICT. Roll back the write and event
together if the outbox insert fails.

## Interfaces and Dependencies

GET /cases, GET /me/cases, GET /cases/{id}, GET /cases/{id}/events,
and PATCH /cases/{id}. Real PostGIS and Mailpit in Docker.

## Artifacts and Notes

[Verification evidence](../../test-evidence/asos-014-case-views.md).
