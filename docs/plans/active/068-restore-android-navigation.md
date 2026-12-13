# ASOS-071 — Restore Android navigation and handle Back

Status: Active

## Purpose / Big Picture

Keep a user on the same route after Activity recreation and return to the previous destination with the system Back action. Recheck current access for private destinations. This follows ASOS-070 and specification sections 3, 4 and 14.

## Non-Goals / Out of Scope

No new API, schema, persistence of private content, change to offline authorization or delivery guarantees. Chat stays embedded in the live case projection. Keep external integrations and Actions off.

## Progress

- [x] 2026-12-13 — Inspected the main navigation and screen lifecycle on 868e927.
- [ ] Implement route restoration, owner checks and Back.
- [ ] Verify on an isolated Android emulator and with local build and host tests.

## Surprises & Discoveries

The application holds controllers beyond one Activity. Screen disposal clears private detail and inbox state. Restoring only the top tab would drop both the previous destination and the open case.

## Decision Log

2026-12-13 — Use typed, bounded route state and Compose saveable primitives. Keep SDK back handling in the platform adapter. Reopen through existing authorized reads.

## Outcomes & Retrospective

Pending local proof.

## Context and Orientation

Start in mobile/composeApp App.kt, navigation, cases, notifications, responder and help. The Android host and instrumentation tests live in mobile/androidApp.

## Architecture

The application owns shared services. Sessions own access and invalidate private state. Screens own visible routes, loading and cleanup. Only safe route keys and opaque identifiers may enter saved navigation. Do not save coordinates, credentials, media grants, chat or account data.

## Plan of Work

Model root tabs and transient screens with deterministic returns. Restore only after checking owner scope. Use the existing session and current access on every protected read. Give nested handlers precedence over their parents.

## Concrete Steps

Run the shared host tests and Android debug, lint and instrumentation builds using scripts/with-mobile-env.sh. Compile the iOS simulator target. Exercise Android recreation, system Back and re-entry on a dedicated emulator with synthetic data.

## Validation and Acceptance

Cover Back at root, nested help and contacts, owner replacement, expired access, notification navigation, assignment detail and interrupted restoration. Verify screen recreation and Back on Android. Run make pr-check, make secret-check and git diff --check.

## Risks and Mitigations

A saved route confers no access. Discard invalid routes and never replay a write. Do not let a parent handler bypass a busy child or dialog.

## Idempotence and Recovery

Recreate the Activity repeatedly. A revisit can reload state but must not repeat publication, a claim or a message. A rollback discards navigation state without changing stored drafts.

## Interfaces and Dependencies

Use existing Compose, Android activity and controller APIs. No new runtime library or provider configuration.

## Artifacts and Notes

Record local tests and outstanding physical-device and provider checks separately.
