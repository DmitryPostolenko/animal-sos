# ASOS-016 — Duplicate hints, following and witness observations

Status: Completed. Date: 2026-11-24.

## Purpose / Big Picture

Suggest recent public cases near a reporter's approximate point. A reporter can
publish a separate case or follow a possible match and add a witness
observation. The workflow serves the ASOS-016 portions of AC-21, AC-22 and AC-24.

## Non-Goals / Out of Scope

Staff merge, responder grants, moderation and notification delivery have
separate milestones.

## Progress

- [x] 2026-11-24: Confirmed the ASOS-015 base and read the duplicate and access contracts.
- [x] 2026-11-24: Implemented the public search, following and witness writes.
- [x] 2026-11-24: Connected mobile case suggestions and follow-up actions.
- [x] 2026-11-24: Passed Docker checks, 56 Android host tests and 60 iOS simulator tests.
  Both debug builds and Android lint passed.

## Surprises & Discoveries

The case schema already has an encrypted cursor, a private history projection
and an idempotency store. Migration 0007 stores the new relations. The PostGIS test fixture uses
explicit argument types to select the intended geography projection function.

## Decision Log

- 2026-11-24: Search the public point and time only, using a 300 m radius and a
  24-hour observation window. The mobile query quantizes the draft center.
- 2026-11-24: A new observation follows the case in the same transaction and
  adds one private event. The existing reporter grant controls note visibility.
- 2026-11-24: Unfollow operates on the caller's relation regardless of case
  visibility. An idempotent receipt never restores a removed relation.

## Outcomes & Retrospective

The Docker scenarios cover public matches, separate publication, concurrent
writes, state changes, private history and a late transaction rollback. The
shared tests cover approximate request coordinates, session changes and safe
retry feedback.

## Context and Orientation

The Go and PostGIS API serves public and reporter projections. Compose uses
the transparent case API adapter and keeps reporting drafts in Room.

## Architecture

Keep hints independent of report creation. Use the case and region state inside
the write transaction. Return only a 204 follow status or an observation receipt.
Store the private note separately from the safe event payload.

## Plan of Work

Implement the search, the two follow methods, the observation transaction and
the participant projection. Connect the mobile report flow and public case UI.

## Concrete Steps

- Add the 0007 schema, SQL and the four handlers.
- Query candidates using public geometry and a filter-bound cursor.
- Add a private event and a reference-based observation replay.
- Verify competing requests, access revocation and publication of a separate case.

## Validation and Acceptance

Run contract, SQL generation, lint and backend checks. Exercise the flows in
Docker with PostGIS and Mailpit. Run shared tests and Android/iOS builds for
the mobile change.

## Risks and Mitigations

Keep exact points out of the hint request. Recheck current public visibility
and session state before a new follow, observation or replay. Following alone
conveys no new read permissions.

## Idempotence and Recovery

Bind write keys to the operation, target and normalized request. Replay a
confirmed observation through its safe receipt. Unfollow remains idempotent.

## Interfaces and Dependencies

GET /cases/possible-duplicates, POST and DELETE /cases/{id}/follow,
POST /cases/{id}/observations, and the existing case detail and history grants.

## Artifacts and Notes

Verification details: docs/test-evidence/asos-016-case-follow-up.md.
