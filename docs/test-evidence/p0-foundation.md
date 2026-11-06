# P0 foundation evidence (ASOS-002)

Date: 2026-11-06. Branch: feat/kmp-foundation; implementation working tree.
Source specification unchanged. No external credentials, publication or paid resources.

## Environment and commands

macOS26.7.2 arm64, JBR25.0.4, Gradle9.5.0, Kotlin2.4.21, CMP1.12.2, AGP9.3.1.
Android SDK platform37.0 revision2; target36/min28. Xcode27.2/SDK27.2.
iOS deployment16; framework/hosts use arm64, including Apple Silicon simulator.

From repository root:

```sh
scripts/with-mobile-env.sh --check
scripts/with-mobile-env.sh mobile/gradlew -p mobile :androidApp:assembleDebug --console=plain
xcodebuild -project mobile/iosApp/iosApp.xcodeproj -scheme AnimalSOS -configuration Debug -destination 'generic/platform=iOS Simulator' -derivedDataPath .local/ios-build CODE_SIGNING_ALLOWED=NO build
xcodebuild -project mobile/iosApp/iosApp.xcodeproj -scheme AnimalSOS -configuration Debug -destination 'generic/platform=iOS' -derivedDataPath .local/ios-device-build CODE_SIGNING_ALLOWED=NO build
```

| Check | Result | Limit |
|---|---|---|
| Environment helper | PASS, JBR25.0.4 and local SDK selected | Child-process environment only |
| Android assembleDebug | PASS, exit0 | Debug package dev.animalsos.spike |
| Android install/launch | PASS on dedicated AnimalSOS_P0, API36 arm64 | Not physical device or API28 floor |
| Android visible shared screen | PASS, screenshot inspected | Static EN screen, not product flows |
| Xcode simulator build | PASS, exit0 | No signing; Apple Silicon |
| Xcode device build | PASS, exit0 | Unsigned build, never physical run |
| iOS simulator launch/screen | PASS, shared screen inspected | iPhone SE3, iOS26.4; separate AnimalSOS-P0 |
| EN/BG resource selection | PASS on Android and iOS | Visual layout check, not linguistic approval |
| plutil / shell syntax | PASS | Configuration syntax only |
| Helper isolated checks | PASS: invalid JDK/SDK, paths with spaces, arguments and exit-code forwarding | Temporary harness, no application behavior claim |

## Diagnosis and corrections

- SDK package name is `platforms;android-37.0`; the initial `android-37`
  install failed without modifying the project. sdkmanager list identified the
  stable package; installed without a new license prompt.
- The first generic iOS simulator build requested x86_64. CMP1.12 resource sync
  rejected it (`Unknown iOS simulator arch`). The project now declares arm64,
  matching configured Kotlin targets; the next simulator build passed.
- Existing Android emulator-5554 answered ADB transport but shell/install/launch
  were slow, and launch returned timeout. A separate AnimalSOS_P0 AVD on port5560
  booted and returned `Status: ok`, `LaunchState: COLD`. No existing AVD was
  erased or stopped.
- First Kotlin/Native build downloaded LLVM dependencies. No manual cache deletion.
- First iOS launch exited with Compose strict plist sanity check. Added the
  required CADisableMinimumFrameDurationOnPhone=true; rebuilt simulator and
  unsigned device packages, then inspected the running app in EN and BG.
- New iOS simulator first boot completed after migration; boot alone was not
  counted as application success.
- Build warnings: deprecated Compose dependency shortcuts and one Android native
  debug-symbol stripping warning; neither prevented APK build.

## Observed screen and artifacts

Android screenshot `.local/foundation-android.png`: Animal SOS heading, reporting
message and no-guaranteed-response notice, readable within safe areas. No fake
publish action, network request or payment flow.
iOS screenshot .local/foundation-ios.png and both *-bg.png screenshots were
inspected: shared screen is readable, Bulgarian resources selected, no clipping.
Locale checks used Android cmd locale set-app-locales and iOS launch arguments
-AppleLanguages / -AppleLocale, scoped to this dev app.
Local logs/screenshots are ignored artifacts, not committed user data.

## Remaining gates

API28 and iOS16 runtime proof, physical devices, release signing/store acceptance,
map/Room/native SDKs and provider/store configurations remain unverified.
Xcode27.2 is newer than Kotlin's published Xcode26.4 compatibility row; local
build success does not expand upstream support guarantees.
English/Bulgarian resources are a first draft, not a complete localization review.
No unit suite was added for the static screen. Behavioral tests begin with map
selection/draft state. CI belongs to ASOS-011.
