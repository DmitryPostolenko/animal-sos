# ASOS-037 — Volunteer onboarding and ordinary claims

Date: 2026-11-30. Base: `c44e7b4`. Local verification uses disposable
Docker Compose with PostgreSQL/PostGIS and Mailpit, and an Android API 36
emulator. Cases, regions and identities are synthetic.

## Local checks

- `make test-backend`, `make backend-lint` and `make test-integration`
  passed. The integration run included migration replay and rollback,
  assignment and media access, notification jobs, moderation, deletion and
  restore replay.
- The isolated `TestVolunteerOnboardingIntegration` passed on PostgreSQL,
  PostGIS and Mailpit. It covered all intent values, coverage and grant
  validation, replay, ordinary and specialized matching, one winner among
  two new volunteers, safe pre-acceptance details, chat and exact location
  after assignment, manual specialist review, and pausing new matches while
  preserving an active assignment.
- `make ios-check` passed the simulator build and shared tests.
- `make contract-check` validated 117 operations, 67 fixtures and 45 inline
  examples. `make sqlc-check` confirmed current generated bindings.
- `make mobile-check` passed Android host tests, dependency locks, Debug
  assembly and lint. The Android test APK also built with
  `:androidApp:assembleDebugAndroidTest`.
- The opt-in `LocalEmailSignInTest` volunteer scenario verified Mailpit
  sign-in, incomplete form validation, an ordinary claim from the case list
  and visible service area values after switching from Both to Request help
  and back. PostGIS returned one active
  assignment at version 2 for an ordinary volunteer with specialist status
  `not_applied`.
- The original Mailpit Android scenario passed with Request help, local draft
  continuity across Activity recreation, and draft removal at sign-out.

## Reproduction

Run the backend integration workflow with `make test-integration`. It
includes `TestVolunteerOnboardingIntegration`.

For the Android volunteer probe, start a disposable API and Mailpit on ports
18080 and 18025. Use the repository's synthetic seed region, enable it only in
that environment and publish an ordinary case with a separate synthetic
account. Install the Debug app and test APK on a dedicated API 36 emulator.
Run `LocalEmailSignInTest#newVolunteerClaimsAnOrdinaryCaseAfterChoosingBoth`
with `pilotOnboardingProbe=true`, `pilotRegionId` and `pilotOrdinaryCaseId`.
Run `LocalEmailSignInTest#mailpitCodeAttachesTheExistingDraftAndLogoutPurgesIt`
with `authLocalProbe=true` to check the reporter path.

## Release limits

The ordinary path is limited to the first pilot allowlist in
[specification §6.1](../specification.md#s06). Manual review, account
moderation and existing assignment privacy remain applicable. This evidence
covers development builds and local service adapters. The
[M0 checklist](../release/m0-checklist.md) records hosted, signed-build and
operating requirements.
