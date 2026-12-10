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

## Android specialist approval and suspension

On December 10, 2026, a locally signed Android rehearsal release based on
`c9abf36` ran on an API 36 emulator in English. Docker hosted the API,
PostgreSQL/PostGIS, worker, Mailpit and staff dashboard. Two synthetic
reporters published distinct, open, injured-bird cases in the same region.
The volunteer chose **I can help an animal**, applied for **Wildlife handling**
and kept the same mobile session across both staff decisions.

| Checkpoint | Android | Dashboard, API and database |
| --- | --- | --- |
| Pending review | The profile showed the pending status. The loaded offer list was empty. Neither case had a claim button. | A second session for the same volunteer tried to claim case A using its current version. The API returned HTTP 403 `ACCESS_DENIED`. Both cases stayed open at version 1 with zero assignments. |
| Approved | The profile showed Approved. The volunteer claimed A, opened the assignment and released it. Android then showed zero active assignments and an enabled claim button for B. | A regional moderator approved the requested capability and service area in the dashboard. The API listed B as eligible. PostgreSQL recorded one assignment and one release for A by this volunteer. |
| Suspended | After the moderator suspended verification, the refreshed profile showed Suspended. B and its claim button were absent. | The dashboard retained Suspended after reload. The same second session tried to claim B using its current version and a fresh key and received HTTP 403 `ACCESS_DENIED`. B stayed open at version 1 with zero assignments. |

The two negative requests left the assignment, event, outbox and idempotency
records unchanged for both cases. The staff audit recorded one approval and
one suspension for this volunteer in the demo region.

### Initial approval with an existing service area

A separate ordinary volunteer applied for wildlife handling with a changed
service area. On the original dashboard the area checkbox appeared optional.
Leaving it unchecked sent the decision and the API returned HTTP 409
`RESPONDER_AREA_REQUEST_CONFLICT`. The application was still pending after
a reload.

On the updated dashboard, Chrome focused the required checkbox and sent
zero step-up or review requests when the moderator tried the same action.
After explicitly confirming the proposed area, the moderator submitted one
decision. The server returned HTTP 200. A reload showed Approved, Wildlife
handling and no pending proposal. Admin tests also cover reviewing an
already approved volunteer's capability while preserving the existing area.

### Repeat the Android and dashboard check

1. Start a fresh [Docker pilot rehearsal](../runbooks/private-pilot.md#local-docker-rehearsal)
   with reporting and the synthetic region enabled. Install the [rehearsal release and
   instrumentation APK](asos-040-android-pilot-case-journey.md#reproduce-locally)
   on a dedicated API 36 emulator. Use English and clear app data once before the first phase.
2. Publish two open, standard-urgency bird cases through the API, each from a
   separate synthetic reporter. Use the injured situation, visible injury and
   the synthetic point in `PilotCaseJourneyTest`. Save their IDs as `case_a` and
   `case_b`. Keep other cases out of the volunteer's coverage during this check.
3. Run the three methods below in order. Keep the app data and volunteer
   session between phases. Use the same two case IDs throughout.

```sh
specialist_phase() {
  adb -s "$emulator_serial" shell am instrument -w \
    -e class "dev.animalsos.spike.PilotCaseJourneyTest#$2" \
    -e pilotSpecialistPhase "$1" \
    -e pilotSpecialistCaseA "$case_a" -e pilotSpecialistCaseB "$case_b" \
    -e pilotPolicyMailpitPort 18444 \
    dev.animalsos.spike.test/androidx.test.runner.AndroidJUnitRunner
}

specialist_phase pending appliesForWildlifeAndChecksPendingOffers
# Approve Wildlife handling in the regional staff dashboard.
specialist_phase approved claimsAndReleasesWildlifeAfterApproval
# Suspend the same volunteer in the dashboard after the second offer is visible.
specialist_phase suspended checksWildlifeOfferAfterSuspension
```

Require `OK (1 test)` in each phase. In the dashboard use the responder
queue and the volunteer's submitted application. Select Wildlife handling and
confirm the proposed service area for initial approval. Supply a decision
reason and fresh MFA for each decision. For the independent API check, use a second session
for the same synthetic volunteer. Attempt to claim A while pending and B
while suspended. Read the current case version before each request and use a
fresh idempotency key. Check that both denials leave the case version and
assignment history intact.
