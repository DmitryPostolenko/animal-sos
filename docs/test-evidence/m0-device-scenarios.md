# M0 mobile scenarios

Date: 2026-11-26. Base: `7d8f8af`. Development environment: Android API 36 emulator, iPhone 18 Pro iOS 27.2
simulator and a disposable Docker PostgreSQL/PostGIS, API and Mailpit stack.
The mobile apps use the loopback development endpoint, synthetic accounts and
an offline demo map. Payments are disabled.

## Acceptance coverage

| Criteria | Evidence | Scope |
|---|---|---|
| AC-01–05 | [Publication](asos-015-mobile-publication.md), [map fallback](p0-map.md) | Native draft, manual coordinates, lost-response retry and separate local directory |
| AC-06–10 | [Case publication](asos-013-case-publication.md), [assignment](asos-018-atomic-case-assignment.md) | Server idempotency, concurrent claims, eligibility and release |
| AC-11–14 | [Case outcomes](asos-019-case-outcomes.md), [operator response](asos-024-no-response.md) | Outcome and wait states, regional contact scope and escalation |
| AC-15–17 | [Inbox](asos-022-in-app-notifications.md), [device push](asos-023-device-push.md) | Local worker recovery, exclusions and authorized link resolution. Configured push remains a device gate. |
| AC-18–22 | [Private upload](asos-025-private-upload.md), [photo access](asos-026-media-access.md), [case views](asos-014-case-views.md) | Local object store, derivatives and privacy projections |
| AC-23–26 | [Blocking](asos-021-pair-blocking.md), [follow-up](asos-016-case-follow-up.md), [chat](asos-020-private-case-chat.md), [verification](asos-017-responder-verification.md) | Revocation, protected fields and duplicate message and observation handling |
| AC-27–28 | [Deletion](asos-028-deletion.md) | Local revocation, cleanup and journal replay. Independent restore and RPO/RTO remain in ASOS-032. |
| AC-32 (payments OFF), AC-33 | Mobile UI probes below | Development UI. Physical-device assistive technology remains a pilot gate. |
| AC-35 | [Progress](../progress.md) and configuration limitations below | Demo and configured provider evidence have separate gates. |
| AC-36 | [Case views](asos-014-case-views.md), [case outcomes](asos-019-case-outcomes.md) | Versioned update and lifecycle results |

## Checks

- Android dependency lock validation, debug APK build, lint and 130 shared
  host tests passed. Both Android Room device checks passed.
- `make ios-check` built the unsigned iOS simulator app and passed 134 shared
  and iOS runtime tests, including the two Room checks.
- Docker Gitleaks found no leaks in the development source snapshot.

The Android device suite passed five map and draft scenarios and the guest
readiness probe. The readiness probe applies 200% font scale, opens Help and
the directory, follows the manual-location fallback and verifies that billing
and the authenticated inbox are absent in the guest flow. The guest probe also
passed after stopping only the isolated API and retrying the directory request.

The iOS XCTest suite verified draft recovery after termination and manual
confirmation when GPS is unavailable. The large-text UI probe passed with an
accessibility Dynamic Type size. It verifies reflow, labels and hit areas, the
Help and directory routes, the map failure notice and reachable manual-location
controls. The separate standard-size GPS test verifies the result of invoking
that action. The iOS guest probe also passed with the isolated API stopped.

The [publication probe](asos-015-mobile-publication.md) passed on both
platforms with Mailpit sign-in, map failure, a point outside coverage, and
recovery after a truncated successful response and process restart. The
isolated PostgreSQL database contained one case, one creation event and one
dispatch job for each platform's publication.

Shared tests check offline and revoked state, polling, private chat suppression
and same-account cache isolation. The Room tests exercise upgrade and reopen
with the public case and inbox projections. The secure chat-draft checks cover
expiry, assignment and account changes, and refusal to send when the local
draft cannot be removed. The chat foreground-transition test verifies that
an ambiguous send survives a missing projection while the app backgrounds
and revalidates access, and that explicit retry reuses the original IDs.

The Android UI probe is `MobileReadinessTest` with `readinessLocalProbe=true`
and `readinessOfflineProbe=true` for the stopped-API run. On iOS run the
`testGuestCanUseHelpDirectoryAndReportingAtLargeText` XCTest against the
same loopback service. It detects availability by requesting `/healthz`.

## Pilot gates

Physical-device TalkBack and VoiceOver focus and readout, native GPS and signed
push permissions, configured MapTiler and external delivery, and approved
policy and translation text require separate evidence. The current local API
setup is for emulators and simulators. The closed pilot also requires verified
regional contacts, responders and operators.
