# ASOS-024 — No-response flow and staff queues

Status: Completed. Depends on ASOS-017 and ASOS-023.

## Purpose / Big Picture

Show reporters a clear waiting or no-candidate state and the current regional
contacts. Give scoped staff an actionable record when a case needs attention and
safe operational job controls.

## Non-Goals / Out of Scope

External operator channels, live pilot contacts, provider credentials and wider
dispatch waves. Preserve existing assignment and case lifecycle rules.

## Progress

- [x] 2026-11-25: Mapped the existing dispatch, staff and contact contracts.
- [x] 2026-11-25: Added generation-fenced response tracking and operator tasks.
- [x] 2026-11-25: Connected the staff queue, job controls and reporter experience.
- [x] 2026-11-25: Verified in Docker and on the local mobile toolchains.

## Surprises & Discoveries

The case response state already distinguishes waiting and no candidates. The
existing OpenAPI defines the staff job and task routes. The reporter's notice for
a no-response escalation uses the existing in-app inbox.

## Decision Log

- 2026-11-25: Evaluate candidates with the existing eligibility query. Store
  response observations against the current dispatch generation. A separate
  escalation signal leaves the case lifecycle unchanged.
- 2026-11-25: Use urgent and standard worker thresholds with defaults of 15 and
  60 minutes. Recheck current state before acting on a due job.
- 2026-11-25: Reuse the regional public contacts directory and show its current
  verified contacts in the reporter's case. Keep these notices in-app.
- 2026-11-25: Reuse the urgent and standard windows for assigned cases with
  stale activity. New activity resolves the old task.

## Outcomes & Retrospective

The local Docker server and staff suites, Android and iOS checks passed.
Real regional contacts and pilot staffing remain release acceptance items.

## Context and Orientation

See specification US-06, sections 5–6 and 15, AC-13 and AC-14, and the OpenAPI
participant response state, operations summary, jobs and operator tasks.

## Architecture

The dispatch outbox and a due escalation job run through the persistent worker.
A case mutation, its events and its outbox effects remain atomic. Staff reads
scope data before pagination and mutations require current grants and audit.

## Plan of Work

1. Store current-generation evaluation and record replay-safe operator tasks.
2. Show authorized staff the scoped task and job queues and safe actions.
3. Add truthful mobile response status and region-specific reference contacts.
4. Validate timing, claim and pause races, stale retries, scope and projection.

## Concrete Steps

Add migration 0015 and regenerate SQLC. Implement and wire the staff routes
already in OpenAPI. Reuse the admin shell and mobile case/contact APIs.

## Validation and Acceptance

Use PostGIS/Mailpit in Docker, a controlled clock or controlled due timestamps,
and synthetic actors for no candidates, urgent and standard deadlines, claim
before the deadline, responder pause, contact expiry and manual requeue. Verify
mobile parsing, ownership and UI state. Verify server and admin locally.

## Risks and Mitigations

Superseded jobs or stale eligibility can create misleading alerts. Lock the
case before recording the signal, check the current generation and re-evaluate
under that lock. Keep public projections and private contact data separate.

## Idempotence and Recovery

Use a unique task and event per signal in a dispatch generation. Manual requeue
reuses the job identity, respects its original expiry and records an audit
entry. A late response can change the visible state without expanding dispatch.

## Interfaces and Dependencies

The existing in-app outbox, regional public contacts, participant case responses,
and staff tasks, jobs and operations endpoints. No provider keys are required.

## Artifacts and Notes

Local evidence: `docs/test-evidence/asos-024-no-response.md`.
