# ASOS-038 — Android pilot HTTPS and policies

Status: Completed

## Purpose / Big Picture

Build an Android pilot artifact with a configured HTTPS API origin and
readable versioned Terms, Privacy Notice and Community Rules. The API keeps
authority over applicable versions and accepted documents. A pilot client
can sign in, publish a case and review updated documents using local services.

## Non-Goals / Out of Scope

Production hosting, store operations, production signing, approval of legal
text, real provider keys, push delivery, map tiles and native GPS.

## Progress

- [x] 2026-11-30: Inspected the existing release entry points and isolated the work.
- [x] 2026-11-30: Wired HTTPS release inputs, policy display and acceptance.
- [x] 2026-11-30: Verified the signed local APK, HTTPS trust and the API flows.

## Surprises & Discoveries

The previous Android release omitted the API origin and could not authenticate.
The shared client previously required the development revisions. The emulator
probe needed a private DNS mapping and a scoped test trust configuration.

## Decision Log

- 2026-11-30: Use an HTTPS DNS origin and a versioned policy directory supplied
  at Android release build time. Bundle UTF-8 text in English, Bulgarian,
  Ukrainian and Russian. Release builds fail when the configuration is absent
  or invalid. Use synthetic text and a temporary signer only for local proof.
- 2026-11-30: Retain manual location and nearby list access in the pilot build.
  Debug emulators keep the development map and loopback workflow.
- 2026-11-30: Accept updated Terms and acknowledge the Privacy Notice via an
  authenticated, idempotent operation. Keep the current draft during review.

## Outcomes & Retrospective

The Android release requires an HTTPS origin and matching policy texts.
Docker and emulator verification covered sign-in, policy acceptance and
publication. The signed release artifact rejected an untrusted certificate.
The intended endpoint, approved policies and release signer remain pilot
inputs. See the [local evidence](../../test-evidence/asos-038-android-pilot-configuration.md).

## Context and Orientation

Follow ASOS-034 and ASOS-037. The Android host lives in mobile/androidApp.
Shared authentication, help and publication controllers own the relevant
flows. Docker serves versioned API configuration and uses local Mailpit.

## Architecture

Gradle validates and copies the release inputs. The Android adapter loads
the bundled catalog and binds local storage to the configured origin.
Compose uses the catalog for document display and exact revision matching.
The server records account consent and checks it with the case rules version
on publication.

## Plan of Work

1. Generate and validate the Android release configuration and assets.
2. Wire the shared document UI and authenticated acceptance.
3. Verify strict TLS, stale versions, draft retention and the signed local APK.

## Concrete Steps

Use the existing Docker and Gradle checks. Inspect the release manifest and
assets and run against an isolated local HTTPS backend with synthetic input.
Keep test certificates and signing material outside Git.

## Validation and Acceptance

- Missing configuration and malformed HTTPS origins fail release assembly.
- The release manifest denies cleartext and the APK has no active development
  origin, map override or development consent path.
- All three documents are readable and their exact versions match the server.
- A stale or missing revision blocks new consent and preserves the draft.
- Existing sessions can accept current versions and resume publication.
- Existing debug and shared client checks continue to pass.

## Risks and Mitigations

Keep backend origins fixed per artifact and use the platform TLS trust store.
Preserve request replay and server authority. Real release readiness depends
on approved text, operating configuration and a release signer.

## Idempotence and Recovery

Record each accepted pair once. Preserve existing case submission replay on
policy changes. Failed reads and mismatched versions do not enable posting.

## Interfaces and Dependencies

Android release inputs and generated assets, existing /api/v1/config plus
an authenticated /api/v1/me/policy-acceptance operation. Local Docker, an
Android SDK and an emulator provide verification.

## Artifacts and Notes

Record reproducible setup and results in docs/test-evidence.
