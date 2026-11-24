# ASOS-015 — Mobile SOS publication and case views

Status: Completed. Date: 2026-11-24.

## Purpose / Big Picture

A guest can prepare an SOS, sign in, accept the reporting rules and publish
without GPS or photos. The API response opens the reporter's case. Nearby
browsing and the reporter's list use the existing backend projections.

## Non-Goals / Out of Scope

Duplicate suggestions, media, responder workflows, deployed providers and
notification delivery have separate milestones. Use the offline demo map and
synthetic enabled regions for local verification.

## Progress

- [x] 2026-11-24: Selected ASOS-015 from the merged case API milestone.
- [x] 2026-11-24: Implemented Room-backed submission and case browsing.
- [x] 2026-11-24: Verified the publication flow on Android and iOS with Docker services.

## Surprises & Discoveries

The draft already stores the client request ID and recovers a submitting state.
It needs a durable, frozen command across ambiguous submission failures. The simulator can reproduce a committed response truncated by a local proxy.

## Decision Log

- 2026-11-24: Persist the report fields and accepted UGC version before
  sending. Use the draft UUID as the stable HTTP idempotency key as well.
- 2026-11-24: Reuse the shared secure session and fail closed on account change.
  Keep private case responses in memory only.
- 2026-11-24: Use the server's public projection for the map and list. Show
  regional contacts independently of map availability.

## Outcomes & Retrospective

Android and iOS both submitted a manually located case through Mailpit sign-in.
Both recovered the committed case after an interrupted response and process
restart. The database has one case, event and dispatch job per attempt. The
Room migration preserves existing fields on both platforms.

## Context and Orientation

The app uses Compose and Room on Android/iOS. The existing development login
uses a debug API root. Docker supplies API, PostGIS and Mailpit.

## Architecture

Keep the report command in the draft domain. Use a Room migration to preserve
existing drafts. The controller persists submission before HTTP and clears
the draft only after confirmation. Ktor translates REST responses at the
adapter boundary. UI scopes private views to the signed-in account.

## Plan of Work

Build the publication state and persistence, the case adapter, and the case
views in parallel. Wire them through the process-scoped controller.

## Concrete Steps

- Add the report fields, explicit UGC agreement and the retry state.
- Connect publication and case reads to the existing session and API routes.
- Expose the public map/list, the case detail and My cases.
- Exercise manual coordinates, degraded map, outside coverage, captured lost
  response, restart and one-case recovery in a synthetic local environment.

## Validation and Acceptance

Run the shared and Android checks and the native iOS checks. Verify the
end-to-end flow against Docker PostGIS and Mailpit. Cover account boundaries,
draft migration, successful response validation, loss and retry, and safe map
data. Record device, simulation and release limits separately.

## Risks and Mitigations

Persist the accepted rules version and do not edit an unresolved command.
Cancel or discard work after a session change. Keep private reports, contact
data and exact coordinates out of logs and caches.

## Idempotence and Recovery

Both identifiers survive process death. A recovered draft shows retry state.
A known precondition rejection leaves the draft available for correction. A
transport failure leaves the original command intact and can be retried.

## Interfaces and Dependencies

POST /cases, GET /config, /cases, /cases/{id}, /me/cases, /regions,
and /regional-contacts. No additional dependency or service credential.

## Artifacts and Notes

[Verification evidence](../../test-evidence/asos-015-mobile-publication.md).
