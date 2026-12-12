# Android Nearby results under overlapping public points

On 12 December 2026 the API 36 emulator (720 × 1440, 280 dpi) used the debug
app, bundled map style and local Docker API. The checkout was based on
`3f6dc8f` with the ASOS-049 test and fixture. No runtime source changed.

## Observations

The [fixture](../../backend/tests/android-nearby.sql) puts two private points
outside the initial viewport and shows both cases at its public center. The
third case reverses this arrangement. The instrumented test checks lazy list
keys even for off-screen rows, scrolls to each expected card and taps the
rendered marker. Distinct public district labels identify the selected case.

| Action | Observed result |
| --- | --- |
| Open Nearby and search the visible area | Three rows became two. A single pin offered both the dog and the cat. |
| Choose the cat | The public detail showed the cat's district. |
| Filter by dog | One row and one single-case marker remained. Tapping it opened the local dog's detail. The distant dog stayed outside the results. |
| Clear the animal filter | Both rows and the two-case chooser returned within the same bounds. |
| Clear the area | All three cards returned. |

On the same fixture, anonymous requests returned three records without a
filter, two inside the center box, two within one meter of the public center,
one within one meter of the distant public point and one dog in the center
box. Only the expected public summary fields were present. A second fixture
load failed before inserting any rows.

## Reproduction

Use a disposable Compose project with free development ports. Run the case
view integration suite separately from the Android fixture because it creates
its own data. Both commands below use the local development Compose file.
Use an unused local network override if the Docker address pool is full.

```bash
export ANIMAL_SOS_REPORTS_ENABLED=true ANIMAL_SOS_WORKER_DELIVERY_ENABLED=false ANIMAL_SOS_PUSH_MODE=off
dc=(docker compose -f infra/compose.dev.yaml)
geo="nearby-geo-$$"
app="nearby-app-$$"
"${dc[@]}" -p "$geo" up --build --wait api
"${dc[@]}" -p "$geo" run --rm --no-deps --build case-publication-test \
  go test ./internal/integration -run '^TestCaseViewsIntegration$' -count=1 -v
"${dc[@]}" -p "$geo" down --volumes
"${dc[@]}" -p "$app" up --build --wait api
"${dc[@]}" -p "$app" exec -T postgres psql -X -U animalsos -d animalsos \
  -v ON_ERROR_STOP=1 < backend/tests/android-nearby.sql
```

The Docker suite passed, including public-only bbox and radius queries,
pagination and region limits. On a fresh English or Bulgarian emulator,
set `ANDROID_SERIAL` to that emulator. With the Android SDK on the path, run
the [Android test](../../mobile/androidApp/src/androidTest/kotlin/dev/animalsos/spike/NearbyFiltersTest.kt) against the second stack.

```bash
scripts/with-mobile-env.sh mobile/gradlew -p mobile --offline \
  :androidApp:assembleDebug :androidApp:assembleDebugAndroidTest
adb install -r mobile/androidApp/build/outputs/apk/debug/androidApp-debug.apk
adb install -r mobile/androidApp/build/outputs/apk/androidTest/debug/androidApp-debug-androidTest.apk
adb shell am instrument -w -r -e pilotNearbyFilters true \
  -e class dev.animalsos.spike.NearbyFiltersTest \
  dev.animalsos.spike.test/androidx.test.runner.AndroidJUnitRunner
"${dc[@]}" -p "$app" down --volumes
```

Both APKs built. One instrumentation test ran and passed with status code 0.
This covers the local portion of AC-22. Provider tiles, configured attribution
and gestures on physical hardware still require a field check.
