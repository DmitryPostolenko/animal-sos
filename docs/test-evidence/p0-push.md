# P0 — native push foundation

Date: 2026-11-06. Base: 86c3fbf, branch feat/native-push-foundation with the
SDK/adapters and tests in the working tree. ASOS-005 local SDK compatibility
check; real provider registration and delivery remain unverified.

## Environment and dependencies

macOS26.7.2 arm64, Xcode27.2/iOS SDK27.2, JBR25.0.4,
Kotlin2.4.21/Compose1.12.2, AGP9.3.1/Gradle9.5.0.
Android: AnimalSOS_P0, emulator-5560, API36. iOS: AnimalSOS-P0,
iPhone SE3, iOS26.4, 19B1BE91-8317-4389-9278-F5E6CB690DDC.

Android BoM35.1.0 resolves Firebase Messaging26.0.1, Common23.0.0,
Installations20.0.0, firebase-datatransport21.0.0 and the Android DataTransport
API/runtime/backend libraries5.0.0. Apple FirebaseMessaging13.1.1
is an exact SwiftPM dependency; Package.resolved pins its package graph.
Analytics and Crashlytics are not selected products. The Firebase umbrella
manifest resolves additional packages; the lockfile alone does not establish
which products are linked into the app.

## Android

From the repository root:

```sh
scripts/with-mobile-env.sh mobile/gradlew -p mobile :androidApp:assembleDebug :androidApp:assembleDebugAndroidTest
scripts/with-mobile-env.sh mobile/gradlew -p mobile :androidApp:dependencies --configuration debugRuntimeClasspath
adb -s emulator-5560 install -r mobile/androidApp/build/outputs/apk/debug/androidApp-debug.apk
adb -s emulator-5560 install -r mobile/androidApp/build/outputs/apk/androidTest/debug/androidApp-debug-androidTest.apk
adb -s emulator-5560 shell am instrument -w -r -e class 'dev.animalsos.spike.PushConfigurationTest,dev.animalsos.spike.LocationPickerTest#savedFieldsSurviveScreenChangesAndRecreation' dev.animalsos.spike.test/androidx.test.runner.AndroidJUnitRunner
```

PASS: build and three instrumentation cases. The installed app exposes
NotConfigured, and the Firebase app registry stays empty before and after that
check. The runtime package metadata has all three default-off flags; no
FirebaseInitProvider or POST_NOTIFICATIONS is packaged. Messaging classes link
without creating a messaging instance. The draft still saves and restores
through screen changes and Activity recreation.

Merged-manifest inspection found the FCM receiver protected by the Google SEND
permission and unexported Firebase/DataTransport services. The runtime dependency
graph includes Messaging/Core/Installations/DataTransport, with no Analytics or
Crashlytics module. This is configuration and local behavior evidence, not a
network capture or a delivery test.

Local artifacts: .local/push-android-build-1.log,
.local/push-android-dependencies.log, .local/push-android-tests-1.log.

## iOS

```sh
xcodebuild -resolvePackageDependencies -project mobile/iosApp/iosApp.xcodeproj -scheme AnimalSOS -clonedSourcePackagesDirPath "$PWD/.local/source-packages"
xcodebuild -project mobile/iosApp/iosApp.xcodeproj -scheme AnimalSOS -configuration Debug -destination 'platform=iOS Simulator,id=19B1BE91-8317-4389-9278-F5E6CB690DDC' -derivedDataPath .local/ios-build -clonedSourcePackagesDirPath "$PWD/.local/source-packages" -onlyUsePackageVersionsFromResolvedFile -parallel-testing-enabled NO -resultBundlePath .local/ios-push-tests-1.xcresult '-only-testing:AnimalSOSNativeTests/PushFoundationTests/testPushIsOffWithoutProviderConfiguration' '-only-testing:AnimalSOSUITests/AnimalSOSUITests/testDraftSurvivesProcessRestart' CODE_SIGNING_ALLOWED=NO test
```

PASS: package resolution, simulator build, hosted native test and the existing
process-restart UI test. The hosted test checks the actual AppDelegate adapter,
NotConfigured, the absent provider plist and all three packaged false flags.
The draft UI test restores fields after terminating and relaunching the app.

The built target graph and executable symbols include Messaging, Core and
Installations, plus DataTransport and utility dependencies. Analytics,
GoogleAppMeasurement and Crashlytics products are not linked. Firebase Core's
FIRAnalyticsConfiguration class is present; it is not the Analytics SDK.
The packaged Firebase privacy manifests are SDK disclosures, not observed traffic
or a completed product privacy declaration.

Local artifacts: .local/ios-push-tests-1.log and .xcresult;
.local/push-ios-package-inspection.json contains packaged flags, bundles,
selected targets and exact class-symbol checks.

## Provider scenarios still open

| Scenario | Missing implementation/input and required proof |
|---|---|
| Android registration and refresh | Dedicated Firebase Android app config for the chosen ID; explicit initialization and token lifecycle adapter; appropriate Google Play services device; safe backend binding and token rotation/revocation |
| iOS registration and refresh | Dedicated Firebase iOS app config; push capability and signed provisioning; APNs credentials configured in Firebase; explicit delegate and APNs-token wiring; supported test device |
| Permission allowed/denied/settings | Explicit permission UI and handling; Android notification permission declaration; native grant/deny/re-enable tests on supported OS versions |
| Foreground/background/cold start | Provider setup above, authorized test sends, payload handler and current-access-aware case router; capture actual delivery/navigation results on both platforms |
| Safe/revoked/late payload | Server notification pipeline, authenticated test accounts/cases and current-access checks; verify no private point/text leaks and no stale access after revocation |

No provider project, real account, credentials, token, signed APNs app or
notification send was created for this check. No permission prompt, token API,
FirebaseApp configuration or backend registration is wired in the application.
The map and Room draft use their existing local path independently of push.
The older common/Room/map test results remain applicable to their unchanged
implementation; this change reruns the startup-sensitive draft scenarios.

Native transitive libraries can run startup hooks, including Apple
GoogleDataTransport local registration. Default-off flags do not prove no
network traffic or cover an eventual configured installation with cached tokens.
Physical devices, target-minimum OS versions, release/signing and provider
acceptance remain open. P0 and AC-16/17 are not fully passed.

## Sources

- [Android setup](https://firebase.google.com/docs/cloud-messaging/android/get-started)
- [Apple setup](https://firebase.google.com/docs/cloud-messaging/ios/get-started)
- [Android release notes](https://firebase.google.com/support/release-notes/android)
- [Apple release notes](https://firebase.google.com/support/release-notes/ios)
- [Tagged Apple messaging implementation](https://github.com/firebase/firebase-ios-sdk/blob/13.1.1/FirebaseMessaging/Sources/FIRMessaging.m)
