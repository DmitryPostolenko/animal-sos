# ASOS-051 — Withdraw reporter contact while a volunteer is viewing the case

Status: Completed

## Purpose / Big Picture

Exercise AC-21 on Android with a live assignment. A volunteer must see a reporter's number only during explicit sharing. Withdrawing the number must preserve the rest of the assignment.

## Non-Goals / Out of Scope

No external contacts, notifications, provider credentials, changes to assignment rights or physical release acceptance.

## Progress

- [x] 2026-12-12 — Check the coverage of the ASOS-048 sign-in scenario and locate the foreground refresh path.
- [x] 2026-12-12 — Verify both Android roles and read the resulting assignment and event counts.
- [x] 2026-12-12 — Run the focused consent integration test in a separate Docker project.

## Surprises & Discoveries

The previous Android test signed out and opened the case again to observe each change.

## Decision Log

2026-12-12 — Coordinate two debug emulators. Allow only the reporter to change consent. Keep the assignee on the same detail without manual refresh.

## Outcomes & Retrospective

The volunteer saw the shared number appear and disappear without reopening the detail. Chat, location and the current assignment remained available. Staged access checks are still open.

## Context and Orientation

ASOS-015, ASOS-018 and ASOS-048 provide the report, claim and assignment-specific contact controls. Reuse the pilot journey helpers for synthetic sign-in and the Docker API.

## Architecture

Use the existing versioned case PATCH from ReporterEditPanel and foreground assignment reads in CaseAssignmentController. The server checks the active assignment. Keep cross-device coordination in test code.

## Plan of Work

Add an opt-in test that publishes and claims a case, grants contact access, observes it on the open detail and withdraws consent. Verify phone removal with positive checks for retained private access.

## Concrete Steps

Use a clean isolated Compose stack with reports enabled and the DEMO region. Assemble debug and instrumentation APKs offline. Run two API 36 emulators with Mailpit and inspect only aggregate state in PostGIS.

## Validation and Acceptance

Check the same case before, during and after consent. Never count a missing detail, sign-out or lost network as proof of successful withdrawal.

## Risks and Mitigations

Use synthetic data only. Coordinate with bounded waits and technical signals. Exclude credentials, form contents and private details from logs.

## Idempotence and Recovery

Start with a new run identifier and clean test clients. Remove only the isolated project and test devices after the checks.

## Interfaces and Dependencies

No API, schema, role or permission changes planned. Existing access rules, transaction and idempotency checks remain in force.

## Artifacts and Notes

[Commands, evidence and release limits](../../test-evidence/asos-051-live-contact.md).
