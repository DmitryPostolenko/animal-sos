# ASOS-015 — Mobile SOS publication

Date: 2026-11-24. Base: 4fe642e. Development API, PostGIS and Mailpit use an
isolated Docker Compose project. The app uses synthetic inputs and a local
map style.

## Verification

- The Android runtime lock, debug and instrumentation APK builds, and lint
  passed. The Android host suite passed 51 tests.
- The Android API 36 emulator passed the two publication phases, the five
  location picker scenarios, and the two Room scenarios including v1 upgrade.
  The first publication attempt outside coverage leaves the report editable.
  After a truncated successful response the app stays pending. A separate
  instrumentation run after force-stop opens the original case. The public
  list, regional directory and My cases remain accessible.
- The first Android API 37 UI run stopped in Espresso input setup with
  `NoSuchMethodException: android.hardware.input.InputManager.getInstance`.
  UI interaction was verified on API 36. The app and tests compile against
  the configured API 37 SDK.
- The iOS simulator build and all 55 Kotlin simulator tests passed on Xcode
  27.2 with an iPhone 18 Pro. The two Room tests cover v1 migration and reopen.
- The iOS publication UI test passed with Mailpit sign-in, manual location,
  unavailable map, outside coverage, a truncated receipt, and app termination
  and relaunch. The test opened the confirmed report, My cases and the regional
  directory. Earlier attempts exposed the system keyboard introduction and a
  test setup race. The final test starts with a draft on the dedicated simulator
  and scrolls within the active form. The four existing iOS UI scenarios also
  passed after moving the draft deletion action to the start of Details.
- PostGIS confirms one case, one creation event and one dispatch job for each
  of the Android and iOS reports after retry.

- The shared suite on both targets verifies that a reporter can reload
  configuration after a service pause. The same draft and point survive
  the reload, and a current configuration clears the read-only notice.

## Reproduction

Start an isolated backend and enable the synthetic seed region. The debug
app expects the proxy on port 18080 and Mailpit on port 18025.

```sh
export ANIMAL_SOS_API_PORT=18180 ANIMAL_SOS_REPORTS_ENABLED=true
docker compose -p animal-sos-mobile-probe -f infra/compose.dev.yaml up --build --wait api
docker compose -p animal-sos-mobile-probe -f infra/compose.dev.yaml run --rm seed
docker compose -p animal-sos-mobile-probe -f infra/compose.dev.yaml exec -T postgres \
  psql -X -v ON_ERROR_STOP=1 -U animalsos -d animalsos \
  -c "UPDATE service_regions SET enabled = true WHERE id = '00000000-0000-4000-8000-000000000001'"

docker run -d --rm --name animal-sos-mobile-proxy \
  --network animal-sos-mobile-probe_default -p 127.0.0.1:18080:8080 \
  -v "$PWD/scripts/mobile-publication-proxy.py:/probe.py:ro" \
  python:3.13.13-slim-bookworm@sha256:355bfa66770995d7e9a0da4b3473b44d0cb451f6b56f5615ad9c39e3c4eca03f \
  python -B /probe.py
```

The proxy truncates the first committed receipt for each synthetic draft made
by these tests. Other responses pass through. The proxy binds to loopback and
keeps request contents out of its logs. Use fresh development app data on
dedicated simulators and emulators.

```sh
make mobile-check
scripts/with-mobile-env.sh mobile/gradlew -p mobile \
  :androidApp:assembleDebugAndroidTest :composeApp:assembleAndroidDeviceTest

# After installing the two androidApp APKs on the dedicated emulator:
for step in savesOutsideCoverageAndWaitsForLostReceipt recoversTheCommittedCaseAfterProcessRestart; do
  adb -s "$ANDROID_SERIAL" shell am force-stop dev.animalsos.spike
  adb -s "$ANDROID_SERIAL" shell am instrument -w -e publicationLocalProbe true \
    -e class "dev.animalsos.spike.MobilePublicationTest#$step" \
    dev.animalsos.spike.test/androidx.test.runner.AndroidJUnitRunner
done

scripts/with-mobile-env.sh mobile/gradlew -p mobile \
  :composeApp:iosSimulatorArm64Test --device "$ANIMAL_SOS_IOS_SIMULATOR"
scripts/with-mobile-env.sh xcodebuild -project mobile/iosApp/iosApp.xcodeproj \
  -scheme AnimalSOS -configuration Debug \
  -destination "platform=iOS Simulator,id=$ANIMAL_SOS_IOS_SIMULATOR" \
  -derivedDataPath .local/asos-015-ios -parallel-testing-enabled NO \
  -only-testing:AnimalSOSUITests/AnimalSOSUITests/testMobilePublicationRecoversAfterProcessRestart test
```

Verify exactly one case, one creation event and one dispatch job per synthetic
report in the isolated database. Stop the proxy before stopping Compose.

```sh
docker stop animal-sos-mobile-proxy
docker compose -p animal-sos-mobile-probe -f infra/compose.dev.yaml down --volumes
```

## Operating limits

Publication uses the development API and displayed demo UGC revision. The map
uses synthetic styling and shows only approximate case pins. The regional
directory can return an empty state when no reference contacts are configured.
Provider maps, native GPS permissions, real legal documents, dispatch delivery
and physical-device release acceptance have their own gates.
