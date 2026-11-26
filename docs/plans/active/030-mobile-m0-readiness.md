# ASOS-029 — Mobile flows and accessibility

Status: Blocked. Depends on ASOS-015, ASOS-016 and ASOS-028.

## Purpose / Big Picture

A reporter or responder can navigate the M0 app, recover from connectivity
failures, check local contacts and understand when an action requires a fresh
connection. Main actions are reachable at large text sizes and expose usable
accessibility labels and roles.

## Non-Goals / Out of Scope

Configured provider acceptance, physical-device release evidence and approved
legal content are pilot gates. Billing remains off. Use the existing Docker API,
Mailpit, synthetic data and local map adapter for development scenarios.

## Progress

- [x] 2026-11-26: Reviewed the mobile acceptance criteria and live project baseline.
- [x] 2026-11-26: Connected the guest help, onboarding, contacts and demo policy screens.
- [x] 2026-11-26: Split reporting into three steps and adapted actions for large text.
- [x] 2026-11-26: Added foreground revalidation, limited offline previews and encrypted unsent chat drafts.
- [x] 2026-11-26: Verified Android and iOS UI scenarios, large-text controls and
  retry with the isolated API stopped. Linked the local acceptance evidence.
- [ ] Verify TalkBack, VoiceOver and permission flows on physical devices.

## Surprises & Discoveries

The previous publication probe exercised process restart and loss of a committed
receipt. Policy versions in the current stack identify local demonstration text.

## Decision Log

- 2026-11-26: Reuse existing controllers, UI resources and API endpoints. Keep
  protected data behind current server authorization and mark available offline
  content explicitly. Never enable privileged writes from cached values.
- 2026-11-26: Cache only public case summaries and owner-scoped inbox labels in
  Room for up to 15 minutes of offline display. Exclude notification targets,
  moderation replies, warning detail, private case data and received chat.
- 2026-11-26: Store one unsent chat draft in device-only secure storage with a
  30-minute lifetime. Restore it only after matching current server access and
  remove it before the first send attempt. Keep an ambiguous send in memory
  when the app backgrounds, and allow an explicit retry with the same IDs
  after validating the same assignment.
- 2026-11-26: Recheck the active assignment before sharing the currently
  authorized destination with the chosen external maps app.

## Outcomes & Retrospective

The Android emulator and iOS simulator passed the local scenarios, including
retry with the API stopped and recovery after a lost publication response.
Physical Android and iOS devices, a configured pilot endpoint and the real
assistive-technology and permission checks are required for device acceptance.

## Context and Orientation

Specification §4.8 and §14 define UI behavior. See AC-01–28, AC-32 with billing
OFF, AC-33, AC-35 and AC-36. Existing UI lives in `mobile/composeApp`, Android
instrumentation in `mobile/androidApp` and iOS UI checks in `mobile/iosApp`.

## Architecture

Use shared Compose presentation and platform adapters for native actions.
Lifecycle and selected-screen state drive polling; transport failure and revoked
access remain distinct. Offline projections carry no exact foreign locations,
private chat or media. Use server routing and existing retry keys for mutations.

## Plan of Work

1. Inventory existing screens, localization, lifecycle and offline behavior.
2. Complete missing local user journeys and accessible navigation.
3. Add regression checks for scaled text, stale data, retries and session changes.
4. Verify both platforms against local services and record open pilot gates.

## Concrete Steps

Run `make mobile-check` and `make ios-check`. Exercise native UI scenarios on
an isolated Android emulator and iOS simulator with Docker-hosted development
services. Use stable semantics IDs and assert resulting UI state.

## Validation and Acceptance

Cover reporting, native manual location fallback, case browsing, loss of network,
account access, contacts, localization, absence of checkout and large text.
Record actual test, emulator, simulator, assistive technology and device results
separately in `docs/test-evidence/m0-device-scenarios.md`.

## Risks and Mitigations

Hidden data and private controls must disappear when access is unknown or revoked.
A demo configuration or test fixture must display its environment. Policy text
used for local synthetic accounts needs an explicit demonstration label.

## Idempotence and Recovery

Reuse existing request IDs and version checks. Re-enter screens and resume polling
from current server state. Local drafts must survive an interrupted response or
process restart within their existing ownership and retention rules.

## Interfaces and Dependencies

Existing mobile and staff API, PostgreSQL/PostGIS and Mailpit in Docker, existing
Android SDK and Xcode. No new provider credentials or runtime SDKs are planned.

## Artifacts and Notes

Evidence: `docs/test-evidence/m0-device-scenarios.md`.
