# P0 — store billing foundation

Date: 2026-11-06. Base: 0191ae5, branch feat/store-billing-foundation with
SDK/adapters and tests in the working tree. ASOS-006 local compatibility check.
Support is disabled. Real store and backend purchase acceptance remain open.

## Environment and scope

The toolchain matches [push evidence](p0-push.md): macOS26.7.2 arm64,
Xcode27.2/iOS SDK27.2, Kotlin2.4.21/Compose1.12.2, AGP9.3.1/Gradle9.5.0,
JBR25.0.4. Dedicated Android emulator-5560/API36 and iOS26.4 simulator
19B1BE91-8317-4389-9278-F5E6CB690DDC.

Play Billing9.1.0 is pinned in the Android host. StoreKit2 comes from the
installed Apple SDK; StoreKitTest is used only in the native test target.
Neither native app adapter creates a billing client, fetches products, observes
transactions or opens checkout. Both report Disabled. There is no payment UI,
production catalog, ledger or entitlement grant.

## Android

```sh
scripts/with-mobile-env.sh mobile/gradlew -p mobile :androidApp:assembleDebug :androidApp:assembleDebugAndroidTest
scripts/with-mobile-env.sh mobile/gradlew -p mobile :androidApp:dependencies --configuration debugRuntimeClasspath
adb -s emulator-5560 install -r mobile/androidApp/build/outputs/apk/debug/androidApp-debug.apk
adb -s emulator-5560 install -r mobile/androidApp/build/outputs/apk/androidTest/debug/androidApp-debug-androidTest.apk
adb -s emulator-5560 shell cmd connectivity airplane-mode enable
adb -s emulator-5560 shell svc wifi disable
adb -s emulator-5560 shell svc data disable
# Wait until dumpsys connectivity reports Active default network: none.
adb -s emulator-5560 shell dumpsys connectivity
adb -s emulator-5560 shell am instrument -w -r -e billingSdkProbe true -e class 'dev.animalsos.spike.BillingFoundationTest,dev.animalsos.spike.PushConfigurationTest,dev.animalsos.spike.LocationPickerTest#savedFieldsSurviveScreenChangesAndRecreation' dev.animalsos.spike.test/androidx.test.runner.AndroidJUnitRunner
```

PASS: app/test builds and six instrumentation cases. Three billing checks verify
the disabled host, a DISCONNECTED/not-ready SDK client and packaged version/permission.
Two push checks still pass with an empty Firebase registry, and the draft screen
and Activity-recreation scenario still passes.

The first run was connected and had no network capture. Review of Billing9.1.0
showed that constructing the test client initializes DataTransport and disposing
it queues a diagnostic event even without a Play connection. The probe now requires the billingSdkProbe=true instrumentation argument and
asserts no active network before constructing a client. All six cases were
rerun with airplane mode, Wi-Fi and mobile data disabled; active default network
was none. After force-stopping only this dedicated test app, its generated
com.google.android.datatransport.events database and journal were removed before
networking was restored. Draft storage in no_backup was not touched.
This does not establish what the first connected run may have transmitted.
The final explicit opt-in run passed all six cases without skips. A normal suite
omits the SDK probe before client construction unless the argument is supplied.
Use only the dedicated test app for the queue cleanup below:

```sh
adb -s emulator-5560 shell am force-stop dev.animalsos.spike
adb -s emulator-5560 shell run-as dev.animalsos.spike rm -f databases/com.google.android.datatransport.events databases/com.google.android.datatransport.events-journal databases/com.google.android.datatransport.events-wal databases/com.google.android.datatransport.events-shm
adb -s emulator-5560 shell cmd connectivity airplane-mode disable
adb -s emulator-5560 shell svc wifi enable
adb -s emulator-5560 shell svc data enable
```

Do not reconnect the probe's emulator with the generated diagnostic queue still
present. This cleanup is specific to the unconfigured development test app and
must not be applied to an app with real queued events.

The installed manifest adds com.android.vending.BILLING and billing SDK version
metadata9.1.0. No fine/coarse location or notification permission and no
FirebaseInitProvider is added. Play Billing has a transitive dependency on
play-services-location19.0.0; its presence is not an application location request.
Its DataTransport requirements resolve to API/runtime/backend5.0.0, already used
by the Firebase Messaging dependency graph. No Analytics or Crashlytics product
is added. Neither dependency names nor a disconnected client prove zero SDK
telemetry; network traffic was not captured.

Artifacts: .local/billing-android-build-1.log, -2.log and -3.log,
.local/billing-android-dependencies.log, .local/billing-android-tests-3.log,
.local/billing-android-package-inspection.json and connectivity/queue-cleanup checks.

## iOS local StoreKit

```sh
xcodebuild -project mobile/iosApp/iosApp.xcodeproj -scheme AnimalSOS -configuration Debug -destination 'platform=iOS Simulator,id=19B1BE91-8317-4389-9278-F5E6CB690DDC' -derivedDataPath .local/ios-build -clonedSourcePackagesDirPath "$PWD/.local/source-packages" -onlyUsePackageVersionsFromResolvedFile -parallel-testing-enabled NO -resultBundlePath .local/ios-billing-default-4.xcresult '-only-testing:AnimalSOSNativeTests' CODE_SIGNING_ALLOWED=YES CODE_SIGN_IDENTITY=- test
```

