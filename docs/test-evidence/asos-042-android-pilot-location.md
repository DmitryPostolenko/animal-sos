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

## Manual confirmation and cold draft recovery

On December 10, 2026, the API 36 emulator ran the Android rehearsal release
from `30fd59f` against local HTTPS, Docker and Mailpit. An earlier English
[account deletion setup](asos-028-deletion.md#android-volunteer-deletes-an-account-with-an-active-assignment)
had timed out waiting for the location confirmation label. That run did not
capture the field state or whether the tap reached the button.

| Check | Observed result |
|---|---|
| Original English setup with fresh app data | Three consecutive runs confirmed the point, published the case and let the volunteer claim it. A separate diagnostic run repeated the original input and tap sequence ten times, changing the latitude each time. All ten confirmed. |
| Ordinary Android input with the software keyboard open | On a fresh English draft, the system keyboard was visible immediately before a single tap on **Confirm location**. The form displayed the confirmation and save status. After a force-stop, both entered values and the confirmation returned. |
| Signed-in reporter after a force-stop | Both English keyboard settings and Bulgarian with the software keyboard enabled passed. Each run restored both fields and the confirmation. Editing the latitude outside its range removed the confirmation. A new tap displayed the validation error. |

The earlier timeout remains unexplained. The shared case journey now checks
both field values, uses the keyboard's Done action, waits for the IME to hide
and taps the visible button once. A confirmation timeout reports whether the
fields match and whether validation or save indicators are present. The test
keeps the coordinate values out of that message.

### Repeat the cold-start check

Install the [rehearsal release and instrumentation APK](asos-040-android-pilot-case-journey.md#reproduce-locally)
on a dedicated API 36 emulator connected to the local HTTPS and Mailpit stack.
Start with fresh app data and set the app locale to `en-US` or `bg-BG`.
Run both phases on the same emulator and preserve its app data between them.

```sh
probe_point() {
  adb -s "$emulator_serial" shell am instrument -w \
    -e class "dev.animalsos.spike.PilotCaseJourneyTest#$1" \
    -e pilotManualPointProbe true -e pilotPolicyMailpitPort 18444 \
    dev.animalsos.spike.test/androidx.test.runner.AndroidJUnitRunner
}

probe_point savesAConfirmedManualPointInTheReporterDraft
adb -s "$emulator_serial" shell am force-stop dev.animalsos.spike
probe_point reopensTheConfirmedReporterPointAfterProcessRestart
```

Require `OK (1 test)` from each phase. The second phase opens the saved
reporter draft before changing either field.
