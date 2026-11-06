# P0 persistent draft

Date: 2026-11-06. Task: ASOS-004.

## Scope and environment

The minimal draft stores description, observation time, raw coordinate input,
point confirmation, owner identity, local submission state, last edit time and a
stable client_request_id. No server submission or authentication UI is implemented.

Tested from f3ed02249c5ff06022c796dab3cc334af7c0550e with the Room/domain/UI
implementation and tests in the working tree. Final native builds contain the
process-scoped controller, deletion ID guard and interaction-time expiry checks.
The last change only added a wait for asynchronous coordinates in one XCTest case.

Kotlin2.4.21 / Compose1.12.2 / Gradle9.5.0 / AGP9.3.1 / JBR25.0.4.
Room2.8.5 / SQLite2.7.1 / KSP2.3.13 / Coroutines1.11.0.
Android API36 arm64 emulator AnimalSOS_P0 (emulator-5560).
iPhone SE3 / iOS26.4 simulator AnimalSOS-P0; Xcode/SDK27.2, arm64.

## Results

| Check | Result |
|---|---|
| Android host tests | 25 passed: 7 existing location tests and 18 draft repository/controller tests |
| Android app and test APKs | Build passed |
| Android Room | One native test passed: deferred-open retry, write, close/reopen, update and deletion |
| iOS Room | The same native database scenario passed on the simulator |
| Android UI | Five scenarios passed, including manual fallback, stored location, screen changes and activity recreation |
| iOS UI | Restart, unavailable GPS and failed-map scenarios passed; the corrected map/pan scenario passed separately |
| Process restart | Android force-stop and iOS terminate/relaunch preserved ID, fields and last-edit time; restored rows require review |
| Android backup | Database is under no_backup; merged manifest has allowBackup=false |
| iOS backup | The actual Application Support/Drafts directory reports isExcludedFromBackup=true |
| Visual inspection | Restored coordinates and explicit Saved/Not sent status render on both platforms |

All data is synthetic. No draft contents or precise locations are copied into
the report. Full local logs, databases and screenshots stay ignored.

## Reproduction

From the repository root:

```sh
scripts/with-mobile-env.sh mobile/gradlew -p mobile :composeApp:testAndroidHostTest :androidApp:assembleDebug :androidApp:assembleDebugAndroidTest :composeApp:assembleAndroidDeviceTest
```

Final build: .local/drafts-android-build-3.log, BUILD SUCCESSFUL.
The exported schema is mobile/composeApp/schemas/animalsos.drafts.data.DraftDatabase/1.json.
Its table/setup SQL also executed successfully against host SQLite.

```sh
adb -s emulator-5560 install -r mobile/composeApp/build/outputs/apk/androidTest/composeApp-androidTest.apk
adb -s emulator-5560 shell am instrument -w -r -e class animalsos.drafts.data.DraftDatabaseTest animalsos.shared.test/androidx.test.runner.AndroidJUnitRunner
adb -s emulator-5560 install -r mobile/androidApp/build/outputs/apk/debug/androidApp-debug.apk
adb -s emulator-5560 install -r mobile/androidApp/build/outputs/apk/androidTest/debug/androidApp-debug-androidTest.apk
adb -s emulator-5560 shell am instrument -w -r -e class dev.animalsos.spike.LocationPickerTest dev.animalsos.spike.test/androidx.test.runner.AndroidJUnitRunner
```

Room: .local/drafts-android-room.log, one test passed.
UI: .local/drafts-android-ui-final.log, five tests passed in 44.766 seconds.

```sh
scripts/with-mobile-env.sh mobile/gradlew -p mobile :composeApp:iosSimulatorArm64Test --device 19B1BE91-8317-4389-9278-F5E6CB690DDC
xcodebuild -project mobile/iosApp/iosApp.xcodeproj -scheme AnimalSOS -configuration Debug -destination 'platform=iOS Simulator,id=19B1BE91-8317-4389-9278-F5E6CB690DDC' -derivedDataPath .local/ios-build -resultBundlePath .local/ios-drafts-ui-1.xcresult -parallel-testing-enabled NO CODE_SIGNING_ALLOWED=NO test
```

The iOS Room test passed in .local/drafts-ios-room-1.log. Its storage code did not
change afterward. The native test task also ran the shared tests present at that
point; the later three controller regressions were verified by the final host run.

The first XCTest suite passed three cases and failed the map case because it read
the coordinate field before the asynchronous tap result arrived. The test now
waits for a valid coordinate. The corrected case passed in 15.819 seconds using
-only-testing:AnimalSOSUITests/AnimalSOSUITests/testMapPanChangesSelectedLongitude
and .local/ios-drafts-pan-2.xcresult. The other three cases are unchanged.
Use a fresh result-bundle path and the dedicated test runner for another run.

## Restart and backup verification

Android: prepare the synthetic draft through savedFieldsSurviveScreenChangesAndRecreation,
force-stop dev.animalsos.spike, snapshot its private Room files through run-as,
launch MainActivity, wait for Saved, force-stop and compare the records.
.local/android-draft-restart/result.json records stable ID, unchanged fields,
review-required state and no_backup placement.

iOS: testDraftSurvivesProcessRestart terminates and relaunches the app and checks
description, observation time and coordinates. A separate terminate/relaunch
check compared the Room row, including client_request_id and last edit time.
.local/ios-draft-restart/result.json records the successful comparison.

The actual iOS directory was located with simctl get_app_container. Foundation
URL.resourceValues(forKeys: [.isExcludedFromBackupKey]) returned true for
Library/Application Support/Drafts (.local/ios-draft-backup-proof.log).
This covers the database and its WAL/SHM files in that directory.

## Lifecycle and failure checks

The shared tests cover stable IDs, guest account attachment, signed-in account
switch/sign-out, the 30-day boundary, no activity refresh on reopen, interrupted
submission recovery, future observation rejection, failed writes/deletes/opens,
queued edits and deletion, foreground expiry, stale deletion confirmation and
expiry before editing or retrying a save.

One controller per process prevents independent windows from writing conflicting
draft copies. Deletion is bound to the confirmed request ID. Database opening is
deferred to IO so directory/backup failures reach the safe retry UI.

## Limits

Authentication UI, full SOS fields, photos and server submission belong to later
tasks. Account changes and sign-out are repository-boundary tests only.
No draft becomes published here. Autosave is durable only after Saved appears.
Expiry is enforced on open, foreground and interaction; no background timer is claimed.

Physical devices, minimum OS runtime, signed release builds and provider/store
acceptance remain open. The foundation's older unsigned device build does not
prove the Room-enabled device target.
