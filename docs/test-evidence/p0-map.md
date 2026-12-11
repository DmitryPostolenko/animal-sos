# P0 map and manual location

Date: 2026-11-06. Task: ASOS-003.

## Environment and scope

macOS 26.7.2 arm64; Kotlin 2.4.21 / Compose Multiplatform 1.12.2;
Gradle 9.5.0 / AGP 9.3.1 / JBR 25.0.4; MapLibre Compose 0.20.0.
Android: dedicated AnimalSOS_P0 emulator, API36 arm64, serial emulator-5560.
iOS: dedicated AnimalSOS-P0 simulator, iPhone SE3 / iOS26.4; Xcode/SDK27.2.
Package: dev.animalsos.spike. External configuration and keys are absent.

The tested tree starts at cb0911515e4314add45d372a54c6b182f5345de5 with fixes to
the common picker/map, Android rule and lifecycle scenario, and XCTest helpers
and gesture assertion. Documentation was updated afterward. The domain code and
its seven previously passing tests are unchanged.

The map uses a synthetic inline grid marked DEMO, with no remote source, sprite
or font URL. This is native renderer and manual-entry evidence, not MapTiler proof.

## Results

| Check | Result |
|---|---|
| Common location domain | 7 tests passed: range/finite validation, decimal parsing, explicit confirmation, edit/map reset and unavailable GPS |
| Android debug app and instrumentation APK | Build passed |
| Android native UI | 4 tests passed: manual entry without GPS, failed map style, map selection/pan, activity recreation |
| iOS simulator app and XCTest bundle | Build passed |
| iOS native UI | 3 tests passed: manual confirmation/edit, failed style with invalid/valid coordinates, map selection/gestures |
| Visual inspection | Pin visible; grid/pin move with gestures; manual confirmation remains reachable after map failure |
| Camera lifecycle | Android recreation clears the form and returns the viewport to the demo camera; exact camera state is excluded from saved UI state |

Android ran four tests in 32.543 seconds. The fresh iOS suite ran three tests in
47.867 seconds. XCTest screenshots use synthetic points only.

## Commands

From the repository root:

```sh
scripts/with-mobile-env.sh mobile/gradlew -p mobile :composeApp:testAndroidHostTest
scripts/with-mobile-env.sh mobile/gradlew -p mobile :androidApp:assembleDebug :androidApp:assembleDebugAndroidTest
```

The domain result was reused because neither domain source nor its dependencies
changed during the native test fixes. Android build logs:
.local/map-android-final-build.log and .local/map-android-final-test-build.log.

With the dedicated Android emulator already booted:

```sh
adb -s emulator-5560 install -r mobile/androidApp/build/outputs/apk/debug/androidApp-debug.apk
adb -s emulator-5560 install -r mobile/androidApp/build/outputs/apk/androidTest/debug/androidApp-debug-androidTest.apk
adb -s emulator-5560 shell am instrument -w -r -e class dev.animalsos.spike.LocationPickerTest dev.animalsos.spike.test/androidx.test.runner.AndroidJUnitRunner
```

Result: .local/map-android-final-ui.log, OK (4 tests).

```sh
xcodebuild -project mobile/iosApp/iosApp.xcodeproj -scheme AnimalSOS -configuration Debug -destination 'platform=iOS Simulator,id=19B1BE91-8317-4389-9278-F5E6CB690DDC' -derivedDataPath .local/ios-build -resultBundlePath .local/ios-map-final.xcresult -parallel-testing-enabled NO CODE_SIGNING_ALLOWED=NO test
```

Result: .local/ios-map-final.log and .local/ios-map-final.xcresult, TEST SUCCEEDED.
The pan assertion was then separated from double-tap zoom. The changed test alone
was rerun with the same command, adding
-only-testing:AnimalSOSUITests/AnimalSOSUITests/testMapPanChangesSelectedLongitude
and using .local/ios-map-pan.xcresult. Result: one test passed in 11.807 seconds
(.local/ios-map-pan.log). The log records the longitude predicate before zoom.
The other two passing scenarios are unchanged. The test runner was uninstalled
before this run to avoid the simulator cache issue below.

