# M0 local acceptance evidence

Initial run on 2026-11-26. Tested application source: `c63e6ab`. The acceptance
change adds documentation and a local integration probe. Checks use
synthetic accounts and disposable data.
macOS 26.7.3 arm64 hosted Docker Engine 29.9.3 and Compose 5.7.1. The Linux
arm64 Docker VM had 10 vCPUs and 8,214,786,048 bytes of memory; the pinned
PostgreSQL 18/PostGIS 3.6 image ran as linux/amd64.

**M0 is unapproved.** The [release checklist](../release/m0-checklist.md)
records roles, acceptance steps and owner inputs.

## Baseline checks on November 26

| Check | Command or procedure | Result |
| --- | --- | --- |
| Backend, admin and contract | `make ci-server` | Passed in Docker. Go, SQL bindings, migrations and PostGIS/Mailpit integration passed. Admin typecheck, bundle and 21 tests passed. OpenAPI validated 116 operations, 67 fixtures and 44 examples. |
| Failure and encrypted recovery | `make test-pilot-failures test-restore` | Passed. Eight outage phases. The synthetic restore measured RPO 5 s and RTO 14 s through API and worker readiness. Journal replay preserved deletion and revocation with delivery off. |
| Secret scan | `make secret-check` | Passed. No leaks reported in the current source snapshot. |
| Dependency scan | `make dependency-check` | Passed. No HIGH/CRITICAL findings in the five scanned Go, npm, Python, Android and Swift manifests or locks. |
| Production and recovery configuration | Docker Compose `config --format json` for base, each SMTP/R2/FCM overlay, all three combined, and recovery | Passed with placeholder inputs. Base only publishes proxy ports. Database and ingress remain internal. Base providers and reporting are off. Recovery publishes no ports and disables delivery. |
| Android host and emulator | `make mobile-check` and the documented API 36 instrumentation scenarios | 130 host tests passed with runtime locks, Debug APK and lint. 24 successful native executions covered Room/Keystore, map/draft, push, billing off, photo picker, guest online/offline, Mailpit auth and the lost-response publication retry. |
| Android unsigned release | `scripts/with-mobile-env.sh mobile/gradlew -p mobile --offline :androidApp:assembleRelease`, APK manifest and signature inspection | Built. Release `LOCAL_AUTH=false`, cleartext and backup disabled, min SDK 28 and target SDK 36. The APK is unsigned, uses the development version label and has no staging HTTPS endpoint. |
| iOS simulator build and shared tests | `make ios-check` | Debug simulator build and 134 tests passed on iOS 27.2. This includes the Darwin Mailpit sign-in and sign-out path. |
| iOS hosted and UI tests | Development XCTest on iPhone 18 Pro/iOS 27.2 and the documented publication fixture | All 12 selected cases passed across the two runs. They covered hosted Keychain, photo, push and billing-off adapters, draft persistence, manual location, map gestures and style failure, large-text guest flow and publication recovery. A clean-guest offline rerun also passed. |
| iOS unsigned release | `xcodebuild` Release for `generic/platform=iOS`, with signing disabled and one worker | Built arm64 against the iPhoneOS 27.2 SDK, deployment target iOS 16. The app is unsigned and has no provisioning profile or Firebase plist. |
| Pilot workload | [ASOS-033 performance run](performance.md) | Reused for the same backend source. The local polling profile passed with 50 clients and 10 successful writes/s. The heavier 40 reads/s profile exceeded both write targets. Hosted capacity remains open. |

The Android and iOS publication retries each left one case, one creation
event and one dispatch job. The Android system photo picker timed out on Back while
the emulator's System UI displayed an ANR dialog. The unchanged test passed
after dismissing that dialog. See [native scenario selectors](m0-device-scenarios.md)
and [publication setup](asos-015-mobile-publication.md).

