# ASOS-052 — Require new contact consent after volunteer replacement

Status: Completed

## Purpose / Big Picture

Cover AC-10 when the volunteer releases an assignment while the reporter has an unsent edit. Verify that the next volunteer receives no phone access until the reporter chooses to share again.

## Non-Goals / Out of Scope

No real contacts, staging, push, phone calls, hosted services or change to the consent model.

## Progress

- [x] 2026-12-12 — Inspect assignment release, assignment-scoped sharing and transient form state.
- [x] 2026-12-12 — Reproduce and fix the stale volunteer tab after account switching.
- [x] 2026-12-12 — Verify both contact scenarios, assignment history and the reset of unsent input.
- [x] 2026-12-12 — Run Android host tests, lint and iOS simulator compilation.

## Surprises & Discoveries

Existing Android release checks cover location, directions, chat and photos. ASOS-051 keeps the same assignee throughout.

The first replacement run found two region pickers. Scoping actions to the onboarding dialog let the second volunteer save their profile, but the claim action never appeared. The responder tab had loaded that account before its area existed and stayed mounted when the dialog closed.

## Decision Log

2026-12-12 — Extend the two-emulator runner with an optional replacement path. One device keeps the reporter session and the other uses two distinct volunteer accounts.

2026-12-12 — Defer composing the responder tab while the onboarding dialog is creating a profile. This lets the screen read fresh eligibility on entry, without changing server permissions or disrupting existing volunteers.

## Outcomes & Retrospective

After the onboarding fix a new volunteer could claim the reopened case on the same device. The old consent expired on release and the new assignment gained access only after a fresh share. Physical and staging checks remain open.

## Context and Orientation

Depends on ASOS-018, ASOS-048 and ASOS-051. Use PilotCaseJourneyTest and scripts/android-live-contact.py with the local development API.

## Architecture

The server checks the case version and assignment identity on claim, release and contact PATCH. The reporter form is scoped to the current assignment and version. No new routes, storage or permission changes.

## Plan of Work

Observe a share, open a new unsent edit, release, claim as a second volunteer and verify no inherited contact. Verify the editor reset and grant the same stored number deliberately to the second volunteer.

## Concrete Steps

Build debug instrumentation offline and run the replacement path with a fresh Docker database, Mailpit and two isolated Android emulators. Retain the withdrawal path and verify it if the shared runner changes.

## Validation and Acceptance

Confirm the first detail loses private data. Check a usable replacement detail with no phone, a blank editor with disabled sharing, and visibility only after explicit sharing. Inspect versions, grant flags, generation and ordered events in PostGIS.

## Risks and Mitigations

Synchronize edit and release through case-specific receipts. Keep contact values and account details out of evidence. Do not interpret a loading screen as revoked access.

## Idempotence and Recovery

Use disposable devices and fresh synthetic identities. Recreate only the isolated test project to reset the fixture.

## Interfaces and Dependencies

Use existing version and idempotency semantics. A release returns the case to open, advances dispatch generation and ends the previous grant. State, events and outbox remain server controlled.

## Artifacts and Notes

[Commands, evidence and release limits](../../test-evidence/asos-052-contact-after-release.md).
