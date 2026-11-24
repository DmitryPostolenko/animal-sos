# ASOS-018 — Atomic case claim and release

Status: Completed. Date: 2026-11-24.

## Purpose / Big Picture

A currently eligible responder can claim an open case, coordinate through a
private participant projection and release the assignment with a reason.
Implement the ASOS-018 portions of AC-07–10 and AC-21.

## Non-Goals / Out of Scope

Staff assignment, progress, terminal outcomes, chat, media and block commands
have separate milestones. The worker will deliver recorded intents later.

## Progress

- [x] 2026-11-24: Verified the eligible-responder base and reviewed access rules.
- [x] 2026-11-24: Implemented assignments, claim, release and current grants.
- [x] 2026-11-24: Connected mobile claim and release. Docker confirmed one
  success and nineteen conflicts for twenty concurrent authenticated requests.
- [x] 2026-11-24: Passed Docker validation, the Android build and 67 host
  tests, and the iOS build and 71 simulator tests.

## Surprises & Discoveries

The current case API has separate safe and reporter views. Responder matching
and role verification are available. The accepted list is awaiting assignments.

## Decision Log

- 2026-11-24: Enforce a single active assignment in PostgreSQL and bind replay
  to the specific assignment. Derive all projections from the current grant.
- 2026-11-24: Check pause for new claims only. Revoke incompatible assignments
  when scoped staff changes approval, capabilities or the approved area.
- 2026-11-24: Bind phone disclosure consent to the current assignment.
  A release leaves the historical assignment and a safe receipt.

## Outcomes & Retrospective

Docker confirms concurrent claim, permission changes, idempotent recovery and
transaction rollback. Active assignment grants and phone consent are rebuilt
from current state before serving private detail.

## Context and Orientation

The application uses Compose/KMP, Go/Gin and PostGIS. Mobile and staff
authentication use Mailpit in development. The worker stores pending outbox
work and does not deliver external notifications in this milestone.

## Architecture

Lock the authenticated account, its responder profile and the case in that
order for new claims. A case row serializes assignment, version and event
changes. A partial unique index provides the final assignment safeguard.
Use a single matching predicate for discovery, claims and current grants.

## Plan of Work

Add the assignment schema and transition queries. Expand participant reads and
reporter editing. Add mobile actions and validate with real database races.

## Concrete Steps

- Persist active and ended assignments and expiry-scoped replay references.
- Recheck roles, coverage, moderation and blocks before claim or reading.
- Record release, case version, dispatch generation, event and outbox together.
- Check consent and compatible edits against the active assignment.
- Exercise the current private scope from both mobile lists and case detail.

## Validation and Acceptance

Run Docker integration with twenty competing authenticated responders and
synthetic coverage. Verify rollback, stale version and release replay.
Run normal Docker, Android and iOS checks without provider keys.

## Risks and Mitigations

Use assignment-bound consent and private cursors. Never copy private fields
into replay records, safe event payload or outbox. Recheck eligibility under
the case lock and refresh the active grant on reads.

## Idempotence and Recovery

Keep replay records tied to actor, operation, case, version, normalized command
and the assignment ID. Return a currently allowed view after a replay.
Mobile preserves only the in-session command and refreshes before retry.

## Interfaces and Dependencies

POST /cases/{id}/claim and /release, GET /cases/{id} and /events, PATCH /cases/{id},
GET /me/cases and /responder/cases. ASOS-013 and ASOS-017 supply cases and eligibility.

## Artifacts and Notes

Verification details: docs/test-evidence/asos-018-atomic-case-assignment.md.
