# ASOS-042 Android pilot foreground location

## Local results

Date 2026-12-01. Base `1758bd6`. The pilot release used synthetic policy
files and a reserved HTTPS origin, with a temporary local signer. The
Android emulator reported API 36. No service credentials were needed.

- Three release instrumentation scenarios passed. No prompt appeared before
  the explicit location action. System denial preserved manual confirmation.
  A granted permission and synthetic GPS fix populated an unconfirmed point.
  Confirmation and subsequent manual editing behaved as expected. With device
  location disabled and permission granted, the previous confirmed manual
  point stayed intact. A separate Android adapter test cancelled a pending
  permission request, started a new one and discarded the old response.
- Android `DraftDatabaseTest` passed both tests. The legacy draft survived
  migration to schema 4, and GPS source and accuracy survived a close/reopen.
  `testAndroidHostTest` passed all 32 selected location and HTTP tests, including
  the confirmed GPS payload and omission of a request for an unconfirmed point.
- The iOS simulator ran 139 shared and native tests, including both Room tests.
  The existing Android development `LocationPickerTest` passed all five tests.
- Release assembly, release lint and Android runtime dependency locks passed.
  The merged release manifest contained coarse and fine location permissions.
  Background location permission was absent.

[ASOS-043](asos-043-android-api28-pilot.md) records the later API 28 follow-up.
GPS hardware and signed physical-device verification remain open. The iOS
location permission flow requires its own implementation.

## Reproduce locally

Build the [Android pilot APK](../runbooks/android-pilot.md#assemble-and-inspect)
with synthetic policies and a reserved HTTPS origin. Also assemble the
`:androidApp:assembleDebugAndroidTest` and `:composeApp:assembleAndroidDeviceTest`
APKs. Use a matching local signer for the pilot and UI test APKs. Install
and clear test app data only on the dedicated emulator before each permission
scenario.

```sh
adb -s "$emulator_serial" shell am instrument -w \
  -e class 'dev.animalsos.spike.PilotLocationPermissionTest#decliningPermissionStillAllowsManualPointConfirmation' \
  -e pilotLocationProbe true dev.animalsos.spike.test/androidx.test.runner.AndroidJUnitRunner
```

Run the grant scenario the same way with method
`grantingPermissionProposesOneFixAndLeavesConfirmationToTheReporter`. During
that scenario, feed the emulator a synthetic fix using
`adb -s "$emulator_serial" emu geo fix 0.0057 0.0052` once per second until the
fields fill. For `disabledLocationKeepsTheConfirmedManualPoint`, disable
location on the dedicated emulator with `adb -s "$emulator_serial" shell cmd
location set-location-enabled false` before the fresh run. Restore the original
setting afterward. Run `cancelledPermissionWaitCanRetryAndIgnoresTheOldCallback`
with fresh app data to verify request cancellation and correlation. Run the
native migration and reopen checks after installing
`composeApp-androidTest.apk` on the same emulator:

```sh
adb -s "$emulator_serial" shell am instrument -w \
  -e class animalsos.drafts.data.DraftDatabaseTest \
  animalsos.shared.test/androidx.test.runner.AndroidJUnitRunner
```

Use the local host tests for the publication body, with the established
`testAndroidHostTest` task and test classes `animalsos.report.LocationSelectionTest`
and `animalsos.cases.HttpCaseApiTest`.
