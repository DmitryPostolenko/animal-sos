# Nearby filter accessibility on Android

Tested on 12 December 2026 on an API 36 emulator. The branch started at
`b3dc12a`. The first run added only the regression test to the mobile tree.
The second included the shared picker change and the Nearby opt-in.

## Button identity

The separate category headings left three clickable controls with the same
initial value. Both tests failed on the first button. Compose reported
`Any` in English and `Всички` in Bulgarian. Navigating directly to a button
lost the distinction between animal type, status and situation.

Each Nearby button now includes the category and value. The dialog retains
its heading. The independent heading and value layout remains the default
for draft and lifecycle forms.

## Reproduction and results

Use an isolated Android emulator with `ANDROID_SERIAL` set and the Android SDK
on the path. Run from the repository root.

```bash
scripts/with-mobile-env.sh mobile/gradlew -p mobile --offline :composeApp:assembleAndroidDeviceTest
adb install -r mobile/composeApp/build/outputs/apk/androidTest/composeApp-androidTest.apk
adb shell am instrument -w -r -e class animalsos.cases.NearbyFilterAccessibilityTest \
  animalsos.shared.test/androidx.test.runner.AndroidJUnitRunner
```

Both [device tests](../../mobile/composeApp/src/androidDeviceTest/kotlin/animalsos/cases/NearbyFilterAccessibilityTest.kt) passed with a 320 dp panel
and 200% font. They checked each category before selection, the option in
its dialog, the new value and the reset. They also verified that the three
selected values reached the filter model and clearing removed all three.

| Control | English selection | Bulgarian selection |
| --- | --- | --- |
| Animal type | Wild mammal | Див бозайник |
| Status | In progress | В процес на работа |
| Situation | Road accident | Пътнотранспортно произшествие |

Each checked action had a button role, was enabled and reachable by scrolling,
measured at least 48 dp in each dimension and reported no text layout overflow.
The long Bulgarian situation and reset labels were included.

## Full screen

With the disposable [Nearby fixture](asos-049-android-nearby.md#reproduction),
set the dedicated emulator's system font scale to 2.0 before running
`NearbyFiltersTest`. Restore its previous value afterwards. On the 720 × 1440,
280 dpi emulator the debug app passed the map, chooser and reset scenario
against Docker at that scale. In a separate English run, Android UI Automator
showed three enabled clickable views with distinct text children. Selecting
Dog changed the animal action to `Animal type · Dog`. Clearing restored all three
category names and default values. The test emulator returned to scale 1.0.

The offline Gradle tasks `:composeApp:testAndroidHostTest` (154 passed, zero
skipped), `:androidApp:assembleDebug`, `:androidApp:assembleDebugAndroidTest`,
`:androidApp:lintDebug` and `:composeApp:compileKotlinIosSimulatorArm64` passed.
The iOS result covers compilation only. AC-33 still requires physical TalkBack
and VoiceOver checks for spoken output and focus order.