The first simulator XCTest command disabled signing. Keychain returned
`-34018` and the six UI tests waited for the draft to finish opening. The five
other hosted tests passed. All seven affected cases passed on the same clone
with local ad hoc signing (`CODE_SIGN_IDENTITY=-`) and no developer team.
That signing applies to the simulator and supplies no release or APNs proof.
The large-text guest scenario passed on a fresh installation with an empty
Keychain and the API stopped. A separate cold start with a stored signed-in
session reached Help and the offline directory retry but did not open the
draft while the API was down. The current restore path revalidates a saved
session before choosing a draft owner. The [Android pilot recovery rehearsal](android-pilot-session-recovery.md)
later verified explicit retry and restoration of the original unsent draft.
The physical-device and staged recovery checks remain open.

The first unsigned iOS device Release link failed at the default 2 GiB heap.
The same source built with one Gradle worker and temporary 8 GiB Gradle and
Kotlin/Native heap settings in an isolated Gradle user directory. Both
unsigned Release builds are compilation evidence.

The full device push integration suite passed with the additional AC-15
probe. The narrow probe also passed in a private Compose stack with PostGIS,
Mailpit and a recording transport. The transport accepts the message and
cancels the worker context before database acknowledgement. The test expires
one synthetic lease and verifies attempt two and the same single inbox entry.
Live-provider interruption remains open.

```sh
go test ./internal/integration   -run '^TestDevicePushIntegration$/^retries_an_accepted_push_after_losing_its_worker_acknowledgement$'   -count=1 -timeout=120s -v
```

## Android pilot follow-up through December 3

The Android release now requires an HTTPS origin and bundles versioned policies
in Bulgarian, English, Russian and Ukrainian. Locally signed AAB splits
installed and updated on API 36. API 28 splits also installed and ran. The standard
release rejected the local CA. Successful emulator journeys used a separate
build with scoped test DNS and trust, synthetic policies, and Docker services.
[Release and policy checks](asos-038-android-pilot-configuration.md),
[artifact updates](android-pilot-local-readiness.md),
[private ingress](asos-039-private-pilot-ingress.md),
[API 28 installation](asos-043-android-api28-pilot.md).

For subsequent local checks of case corrections, handoff, public discovery,
media recovery and operating limits, see [ASOS-048](asos-048-pilot-readiness.md). Existing
results below apply to the artifacts recorded in each report.

## Acceptance criteria

