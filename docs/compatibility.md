# Compatibility matrix

The mobile foundation builds on Android, iOS simulator and unsigned iOS device
targets. The map and manual location flow build and pass native UI tests on
Android API36 and the iOS26.4 simulator. See [foundation](test-evidence/p0-foundation.md),
[map](test-evidence/p0-map.md), [draft](test-evidence/p0-drafts.md) and
[push SDK](test-evidence/p0-push.md) and [billing evidence](test-evidence/p0-billing.md). The [inventory](test-evidence/p0-environment.md)
preserves the environment before additional tools were installed.

| Component | Version / decision | Evidence |
|---|---|---|
| Kotlin / Compose | 2.4.21 / 1.12.2 | Shared UI built for Android and iOS simulator |
| Gradle / AGP / JDK | 9.5.0 / 9.3.1 / JBR25.0.4 | Wrapper checksum; Android build PASS, JVM bytecode17 |
| Android SDK | compile37.0 / target36 / min28 | Platform37.0 rev2 installed; API36 emulator run PASS |
| Xcode / iOS SDK | 27.2 / 27.2; deployment16 | iOS26.4 simulator build/run PASS; foundation-only unsigned device build PASS |
| Ktor / serialization | Candidates 3.6.1 / 1.11.0 | Not yet direct dependencies |
| Coroutines | 1.11.0 | Draft write ordering and failure tests pass |
| Room / SQLite / KSP | 2.8.5 / 2.7.1 / 2.3.13 | Android/iOS Room round trips and app process restart pass; schema v1 exported |
| MapLibre Compose | 0.20.0; Android OpenGL runtime | Offline style, pin, gestures and failure fallback pass on Android/iOS simulators; MapTiler unverified |
| Native UI tests | AndroidX Compose 1.12.1 v2 / runner 1.7.0; XCTest | Five Android and four iOS scenarios pass; one iOS map test rerun after a test-only wait fix |
| Firebase Android | BoM35.1.0 / Messaging26.0.1 | Debug build and unconfigured runtime checks pass; no provider registration/delivery |
| Firebase Apple | FirebaseMessaging13.1.1, exact SwiftPM pin | Simulator build, native configuration check and draft restart pass; no signed APNs/provider proof |
| Play Billing | 9.1.0 | Android build and explicit disconnected-client check pass offline; store acceptance open |
| StoreKit2 / StoreKitTest | Xcode27.2 SDK; local probe on iOS27.2 | Final local catalog/purchase/unfinished probe passes twice; first run returned no unfinished transaction; real-store recovery open |
| Go / Gin / pgx / sqlc | Not selected | Go1.27.1 installed; no backend |
| PostgreSQL / PostGIS | Not selected | No backend database |
| Node / TypeScript / Vite | Not selected | Node26.8.2 installed; no admin app |

Executable versions are in mobile/gradle/libs.versions.toml and wrapper properties.
See [ADR0001](adr/0001-mobile-foundation.md) for topology and primary sources.
Kotlin officially lists Xcode26.4. The installed 27.2 is checked locally and
is not claimed to have upstream support. The iOS simulator uses arm64 only.
Android API28 and iOS16 remain target minimums without runtime proof.
Versions for future integrations are accepted only after the corresponding spike.
