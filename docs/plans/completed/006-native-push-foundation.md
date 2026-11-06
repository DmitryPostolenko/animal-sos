# ExecPlan: ASOS-005 — native push foundation

Status: Completed
Created: 2026-11-06
Task: ASOS-005

## Purpose / Big Picture

Verify that pinned native messaging SDKs build with the mobile stack and that an
unconfigured development app remains usable. Record the concrete inputs needed
to prove token registration, delivery and permission flows.

## Non-Goals / Out of Scope

No Firebase project creation, credentials, APNs signing, real registration,
notification delivery, backend token binding or push UI. Provider acceptance
remains blocked without configuration and authorized test devices.

## Progress

- [x] (2026-11-06) Android/iOS local map and Room draft verified and merged.
- [x] (2026-11-06) Firebase Android BoM35.1.0 and Apple SDK13.1.1 checked against release notes.
- [x] (2026-11-06) Native SDK dependencies and unconfigured availability boundary.
- [x] (2026-11-06) Automatic FCM setup disabled; no token requests, persistence or logging.
- [x] (2026-11-06) Android/iOS builds, native configuration checks and draft startup scenarios pass.
- [x] (2026-11-06) Evidence and exact provider blockers documented; independent review found no actionable defects.
  Current-head self-review and GitHub review status are recorded in the PR.

## Surprises & Discoveries

SDK compilation is distinct from provider registration and delivery. Apple
GoogleDataTransport registers local components through startup hooks even without
a configured Firebase app. No network-capture result is claimed.
Android resolves Messaging26.0.1, Common23.0.0 and Installations20.0.0.

## Decision Log

- Pin Firebase Messaging only on each native host. Do not add Analytics or Crashlytics.
  Date: 2026-11-06.
- Keep automatic messaging initialization and delegate swizzling disabled.
  Configuration/registration will be explicit when provider inputs are available.
  Date: 2026-11-06.
- Expose an SDK-free availability result. The current development result is
  NotConfigured and cannot be mistaken for a registered token.
  Date: 2026-11-06.

## Outcomes & Retrospective

Both native hosts compile with Messaging SDKs and pass unconfigured runtime
checks. Android runs two native configuration cases plus draft recreation; iOS
runs one hosted configuration case plus draft process restart. Provider inputs
and unexecuted token/permission/delivery scenarios are listed in p0-push.md.
No real provider scenario is marked passed.

## Context and Orientation

ASOS-005; specification sections2,6,14.1; partial AC-16/17/35.
Backend registration and delivery belong to ASOS-023.
The repository has no Firebase configuration files or APNs entitlements.

## Architecture

A small shared PushRegistration boundary reports availability without SDK types,
tokens or personal data. Android and Swift adapters inspect existing configuration
only. No code automatically creates a Firebase app or registers a device.
The app keeps its draft flow independent of push readiness.

## Plan of Work

Pin Android BoM/Messaging and FirebaseMessaging via Swift Package Manager.
Add native adapters with explicit NotConfigured status and disable native
automatic initialization. Build both hosts, inspect merged runtime configuration
and launch the app without keys. Record which real scenarios cannot run.

## Concrete Steps

Use the existing Android build and Xcode AnimalSOS scheme.
Resolve/pin Swift package versions and inspect generated Package.resolved.
Use dedicated AnimalSOS_P0 / AnimalSOS-P0 for local verification.
Record exact commands in docs/test-evidence/p0-push.md.

## Validation and Acceptance

Both native hosts compile with the selected messaging SDK. The unconfigured app
starts and the local draft works. Configuration inspection remains read-only and
returns NotConfigured. The app does not configure a Firebase app or request notification permission,
a token, registration or delivery. It does not log tokens. Linked native
library startup hooks are not a configured messaging client.
Verify default-off settings in the packaged Android manifest and iOS Info.plist.
List missing inputs and unexecuted token-refresh, permission and delivery cases.

## Risks and Mitigations

Messaging adds native and transitive SDKs. Inspect startup providers and disable
implicit initialization; no optional analytics product is added.
Do not print configuration, identifiers, tokens or payloads.
Adding SDKs may change size and eventual privacy disclosures; update compatibility.

## Idempotence and Recovery

Revert the SDK/adapters to restore the draft-only app. No remote state or server
data is changed. Keep all provider configuration absent from Git.

## Interfaces and Dependencies

Firebase Android BoM35.1.0, Messaging; Apple SDK13.1.1 FirebaseMessaging via SPM.
These SDKs stay native. Firebase SDKs declare Apache2.0; retain their notices
before distribution. Platform-only push or a later SDK version requires a new
compatibility check. No paid resource is required for this compile check.

## Artifacts and Notes

Adapter contract: mobile/docs/platform-adapters.md.
Commands, results and provider blockers: docs/test-evidence/p0-push.md.
Primary:
- https://firebase.google.com/docs/cloud-messaging/android/get-started
- https://firebase.google.com/docs/cloud-messaging/ios/get-started
- https://firebase.google.com/support/release-notes/android
- https://firebase.google.com/support/release-notes/ios
