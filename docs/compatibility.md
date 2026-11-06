# Compatibility matrix

ASOS-002 completed the Android build and emulator run, the iOS simulator build
and run, and the unsigned iOS device build. See [P0 foundation](test-evidence/p0-foundation.md) for
evidence. The [inventory](test-evidence/p0-environment.md) preserves the snapshot
from before additional tools were installed.

| Component | Version / decision | Evidence |
|---|---|---|
| Kotlin / Compose | 2.4.21 / 1.12.2 | Shared UI built for Android and iOS simulator |
| Gradle / AGP / JDK | 9.5.0 / 9.3.1 / JBR25.0.4 | Wrapper checksum. Android build PASS, JVM bytecode17 |
| Android SDK | compile37.0 / target36 / min28 | Platform37.0 rev2 installed. API36 emulator run PASS |
| Xcode / iOS SDK | 27.2 / 27.2; deployment16 | iOS26.4 simulator build/run PASS. Unsigned device build PASS |
| Ktor / serialization / Coroutines | Candidates 3.6.1 / 1.11.0 / 1.11.0 | Not yet direct dependencies |
| Room / SQLite / KSP | Candidates 2.8.5 / 2.7.1 / 2.3.13 | ASOS-004. No integration yet |
| MapLibre Compose | Candidate 0.20.0 | ASOS-003. No map proof yet |
| Go / Gin / pgx / sqlc | Not selected | Go1.27.1 installed. No backend |
| PostgreSQL / PostGIS | Not selected | No database |
| Node / TypeScript / Vite | Not selected | Node26.8.2 installed. No admin app |

Executable versions are in mobile/gradle/libs.versions.toml and wrapper properties.
See [ADR0001](adr/0001-mobile-foundation.md) for topology and primary sources.
Kotlin officially lists Xcode26.4. The installed 27.2 is checked locally and
is not claimed to have upstream support. The iOS simulator uses arm64 only.
Android API28 and iOS16 remain target minimums without runtime proof.
Versions for future integrations are accepted only after the corresponding spike.
