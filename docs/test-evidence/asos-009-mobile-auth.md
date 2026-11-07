# ASOS-009 mobile authentication evidence

Date: 2026-11-07.

## Environment

- Base commit: `1059a19b6a921cd2a9f7fc49f7f02d857a68a94f`.
- ASOS-009 changes were tested in a separate worktree.
- macOS 26.7.2 (arm64), Docker Engine 29.8.0, Docker Compose v5.5.1.
- API and worker built with Go 1.27.3. The isolated stack used PostgreSQL 18.6
  with PostGIS 3.6.4 and Mailpit 1.33.0.

## Backend and contract

```sh
make sqlc-generate
make test-backend COMPOSE_PROJECT_NAME=animal-sos-asos009
make contract-check COMPOSE_PROJECT_NAME=animal-sos-asos009-contract
ANIMAL_SOS_API_PORT=18380 ANIMAL_SOS_MAILPIT_PORT=18325 \
  make test-mobile-auth COMPOSE_PROJECT_NAME=animal-sos-asos009-final
```

All commands passed. The contract check covered 114 operations, 66 separate
fixtures and 42 inline examples. The integration run applied migrations 1 and
2 to an empty database and executed six scenarios.

- A code from Mailpit created a mobile session. The database recorded current
  document versions and a keyed code digest. An outdated version was rejected.
- Challenges for an existing and a new account returned the same field set.
  The resend interval and five-per-hour address limit were enforced.
- An expired, exhausted or consumed code failed. Two concurrent checks of
  the same valid code produced exactly one successful session.
- Profile edits persisted. Extra fields, roles, verification status, duplicate
  JSON properties and null name updates were rejected.
- Access and refresh expiry, concurrent same-key replay, key collisions,
  replay expiry and family revocation on reuse were verified.
- Current-session logout, logout across two active sessions and suspension
  removed device bindings and denied subsequent access and refresh. Restoring
  an account to active did not restore revoked sessions.

The integration test reads codes and credentials in memory and ages only
synthetic records in the dedicated PostgreSQL instance. Mailpit captured all
mail locally. The stack generated independent dev keys in a named volume.
A repeated initialization retained both keys and their non-root read permissions.
The API and worker logs were checked for email addresses, codes and credentials.

## Mobile

The Android debug app and instrumentation APKs built. The release manifest and
BuildConfig targets also passed. The local auth transport is scoped to
the debug emulator configuration. All 34 Android host tests passed. Release artifacts confirmed LOCAL_AUTH=false
and no debug cleartext network exception.

```sh
scripts/with-mobile-env.sh mobile/gradlew -p mobile --offline \
  :androidApp:assembleDebug :androidApp:assembleDebugAndroidTest \
  :composeApp:assembleAndroidDeviceTest :composeApp:testAndroidHostTest \
  :androidApp:processReleaseMainManifest :androidApp:generateReleaseBuildConfig
```

The Android 36 arm64 AnimalSOS_P0 emulator ran six UI and three native
checks. The probe used the API on port 18080 and Mailpit on port 18225. It verified document confirmation, a real code, draft attachment,
activity recreation and removal of the account draft on logout. Native
instrumentation covered Keystore encryption, replacement, reopen and removal,
a separate stable installation identifier, and the Room round trip. Install the
debug app and both instrumentation APKs before running these commands.

```sh
adb -s emulator-5560 shell am instrument -w -r \
  -e class animalsos.auth.SecureSessionStoreTest,animalsos.drafts.data.DraftDatabaseTest \
  animalsos.shared.test/androidx.test.runner.AndroidJUnitRunner
adb -s emulator-5560 shell am instrument -w -r \
  -e authLocalProbe true -e authMailpitPort 18225 \
  -e class dev.animalsos.spike.LocalEmailSignInTest,dev.animalsos.spike.LocationPickerTest \
  dev.animalsos.spike.test/androidx.test.runner.AndroidJUnitRunner
```

The Xcode app built for the AnimalSOS-P0 iPhone SE (3rd generation) simulator
running iOS 26.4 with Xcode 27.2. All 37 Kotlin simulator tests passed,
including the opt-in Darwin HTTP probe with a real code from Mailpit,
profile lookup, logout and denial of the revoked bearer.

```sh
SIMCTL_CHILD_ANIMAL_SOS_LOCAL_AUTH_TEST=1 SIMCTL_CHILD_ANIMAL_SOS_AUTH_MAILPIT_PORT=18225 \
  scripts/with-mobile-env.sh mobile/gradlew -p mobile --offline \
  :composeApp:iosSimulatorArm64Test --device 19B1BE91-8317-4389-9278-F5E6CB690DDC
```

Standalone Kotlin tests received Keychain status -25291. The first hosted
Kotlin adapter reached the Keychain but returned -50 on read. The final
Swift Security adapter passed a hosted XCTest through the shared secure
storage interface, covering write, reopen, replace and delete.

```sh
xcodebuild -project mobile/iosApp/iosApp.xcodeproj -scheme AnimalSOS \
  -configuration Debug \
  -destination 'platform=iOS Simulator,id=19B1BE91-8317-4389-9278-F5E6CB690DDC' \
  -derivedDataPath .local/asos-009-ios-build \
  -resultBundlePath .local/asos-009-ios-keychain-swift.xcresult \
  -parallel-testing-enabled NO -only-testing:AnimalSOSNativeTests/SecureSessionStoreTests test
```

The existing iOS UI draft restart test passed using the same signed build.
The logout regression passed on both platforms. An unexpired
access token can revoke its family even after an ambiguous refresh attempt
outlasts its replay window. The final normal suites passed 35 Android host and
38 iOS simulator tests. The earlier iOS run supplied the opt-in live API proof.

```sh
scripts/with-mobile-env.sh mobile/gradlew -p mobile --offline \
  :composeApp:testAndroidHostTest :composeApp:iosSimulatorArm64Test \
  --device 19B1BE91-8317-4389-9278-F5E6CB690DDC
```

## Limits

The mail flow is local to Compose. Production SMTP, release builds with an
identity endpoint, approved legal documents, and staff access are separate
release or implementation work. The iOS evidence covers the live Darwin API
and the hosted Keychain adapter separately. The combined sign-in and draft UI
flow was exercised on Android.
