# M0 local acceptance evidence

Date: 2026-11-26. Tested application source: `c63e6ab`. The acceptance
change adds documentation and a local integration probe. Checks use
synthetic accounts and disposable data.
macOS 26.7.3 arm64 hosted Docker Engine 29.9.3 and Compose 5.7.1. The Linux
arm64 Docker VM had 10 vCPUs and 8,214,786,048 bytes of memory; the pinned
PostgreSQL 18/PostGIS 3.6 image ran as linux/amd64.

**M0 is unapproved.** The [release checklist](../release/m0-checklist.md)
records roles, acceptance steps and owner inputs.

## Current-run checks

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
session before choosing a draft owner. Exercise that signed-user recovery
path separately on the pilot build.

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

## Acceptance criteria

Earlier evidence is linked where it adds a specific scenario or operational
measurement. The table separates proven local behavior from remaining evidence.
AC-29–31 belong to M1. AC-32 checks disabled checkout and free SOS for M0.
See [specification §17.2](../specification.md#s17).

| Criterion | Verified local behavior | Remaining evidence or work |
| --- | --- | --- |
| AC-01 | Guest draft survives Mailpit sign-in and rule acceptance before local publication. [Mobile publication](asos-015-mobile-publication.md) | Signed build, real approved policies and staged sign-in. |
| AC-02 | Manual point confirmation when the development location provider is unavailable. [Map fallback](p0-map.md) | Native location permission wiring and actual denied-permission paths on both devices. |
| AC-03 | Demo style failure, manual input and local directory; the draft survives. [Mobile scenarios](m0-device-scenarios.md) | MapTiler tiles, attribution and hosted style/network failure across devices. |
| AC-04 | Case without photos commits and eligible inboxes receive dispatch. [Publication](asos-013-case-publication.md), [workload](performance.md) | Signed device and configured notification proof. |
| AC-05 | A truncated response and app restart produce one case, creation event and dispatch job per platform on retry. [Mobile publication](asos-015-mobile-publication.md) | Repeat with signed builds on staging. |
| AC-06 | A changed payload under the same idempotency key conflicts without another write. [Case publication](asos-013-case-publication.md) | Regression on the selected candidate. |
| AC-07 | Twenty eligible simultaneous claims yield one active assignment and 19 conflicts. [Workload](performance.md) | Repeat against the staged candidate. |
| AC-08 | Pending, paused, suspended, blocked and ineligible accounts cannot claim. [Assignment](asos-018-atomic-case-assignment.md), [verification](asos-017-responder-verification.md) | Confirm production-like scoped identity and revoked access. |
| AC-09 | Own-case claim is denied with no assignment or notice. [Assignment](asos-018-atomic-case-assignment.md) | Signed device journey. |
| AC-10 | Release reopens the case, increments dispatch generation and revokes exact and protected fields. [Assignment](asos-018-atomic-case-assignment.md) | Signed participant journey and stale-link coverage. |
| AC-11 | Completion without outcome fails validation and leaves the case unchanged. [Lifecycle](asos-019-case-outcomes.md) | Native signed flow. |
| AC-12 | Clinic handover persists as `handed_over`; UI resources label handover separately from recovery. [Lifecycle](asos-019-case-outcomes.md) | See the rendered outcome through the complete physical-device flow. |
| AC-13 | No eligible candidate creates a separate status and operator signal; directory and case UI show fallback contacts. [Operator response](asos-024-no-response.md) | Confirm verified contacts and the no-candidates path in the approved region. |
| AC-14 | The urgent deadline produces a staff escalation and inbox entry without a duplicate task. [Operator response](asos-024-no-response.md) | Confirm operator coverage and staged end-to-end wording. |
| AC-15 | An expired worker lease recovers. A recording transport accepts, the worker loses its database acknowledgement, and the second attempt uses the same notification ID. Exactly one inbox row survives. [Dependency drill](performance.md#dependency-failures), [local push probe](../../backend/internal/integration/device_push_test.go#L317) | Rehearse process loss with configured push. External delivery is at least once. |
| AC-16 | Local stale delivery and link resolution suppress unauthorized case access and further claims. [Push](asos-023-device-push.md) | An old eligibility notification drops its target after a case leaves open status. The current mobile inbox omits the link, so it cannot show the latest safe case status. Resolve this behavior and verify stale push on signed devices. |
| AC-17 | An invalid token is fenced in the backend and the in-app inbox still works. [Push](asos-023-device-push.md) | Real OS permission denial, provider invalidation and signed device proof. |
| AC-18 | Interrupted upload has a retry path. Corrupt media records failed processing and preserves the core case. [Private upload](asos-025-private-upload.md) | Hosted R2 interruption and native retry. The current photo UI gives a generic unavailable state for decode failure. |
| AC-19 | Ownership is enforced and replacing a staged upload cannot replace the immutable verified final object. [Private upload](asos-025-private-upload.md) | Private R2 replay and ownership smoke. |
| AC-20 | Derivatives are oriented and carry no EXIF/GPS metadata. [Private upload](asos-025-private-upload.md) | Native camera/picker and hosted object verification. |
| AC-21 | Public, outsider and revoked actors cannot get protected location, chat, photo URL or bytes. [Case views](asos-014-case-views.md), [chat](asos-020-private-case-chat.md), [photo access](asos-026-media-access.md) | Repeat against signed build and scoped hosted data. |
| AC-22 | Bbox/radius boundaries use the stored public point. [Case views](asos-014-case-views.md) | Real map viewport integration and device smoke. |
| AC-23 | Blocking releases the assignment, revokes direct chat and grants, queues operator handoff and preserves the case. [Blocking](asos-021-pair-blocking.md) | Operator and both participants exercise the staged flow. |
| AC-24 | Witness observation follows a case without granting access to private coordination. [Follow-up](asos-016-case-follow-up.md) | Signed device scenario. |
| AC-25 | Message retries return a stable ID and preserve order without a duplicate. [Chat](asos-020-private-case-chat.md) | Retry on the signed client and staged network. |
| AC-26 | Role and verification fields supplied by a client are rejected without changing privileges. [Mobile auth](asos-009-mobile-auth.md), [verification](asos-017-responder-verification.md) | Verify actual staged role assignments and MFA. |
| AC-27 | Local self-service deletion and email proof work. The active-assignee staff scenario exercises the shared deletion transaction, revokes access, hands off coordination and creates cleanup work. [Deletion](asos-028-deletion.md) | Reviewed policy and signed self-service with an active case, hosted SMTP and private-object cleanup. |
| AC-28 | An encrypted test backup restores and applies authenticated deletion/revocation evidence with delivery off. [Restore drill](restore-drill.md) | Independent hosted archive, R2 reconciliation, representative size and measured run. |
| AC-32 | Both support flags are off, no checkout is advertised, and local publication works. [Mobile scenarios](m0-device-scenarios.md), [dependency drill](performance.md#dependency-failures) | Recheck flags and visible UI in the signed staging candidate. Store checkout acceptance is M1 scope. |
| AC-33 | Android 200% and iOS accessibility-size probes cover reachable controls and status messages. [Mobile scenarios](m0-device-scenarios.md) | TalkBack/VoiceOver readout and focus in physical end-to-end flows. |
| AC-34 | Valid step-up from another region still gets 404 on protected media access and stream. A denial audit row is recorded. [Photo access](asos-026-media-access.md), [test](../../backend/internal/integration/media_access_test.go#L155) | Verify staffing, roles and scope in the staged admin. |
| AC-35 | Local builds expose development modes, and the base deployment keeps unconfigured providers off. [Compatibility](../compatibility.md) | Production gate remains open. Verify provider behavior and artifact configuration before signing off. |
| AC-36 | Identical progress retry is stable and stale versions conflict without extra events or writes. [Lifecycle](asos-019-case-outcomes.md), [case views](asos-014-case-views.md) | Repeat on staged mobile and operator paths. |

## Engineering work identified before configured acceptance

- **Release API and policies.** Android and iOS currently pass a local
  development API URL only for the emulator/simulator. Production has no mobile
  HTTPS URL path in the current hosts. The mobile consent controllers recognize
  only the demo policies, while the non-dev server rejects demo versions. Wire
  approved policies and their versions for email sign-in and publication,
  including renewed consent when a version changes. Remove reachable demo/test
  overrides from the release path. [Android host](../../mobile/androidApp/src/main/kotlin/dev/animalsos/spike/AnimalSosApplication.kt#L15),
  [iOS host](../../mobile/iosApp/AnimalSOS/SceneDelegate.swift#L30),
  [sign-in policy gate](../../mobile/composeApp/src/commonMain/kotlin/animalsos/auth/AuthController.kt#L130),
  [publication policy gate](../../mobile/composeApp/src/commonMain/kotlin/animalsos/report/DraftController.kt#L58),
  [non-dev server gate](../../backend/internal/platform/identity_config.go#L80).
  The server uses a random one-use OTP in the existing challenge path. Assigning
  the initial staff role uses the separately audited bootstrap tool.
  [Email challenge](../../backend/internal/identity/challenge.go#L43),
  [staff bootstrap](../../backend/internal/admin/bootstrap.go#L24).
- **Map and location.** The mobile renderer uses an offline demo style; the
  style-failure test exercises manual entry. There is no configured MapTiler
  style and attribution path or native location permission flow. Add those
  adapters and revalidate viewport and cluster behavior, contact directory
  and manual reporting with tiles or permissions unavailable. The geocoding
  flag remains independent. [Map renderer](../../mobile/composeApp/src/commonMain/kotlin/animalsos/map/AnimalMap.kt#L35),
  [location provider](../../mobile/composeApp/src/commonMain/kotlin/animalsos/location/LocationProvider.kt#L3).
- **Stale push.** Keep the authorization and visibility checks on a late
  eligibility notification and define the current safe status it can show.
  Verify the case and claim behavior after assignment changes and closure with
  both configured device platforms. [Eligibility notification projection](../../backend/db/migrations/0022_bound_notification_eligibility.sql#L7),
  [mobile inbox routes](../../mobile/composeApp/src/commonMain/kotlin/animalsos/notifications/InboxController.kt#L188).
- **Configured runtime.** Hosted services, signed devices, approved regional
  data and operator coverage require the inputs on the
  [release checklist](../release/m0-checklist.md). Package Android and iOS
  Firebase configuration and add the iOS push capability and APNs provisioning
  for the signed build. The server has provider adapters for FCM, SMTP and R2.
  Validate all providers through authorized staging operations, then record the
  signed builds and hosted recovery evidence.
  [Native adapters](../../mobile/docs/platform-adapters.md),
  [deployment](../runbooks/deployment.md).
