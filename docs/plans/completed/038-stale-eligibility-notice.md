# ASOS-041 — Current status for stale eligibility notifications

Status: Completed

## Purpose / Big Picture

An old case eligibility notification shows the current assigned or closed
status when the recipient is still allowed to receive that status. The
notification never turns stale eligibility into a claim action. Covers AC-16.

## Non-Goals / Out of Scope

Provider registration, real push delivery, physical-device acceptance and
changes to case matching, claim authorization or dispatch are out of scope.

## Progress

- [x] 2026-12-01: Located the current 404 path and scoped the change to inbox resolution.
- [x] 2026-12-01: Implemented status-only resolution and mobile rendering.
- [x] 2026-12-01: Verified authorized and denied links in Docker and the Android tap flow.

## Surprises & Discoveries

Existing clients strictly validate notification fields. Leave the existing
response and 404 behavior available to clients that do not ask for the status.
The Android test delivers a synthetic `onNewIntent` callback while retaining
its original activity identity. Relaunching the activity with a different
intent prevented the test harness from verifying teardown.

## Decision Log

- 2026-12-01: Add an opt-in status to notification detail. Reuse the current
  eligible-responder match for a listed case. Return the status without a case
  reference. Keep an old dispatch for an open case non-actionable.

## Outcomes & Retrospective

The Docker integration suite verified the status-only and denial responses.
The Android pilot release showed a claim action for the current link and
read-only status after assignment and closure. Configured push delivery and
physical device checks remain part of pilot acceptance.

## Context and Orientation

ASOS-022 owns the durable inbox and ASOS-023 owns notification taps. ASOS-034
records the late-eligibility gap. ASOS-040 provides Android test tooling.

## Architecture

Continue resolving a typed notification ID for the active account. The server
may return only an allowed status when a fresh case link is absent. The app
renders it in the inbox and refreshes eligibility notifications before routing.

## Plan of Work

1. Add the scoped notification projection and describe its wire contract.
2. Render the status without navigation, and re-resolve eligibility taps.
3. Run Docker integration and Android checks and record their limits.

## Concrete Steps

Regenerate sqlc, check the contract and run focused inbox integration tests in
Docker. Run shared inbox tests and exercise the tap on the Android emulator.

## Validation and Acceptance

- A current notice still opens a claimable case for its eligible recipient.
- An assigned or closed case resolves as status only for an eligible recipient.
- Hidden, blocked, deleted, outdated-open and cross-account links remain denied.
- Resolving leaves the notice unread. Status-only does not open a case and is
  never stored as an offline preview.

## Risks and Mitigations

Use the existing region, role, distance and block checks for status resolution.
Keep older clients on the existing response contract and exclude any case,
participant, location, chat or outcome data from the status-only path.

## Idempotence and Recovery

Resolution is read-only. Retrying uses current authorization and current case
state. Claim writes still require current server access and version.

## Interfaces and Dependencies

Notification detail API, sqlc and PostGIS, shared mobile inbox and Android
intent routing. Development uses synthetic users and an unconfigured provider.

## Artifacts and Notes

See the [local evidence](../../test-evidence/asos-041-stale-eligibility-notice.md).
