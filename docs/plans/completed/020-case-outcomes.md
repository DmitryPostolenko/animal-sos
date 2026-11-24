# ASOS-019 — Case progress, outcomes and operator coordination

Status: Completed. Date: 2026-11-24.

## Purpose / Big Picture

Record the phases of assistance and a concrete outcome. Give a scoped
operator the tools to manage assignment, closure, reopening and duplicates.
Cover the ASOS-019 portions of AC-11, AC-12 and AC-36.

## Non-Goals / Out of Scope

Private chat, media, complaint workflows, external notification delivery and
no-response automation have separate milestones.

## Progress

- [x] 2026-11-24: Verified the merged assignment base and lifecycle contract.
- [x] 2026-11-24: Implemented lifecycle commands and current terminal grants.
- [x] 2026-11-24: Connected the mobile timeline and staff workspace. Android
  passed 71 tests, iOS passed 75 and the staff console passed eight.
- [x] 2026-11-24: Passed the full Docker suite, mobile builds and client tests.

## Surprises & Discoveries

Current assignment locks serialize each case. The schema already separates
public and private events and supports transaction-safe outbox records.

## Decision Log

- 2026-11-24: Record an idempotent milestone per assignment and type. Save
  explicit outcomes and a private note. End assignments at closure.
- 2026-11-24: Give the closing assignee a separate safe projection for seven
  days, subject to current policy. Bind the event to that closure.
  Include eligible summaries in the accepted list beside current assignments.
- 2026-11-24: A duplicate merge links records while preserving both histories.
  It advances both versions under locks ordered by case ID.

## Outcomes & Retrospective

The Docker and client checks confirm scoped case operations, immutable
progress and outcome events, limited closure access, independent source and
target histories, staff review requests and rollback on outbox failure.

## Context and Orientation

The Go API, PostGIS, Mailpit and React staff workspace run in Docker.
Mobile uses a current-owner session and distinct case projections.

## Architecture

Persist case, assignment, event, request receipt and outbox updates in one
transaction. Staff mutations recheck scope, fresh MFA and CSRF. Reporter and
assignee reads preserve their role and assignment boundaries.

## Plan of Work

Add the lifecycle state and transition primitives. Connect the reporter,
assignee and staff routes and clients. Validate status, replay and privacy
over real PostGIS and Mailpit.

## Concrete Steps

- Register progress, completion, cancellation and reopening requests.
- Add short terminal summaries, limited history and transition replay.
- Add the staff queue, versioned actions and two-case duplicate merge.
- Display the consented timeline and current actions in each client.

## Validation and Acceptance

Use the Docker suite for transaction atomicity, access constraints, terminal
grants, event uniqueness and stale versions. Run staff build and tests and
Android and iOS checks without provider keys.

## Risks and Mitigations

Separate private notes and exact location from the terminal view and outbox.
Close the active grant before emitting the terminal event. Preserve source
case history and current permissions when replaying duplicate merge.

## Idempotence and Recovery

Bind a mobile operation to its actor, key, case, version and normalized
command. Preserve review receipts. Recheck current case, assignment and
staff scope before returning the corresponding result.

## Interfaces and Dependencies

/cases/{id}/progress, /complete, /cancel, /reopen-request, /events and
/admin/cases. ASOS-016 supplies witness history and ASOS-018 supplies
assignment lifecycle and private grants.

## Artifacts and Notes

Verification details: docs/test-evidence/asos-019-case-outcomes.md.