Earlier evidence is linked where it adds a specific scenario or operational
measurement. The table separates proven local behavior from remaining evidence.
AC-29–31 belong to M1. AC-32 checks disabled checkout and free SOS for M0.
See [specification §17.2](../specification.md#s17).

| Criterion | Verified local behavior | Remaining evidence or work |
| --- | --- | --- |
| AC-01 | The guest draft survived Mailpit sign-in and rule acceptance. The Android pilot build also exercised versioned consent, renewal and publication. [Guest draft](asos-015-mobile-publication.md), [pilot policies](asos-038-android-pilot-configuration.md) | Repeat on the distribution build with approved texts and staged sign-in. |
| AC-02 | Android API 28 and 36 emulators covered system denial with manual confirmation, plus a granted permission and synthetic GPS fix. API 36 also covered disabled location and [manual point recovery after a force-stop](asos-042-android-pilot-location.md#manual-confirmation-and-cold-draft-recovery). [API 36](asos-042-android-pilot-location.md), [API 28](asos-043-android-api28-pilot.md) | Verify physical Android permission and GPS behavior. Native iOS location permission wiring remains open. |
| AC-03 | With the native style failing on API 36, the guest refreshed the list, opened a public case and read the regional directory. The unsent draft kept its text and confirmed coordinates across a cold restart. [Android map failure with a draft](p0-map.md#android-map-failure-with-a-draft) | Physical devices and configured MapTiler tile, network and attribution checks. |
| AC-04 | On API 36 a reporter published without a photo. The volunteer opened the inbox offer and accepted the same case, and the reporter saw it accepted. Local media uploads were enabled and no objects or upload sessions were created. [Android publication without photos](asos-013-case-publication.md#android-publication-without-photos), [workload](performance.md) | Verify on the physical distribution build with configured push delivery. |
| AC-05 | Android and iOS development builds retried publication after restart without duplicating the case, event or dispatch. The Android pilot journey also retried a lost create receipt on API 28 and 36. [Publication](asos-015-mobile-publication.md), [API 28](asos-043-android-api28-pilot.md), [API 36](asos-040-android-pilot-case-journey.md) | Repeat on physical devices against staging. |
| AC-06 | The Docker API rejected a changed retry with 409. [Earlier Android rehearsal](asos-013-case-publication.md#android-publication-conflict) confirmed a single stored case. [Mobile recovery](../plans/completed/150-mobile-report-recovery.md) now distinguishes an unknown outcome from a confirmed conflict and explicit local archival. | Repeat the revised two-phase conflict scenario with a staged distribution build. |
| AC-07 | Two Android volunteers claimed the same case version. Only the winner saw private details and chat. Twenty concurrent Docker claims then produced one active assignment and nineteen already-assigned conflicts. [Simultaneous claims](asos-018-atomic-case-assignment.md#simultaneous-android-claims) | Repeat against the staged candidate. |
| AC-08 | An eligible new volunteer claimed an ordinary case immediately. On Android API 36 a volunteer claimed a wildlife case after dashboard approval. A second case was available before suspension and denied afterward. Suspension during an active assignment removed private access on the open screen, returned the case to matching and created a regional handoff. A second specialist accepted it. [Approval](asos-037-volunteer-onboarding.md#android-specialist-approval-and-suspension), [active assignment](asos-037-volunteer-onboarding.md#suspending-the-assignee-of-a-wildlife-case). Ineligible, paused, suspended and blocked responders were denied. [Onboarding and approval](asos-037-volunteer-onboarding.md), [eligibility checks](asos-018-atomic-case-assignment.md) | Confirm scoped identity, specialist approval and revocation in staging. |
| AC-09 | On Android API 36 each volunteer saw only the other volunteer’s case among the two reports and could claim it. The API rejected self-claim. The author received no eligibility or assignment notice for their own open case. [Android offers and Docker checks](asos-018-atomic-case-assignment.md#android-volunteer-offers) | Repeat on the physical pilot build and check configured push delivery. |
| AC-10 | Release reopened the case and incremented dispatch generation. On API 28 and 36 the former assignee lost the exact point, directions and chat. On API 36 the photo controls and assignment grant were removed. [Backend](asos-018-atomic-case-assignment.md), [API 28](asos-043-android-api28-pilot.md), [API 36](asos-040-android-pilot-case-journey.md), [photo release](asos-044-android-pilot-photos.md). A [replacement volunteer](asos-052-contact-after-release.md) needed fresh consent for phone access. | Repeat with physical participants and staged private data. See AC-16 for the stale notification. |
| AC-11 | The API in Docker rejected completion without an outcome or a note and kept the case unchanged. On Android API 36 the form blocked submission in each state. [Android completion](asos-040-android-pilot-case-journey.md#reporter-records-a-clinic-handover) | Repeat on the physical distribution build against staging. |
| AC-12 | After reopening case details, the reporter saw handover and unconfirmed recovery in English and Bulgarian. PostgreSQL recorded one completion with `handed_over`. [Android clinic handover](asos-040-android-pilot-case-journey.md#reporter-records-a-clinic-handover) | Confirm the handover on the physical pilot device. |
| AC-13 | The reporter’s open Android case showed that matching found no eligible volunteers and the regional contact directory was empty. Resolving the no-candidates task left the case and handoff open. [Only specialist suspended](asos-024-no-response.md#when-the-only-specialist-is-suspended). When a specialist later became eligible, the open detail showed waiting. The operator assigned that specialist and the handoff closed. [Late assignment](asos-024-no-response.md#assigning-a-specialist-who-becomes-available-later) | Confirm verified contacts and the no-candidates path in the approved region. |
| AC-14 | One unanswered offer at the 15-minute deadline produced one regional operator task and one Android inbox entry. Resolving the task left the case open and unassigned. [Urgent response deadline](asos-024-no-response.md#an-urgent-case-reaches-the-response-deadline) | Confirm regional staff coverage and delivery in the hosted pilot. |
| AC-15 | An expired worker lease recovers. A recording transport accepts, the worker loses its database acknowledgement, and the second attempt uses the same notification ID. Exactly one inbox row survives. [Dependency drill](performance.md#dependency-failures), [local push probe](../../backend/internal/integration/device_push_test.go#L317) | Rehearse process loss with configured push. External delivery is at least once. |
| AC-16 | The Docker API and Android pilot rehearsal show read-only current status for an old eligibility notice after assignment or closure. [Stale notice](asos-041-stale-eligibility-notice.md) | Verify taps after real delivery through configured push on signed devices. |
| AC-17 | With notifications disabled in Android Settings, the volunteer refreshed the app inbox, opened the case and marked the notice read. Its read state survived a force-stop. A separate worker test rejected an invalid token and retained the unread inbox entries. [Android permission and worker rejection](asos-023-device-push.md#android-inbox-with-notifications-denied) | Verify the permission prompt and actual provider rejection on the configured physical pilot build. |
| AC-18 | The Docker API handled incomplete and expired uploads. Corrupt media left the case usable. After an interrupted gallery PUT on API 36, the case stayed open. An explicit retry reused the reservation and produced one ready photo that the reporter could open. [Backend failures](asos-025-private-upload.md), [Android upload retry](android-pilot-photo-upload-retry.md) | Repeat against hosted R2 with the physical pilot build. Check removal and replacement of a failed upload on that build. See [ASOS-048](asos-048-pilot-readiness.md). |
| AC-19 | Ownership is enforced and replacing a staged upload cannot replace the immutable verified final object. [Private upload](asos-025-private-upload.md) | Private R2 replay and ownership smoke. |
| AC-20 | The media worker oriented derivatives and removed EXIF/GPS. The Android system picker supplied a synthetic image and the reporter viewed its derivative on API 36. [Worker metadata checks](asos-025-private-upload.md), [Android picker](asos-044-android-pilot-photos.md) | Verify physical camera and gallery inputs containing orientation and GPS metadata, and inspect the hosted derivatives. |
| AC-21 | Local API tests denied private data and media to unauthorized actors. Unrelated Android accounts saw the public view. An active volunteer lost the blocked photo in the open viewer, offline and after returning from Home. [Backend media access](asos-026-media-access.md), [case and chat](asos-040-android-pilot-case-journey.md), [gallery access](asos-044-android-pilot-photos.md), [open viewer](asos-046-open-photo-moderation.md), [offline and Home](asos-047-android-photo-lifecycle.md). [Contact withdrawal](asos-051-live-contact.md) removed the number from an open assignment without losing chat. | Verify scoped access on the physical pilot build against hosted private data. |
| AC-22 | On Android API 36, searching each of two map areas returned its single public case; tapping the pin opened that case. Clearing restored both. Docker bbox and radius checks used only public points. [Android viewport search](asos-014-case-views.md#android-viewport-search), [ASOS-049](asos-049-android-nearby.md) verifies the chooser and filtered list against Docker with different private points. | Verify the configured tile style, attribution and gestures on a physical device. |
| AC-23 | The reporter blocked the assigned volunteer after a two-way Android chat. The open volunteer screen lost its chat and private details. The case reopened and generated a regional handoff task. [Two Android clients and operator queue](asos-021-pair-blocking.md#android-reporter-blocks-an-assigned-volunteer) | Rehearse with physical participants and a staffed pilot region. |
| AC-24 | On Android API 36 a witness added a note from a duplicate suggestion and automatically followed the case. The witness saw the assignment in public history. The reporter read the private note and chat. A Docker test confirmed the reporter's shared phone was visible only to the assignee among the two other accounts. [Android witness observation](asos-016-case-follow-up.md#android-witness-observation) | Repeat on the physical pilot build against staging. |
| AC-25 | Message retries preserved one stable message ID and message order. API 28 and 36 reran a lost chat receipt on the same assigned case and exchanged two messages from two senders. [Chat](asos-020-private-case-chat.md), [API 28](asos-043-android-api28-pilot.md), [API 36](asos-040-android-pilot-case-journey.md) | Repeat on the physical pilot client and staged network. |
| AC-26 | Role and verification fields supplied by a client are rejected without changing privileges. [Mobile auth](asos-009-mobile-auth.md), [verification](asos-017-responder-verification.md) | Verify actual staged role assignments and MFA. |
| AC-27 | An assigned volunteer deleted their account through Android email confirmation. Both current sessions were revoked. The cleanup worker anonymized the account, and the reporter's open case returned to the regional staff queue. [Android deletion and Docker checks](asos-028-deletion.md#android-volunteer-deletes-an-account-with-an-active-assignment) | Confirm approved copy, hosted email and private-object cleanup on the physical pilot build. |
| AC-28 | An encrypted test backup restores and applies authenticated deletion/revocation evidence with delivery off. [Restore drill](restore-drill.md) | Independent hosted archive, R2 reconciliation, representative size and measured run. |
| AC-32 | Both support flags are off, no checkout is advertised, and local publication works. [Mobile scenarios](m0-device-scenarios.md), [dependency drill](performance.md#dependency-failures) | Recheck flags and visible UI in the signed staging candidate. Store checkout acceptance is M1 scope. |
| AC-33 | Android 200% and iOS accessibility-size probes cover reachable controls and status messages. [Mobile scenarios](m0-device-scenarios.md) and [Android Nearby filters](asos-050-nearby-accessibility.md) cover large text. The filter actions expose their category and current value in English and Bulgarian. | TalkBack/VoiceOver readout and focus in physical end-to-end flows. |
| AC-34 | Cross-region protected photo access and stream returned 404 despite valid step-up, and the denial was audited. A separate local administrator used fresh MFA in the dashboard to allow and block a photo. [Cross-region access](asos-026-media-access.md), [dashboard moderation](asos-045-android-photo-moderation.md) | Verify actual staff roles, regional scope and denial audits in the staged admin. |
| AC-35 | Local builds expose development modes, and the base deployment keeps unconfigured providers off. [Compatibility](../compatibility.md) | Production gate remains open. Verify provider behavior and artifact configuration before signing off. |
| AC-36 | An Android retry preserved one milestone. A concurrent staff update returned a version conflict to the current responder. After replacement, the former responder lost private access and only the new assignee recorded arrival. [Android and operator rehearsal](asos-019-case-outcomes.md#stale-progress-on-android) | Repeat on tester devices against the hosted pilot. |

## Engineering work identified before configured acceptance

- **Release API and policies.** Configure the tester-reachable HTTPS origin,
  approve the four policy editions and match their versions to the staged API.
  Recheck sign-in, renewed consent and publication on the distribution build.
  The Android rehearsal used local trust and synthetic texts. The iOS release
  host still needs its own configured API and policy path.
  [Android pilot configuration](asos-038-android-pilot-configuration.md),
  [private pilot runbook](../runbooks/private-pilot.md),
  [iOS host](../../mobile/iosApp/AnimalSOS/SceneDelegate.swift).
- **Map and location.** Android Nearby uses an offline demo style for viewport search.
  Reporting supports foreground GPS and manual coordinates. Configure
  the MapTiler style and attribution and revalidate viewport, clusters and
  manual reporting with tiles unavailable. Native iOS location permission and
  physical Android coverage remain open. The geocoding flag stays independent.
  [Map renderer](../../mobile/composeApp/src/commonMain/kotlin/animalsos/map/AnimalMap.kt#L35),
  [Android location evidence](asos-042-android-pilot-location.md).
- **Stale push.** Local coverage now includes status-only opening after
  assignment and closure. Verify the same behavior after real push delivery
  on both configured device platforms. [Local evidence](asos-041-stale-eligibility-notice.md).
- **Configured runtime.** Hosted services, signed devices, approved regional
  data and operator coverage require the inputs on the
  [release checklist](../release/m0-checklist.md). Package Android and iOS
  Firebase configuration and add the iOS push capability and APNs provisioning
  for the signed build. The server has provider adapters for FCM, SMTP and R2.
  Validate all providers through authorized staging operations, then record the
  signed builds and hosted recovery evidence.
  [Native adapters](../../mobile/docs/platform-adapters.md),
  [deployment](../runbooks/deployment.md).