The app and native tests build. On iOS26.4, the disabled support gate, existing
push gate and draft process-restart UI case passed. The initial unsigned
StoreKit probe failed with SKInternalErrorDomain Code3; storekitd reported
not entitled for OctaneSaveConfigurationRequest / not installed for development.
Its subsequent Product.products call made an anonymous sandbox lookup for the
DEMO ID and returned an empty list. No purchase occurred.

The test now fails closed before a general catalog request unless the local
session responds and SKTestSession returns a transaction in the Xcode environment.
Normal simulator ad-hoc signing alone did not fix the iOS26.4 service failure.
That rerun stopped at the new guard, before catalog/purchase calls.

The same signed binary on the dedicated AnimalSOS-StoreKit-P0 iPhone17/iOS27.2
simulator C96A1AFA-67F1-440E-8641-08E8C5CB272B activated the local session, created a
synthetic Xcode transaction and returned the expected DEMO catalog/type/price.
That run's unfinished-transaction assertion failed: the local store query returned
zero transactions. No finish call preceded that query. Neither automatic
completion nor verification failure was established. The sanitized service excerpt
is in .local/ios-storekit-recovery-diagnostic.log.

The ordinary AnimalSOS scheme intentionally omits the local SDK probe. The
separate AnimalSOSStoreKit scheme supplies ANIMAL_SOS_STOREKIT_PROBE=1 and selects
only the probe; an enabled probe still fails on setup or recovery errors.
The final ordinary native suite passed two cases and intentionally skipped the
opt-in probe. The enabled AnimalSOSStoreKit run then passed its exact test without
skipping: local configuration, synthetic purchase, catalog and matching verified
unfinished transaction followed by test cleanup. The earlier zero-result cause
is not established; this is not proof of production cold-start recovery.
A controlled test-without-building repeat of the same opt-in scheme also passed
the exact case without skips (.local/ios-billing-probe-6.log/.xcresult).
The final local probe passed twice. The empty result from the first run on the
new simulator remains unexplained. The draft UI pass from the prior run is reused
for unchanged code.

Run the explicit SDK probe on the separate simulator with:

```sh
xcodebuild -project mobile/iosApp/iosApp.xcodeproj -scheme AnimalSOSStoreKit -configuration Debug -destination 'platform=iOS Simulator,id=C96A1AFA-67F1-440E-8641-08E8C5CB272B' -derivedDataPath .local/ios-build -clonedSourcePackagesDirPath "$PWD/.local/source-packages" -onlyUsePackageVersionsFromResolvedFile -parallel-testing-enabled NO -resultBundlePath .local/ios-billing-probe-5.xcresult '-only-testing:AnimalSOSNativeTests/BillingFoundationTests/testLocalDemoCatalogAndUnfinishedTransaction' CODE_SIGNING_ALLOWED=YES CODE_SIGN_IDENTITY=- test
```

Artifacts: .local/ios-billing-tests-1/2.log, .local/ios-billing-storekit-3.log,
.local/ios-billing-default-4.log, .local/ios-billing-probe-5.log and their result
bundles. Local SDK evidence is separate from the ordinary native suite and real store
release gates.

DEMOSupport.storekit is a local test fixture in AnimalSOSNativeTests, not the
application resource phase. It defines one synthetic consumable and placeholder
price. Normal launch has no StoreKit configuration. No fixture is synced to
App Store Connect. A hosted XCTest build embeds the test bundle under the app
PlugIns directory; the fixture is not a normal app resource or production catalog. The local transaction probe uses an iOS17+ test API; the
application still targets iOS16, whose runtime behavior remains unverified.

## Real store scenarios still open

| Scenario | Missing input/implementation and required proof |
|---|---|
| Apple catalog and sandbox checkout | Animal SOS App Store Connect app and final bundle ID, configured one-time products, appropriate agreements/access, sandbox tester and signed test setup; prove store-localized catalog and sandbox checkout |
| Play catalog and license testing | Matching Play Console app/package, configured products, license-tester account and Play-enabled device; verify the test payment instrument and actual purchase flow. A test track adds separate distribution evidence; license testers can also use matching sideloaded debug builds |
| Pending/cancelled/failed | Purchase state implementation plus native store scenarios; pending must not become confirmed, and cancellation/failure must leave rescue unchanged |
| Restart and duplicate processing | Unfinished StoreKit transactions/Play purchases after process death, backend evidence verification and idempotent ledger; then retry-safe finish/consume after one durable ledger entry |
| Invalid/refunded/revoked evidence | Server verification, notifications and reconciliation; reject invalid evidence and apply the current transaction state |
| Monthly support | Separate product/store gate and full subscription lifecycle. Remains disabled |

The test-only StoreKit probe is not application purchase handling, verified
revenue, server ledger evidence or App Store sandbox acceptance. Constructing a
Play client without connecting does not verify Play availability or billing.
No store app/product/account is created and no real money is charged.
The prior common/Room/map checks apply to unchanged implementation; this change
rechecks startup-sensitive draft and disabled push behavior.
P0, AC-29/30/32 and M1 store gates are not fully passed.

## Sources

- [Play Billing release notes](https://developer.android.com/google/play/billing/release-notes)
- [Play integration](https://developer.android.com/google/play/billing/integrate)
- [Play license testers and test tracks](https://developer.android.com/google/play/billing/test)
- [Local StoreKit configuration](https://developer.apple.com/documentation/xcode/setting-up-storekit-testing-in-xcode)
- [SKTestSession](https://developer.apple.com/documentation/storekittest/sktestsession)
