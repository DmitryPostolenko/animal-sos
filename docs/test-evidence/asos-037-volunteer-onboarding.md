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

## Suspending the assignee of a wildlife case

On December 10, 2026, the Android API 36 pilot release ran against local
Docker services with PostGIS, Mailpit, and a regional moderator signed into
the staff dashboard. Two approved, available wildlife volunteers covered the
same synthetic bird case.

On the baseline (`5f6a822`), suspending the assigned volunteer reopened the
case and withdrew the assignment's private data from the open Android detail.
The worker offered the case to the second volunteer, who claimed it. The
regional operator queue contained no handoff task for that release. The
outbox contained only the reporter notice and the dispatch job.

A staff review that makes an active assignment ineligible now writes the
regional handoff task and its outbox record in the release transaction.
The existing reporter notice and repeat search run as before.

The fixed rehearsal used a fresh database and a fresh Android app session.

| Stage | Observed on Android, in the dashboard and in PostgreSQL |
| --- | --- |
| First claim | The first specialist accepted the case at version 2 and posted a chat message. The open assignment displayed the exact point, private description, landmark, directions, chat and assignment actions. |
| Moderator suspends the first specialist | Without reopening or refreshing the assignment, its foreground screen showed the same case as **Open**. The private fields, message, directions, chat, progress and completion controls disappeared. An independent session for the former assignee received only the public case fields. Chat returned HTTP 404 and attempts to progress or reclaim the reopened case returned HTTP 403. |
| Before the second claim | The case was open at version 3 with zero active assignments. The first assignment ended with `eligibility_changed`. The worker selected only the second specialist for dispatch generation 2 and that account received the reopened-case offer in its inbox. The regional moderator saw one open handoff task. PostgreSQL linked the task to the same region and generation as the release, with one completed operator outbox record for the release event. |
| Second claim | The second specialist claimed the same case on Android and could see the new assignment's private details. The replacement could not read the first assignment's messages. The case was accepted at version 4 with two assignment records and exactly one active assignee. The moderator found the same handoff task under resolved. |

The Docker regression suites covered an unchanged compatible assignment, a
voluntary release, review replay and claim concurrency. Failures to write
either the outbox or the operator task rolled back the review and releases.
The SQL bindings, Go formatting, vet and module verification passed.

### Reproduce on the local pilot

Use the [Docker rehearsal](../runbooks/private-pilot.md#local-docker-rehearsal)
and matching [Android release and instrumentation APK](asos-040-android-pilot-case-journey.md#reproduce-locally)
on a dedicated API 36 emulator. Start with an empty app session.

1. Publish one injured-bird report in the enabled synthetic region using the
   point from `PilotCaseJourneyTest`, the description `DEMO specialist handoff`
   and the private landmark `DEMO handoff landmark`. Enrol two different,
   available synthetic volunteers in range and apply for Wildlife handling.
   Use the [regional dashboard approval](#android-specialist-approval-and-suspension)
   for both. Keep the same case ID throughout.
2. Start the Android test below. When it emits `PILOT_HANDOFF_AWAITING_SUSPENSION`,
   verify the first volunteer has the active assignment. In the staff dashboard
   open that volunteer's application, choose **Suspend verification**, supply
   a synthetic reason and fresh MFA, then save.
3. Leave the volunteer's assignment screen open. Wait for
   `PILOT_HANDOFF_REVOKED`. Before allowing the second claim, check the case
   is open, its active assignment count is zero and the replacement sees the
   offer. In the regional operator queue locate the open **Assignment handoff**
   for this case. Record its ID.
4. From a second shell run the continuation command below. Require
   `PILOT_HANDOFF_REASSIGNED` and `OK (1 test)`. Verify the same case now has
   just the replacement as its active assignee and the original task is resolved.

```sh
adb -s "$emulator_serial" shell am instrument -w \
  -e class 'dev.animalsos.spike.PilotCaseJourneyTest#handsOffAnOpenWildlifeAssignmentAfterSuspension' \
  -e pilotSpecialistHandoff true -e pilotCaseId "$case_id" \
  -e pilotOriginalEmail "$first_test_email" -e pilotReplacementEmail "$next_test_email" \
  -e pilotPolicyMailpitPort 18444 \
  dev.animalsos.spike.test/androidx.test.runner.AndroidJUnitRunner
```

```sh
adb -s "$emulator_serial" shell touch \
  "/sdcard/Android/data/dev.animalsos.spike/files/handoff-continue-$case_id"
```
