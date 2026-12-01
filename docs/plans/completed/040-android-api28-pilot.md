# ASOS-043 — Android 9 pilot runtime

Status: Completed

## Purpose / Big Picture

Verify the pilot release at the declared Android minimum on an actual API 28
emulator. Attach evidence for launch, native location permissions and a
synthetic case journey. Bundle metadata alone cannot verify runtime behavior.

## Non-Goals / Out of Scope

Play distribution, production signing, live services, Firebase, MapTiler,
physical Android devices and deployment changes are out of scope.

## Progress

- [x] 2026-12-01: Located the official API 28 AOSP ARM64 image.
- [x] 2026-12-01: Booted Android 9 ARM64 and installed four APKs from the pilot AAB.
- [x] 2026-12-01: Verified normal release trust, native permissions and the local HTTPS case journey.

## Surprises & Discoveries

The previous validation generated APKs for a synthetic API 28 device profile.
It installed only on API 36. The SDK catalog offers an API 28 ARM64 guest for
this ARM64 host, so the minimum can be exercised separately. Android 9 uses
an Allow action in its permission dialog. The test selects the grant action
by API level and resolves the permission controller package on the emulator.

## Decision Log

- 2026-12-01: Use official AOSP Android 9 on a dedicated AVD. Install the
  normal release from device-targeted APKs, then use a scratch TLS/DNS override
  for an isolated backend and Mailpit. Keep release trust independent.

## Outcomes & Retrospective

The API 28 AOSP ARM64 emulator ran the pilot AAB splits. Standard trust
rejected the test certificate and both native permission scenarios passed.
The scratch release completed the synthetic HTTPS journey. PostGIS showed
one case, two messages from two participants and no active assignment after
closure. Physical Android and Play acceptance remain open.

## Context and Orientation

ASOS-038 configures the Android release and policies, ASOS-039 provides the
HTTPS and Mailpit rehearsal, ASOS-040 exercises the case journey and ASOS-042
adds foreground location and manual confirmation. The minimum OS is specified
in `docs/specification.md` and `docs/standards/stack.md`.

## Architecture

Install the release via Android SDK and bundletool. The scratch release shares
production code with a local DNS and trust override for API and Mailpit only.
Reuse the restricted Caddy routes and receipt probe in a disposable project.

## Plan of Work

1. Install the image, start the AVD and verify its version and ABI.
2. Build and install the device-targeted pilot. Run native permission checks.
3. Run the existing case journey against Docker and record results.

## Concrete Steps

Use SDK Manager and AVD Manager, the pilot build inputs in `docs/runbooks/android-pilot.md`
and the local Compose setup in `docs/runbooks/private-pilot.md`. Use synthetic
policy editions, a temporary local signer and a dedicated emulator serial.

## Validation and Acceptance

- Actual API 28 ARM64 boots and runs the normal device-targeted release.
- Android 9 permission denial leaves manual coordinates usable. An injected
  fix requires explicit confirmation after the platform grant.
- The scratch release signs in, publishes and coordinates against local
  HTTPS, with the case result checked in PostGIS.

## Risks and Mitigations

Use only the dedicated AVD and Compose project. Avoid exposing synthetic
credentials, media or coordinates in reports. Keep local CA trust separated
from the standard build.

## Idempotence and Recovery

Use fresh app data on the dedicated emulator between distinct probes. Recover
receipt-loss cases using the existing retry actions and duplicate assertions.

## Interfaces and Dependencies

Android SDK AOSP image, bundletool, release and test APKs, Caddy, Mailpit and
PostgreSQL/PostGIS. The tests use no provider keys.

## Artifacts and Notes

See the [Android 9 runtime evidence](../../test-evidence/asos-043-android-api28-pilot.md).