Use a new result-bundle path for another run.

## Issues found and resolved

- The Android v1 Compose test rule resumed a native map callback off the main
  thread. The v2 rule in AndroidX Compose 1.12.1 fixes scheduling; normal debug
  launches and the final instrumented suite pass.
- testTagsAsResourceId is Android-only. Shared UI keeps portable test tags.
- MapLibre saves camera coordinates by default. AnimalMap disables its
  SaveableStateRegistry; the activity recreation scenario verifies the reset.
- XCTest attempted to tap an unreachable Done button. The helper now checks
  hittability and falls back to the field's return action.
- A simulator delta installation left XCTest loading an obsolete bundle from a
  retired container. The dedicated app and test runner were uninstalled before
  the final suite. Diagnostics confirm the live bundle path and the new gesture
  assertion. Earlier runs are not the final source of iOS evidence.

## Remaining gates

MapTiler tiles/attribution and provider failures, native GPS permission prompts
and denial, physical devices, Android API28/iOS16 runtime and a map-enabled
signed/device build remain unverified. The iOS device build recorded for the
foundation predates MapLibre. A malformed local style verifies the manual fallback
but does not exercise tile-network failures.

The development location provider always returns Unavailable and requests no
permission. No report is submitted, no draft persists yet, and no push or payment
operation is implemented. Room persistence follows in ASOS-004.

## Android map failure with a draft

The Android closed pilot uses the bundled style on Nearby and manual location
confirmation on Report. The local rehearsal uses the same release modes. In
the disposable source copy, the native style loader receives a JSON field
with a missing value. Only the style data changes. The normal build still
contains a valid style. A comparison of the default and fault-enabled
rehearsal copies found no other file differences.

Prepare the [local HTTPS rehearsal](asos-044-android-pilot-photos.md#rehearsal)
with the following option before building the APK:

```sh
scratch=$(python3 scripts/prepare-pilot-photo-rehearsal.py \
  --map-style-failure "$API_CA_PEM" "$MEDIA_CA_PEM")
```

Use a fresh Compose database. Enable the test region through the staff API.
Create a visible current directory entry named `Synthetic Map Directory Fixture`
with a reserved `.invalid` URL and no phone number. Publish one ordinary dog
case in that region from a separate test account. Save the case and region IDs
as `CASE_ID` and `REGION_ID`. Start the app as a guest.

```sh
map_phase() {
  adb -s "$ANDROID_SERIAL" shell am instrument -w \
    -e class 'dev.animalsos.spike.PilotCaseJourneyTest#keepsGuestDraftAndPublicDirectoryUsableWhenNearbyStyleFails' \
    -e pilotMapUnavailablePhase "$1" -e pilotCaseId "$CASE_ID" -e pilotRegionId "$REGION_ID" \
    dev.animalsos.spike.test/androidx.test.runner.AndroidJUnitRunner
}
map_phase prepare
adb -s "$ANDROID_SERIAL" shell am start -W -n dev.animalsos.spike/.MainActivity
adb -s "$ANDROID_SERIAL" shell am force-stop dev.animalsos.spike
map_phase restart
```

On December 11, 2026, both phases passed on an API 36 emulator. Before opening
Nearby, the guest entered a description, manually selected a point and confirmed
it. Nearby showed its map-unavailable message. The guest refreshed the list,
opened the public case and read the named regional entry. On return to Report,
the description, both coordinate fields and the confirmation were intact.

After the first instrumentation session, the harness launched the app, verified
a live process, force-stopped it and confirmed it had exited. In the second
phase a new process reopened the same saved draft before either field was
edited. The map failure, public detail and directory checks passed again.
MapLibre logged the style parse failure in both processes.

In each phase, the Docker API returned HTTP 200 for both list requests and for
the case detail, timeline, region and contact reads. The guest sent no case
creation request. The database retained the one original case at version 1,
its creation event and receipt, one directory entry and zero assignments.

A hosted map outage and the experience on a physical phone remain open.
