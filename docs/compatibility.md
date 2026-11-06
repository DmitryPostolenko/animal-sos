# Compatibility matrix

ASOS-001 verified the environment. Library versions have yet to be selected or
built. See the [P0 environment inventory](test-evidence/p0-environment.md).
Selection and build proof are part of ASOS-002.

| Component | Selected version | Evidence |
|---|---|---|
| Kotlin / Compose | Not selected | No build/run |
| Ktor / serialization / Coroutines | Not selected | No integration |
| Room / SQLite / KSP | Not selected | No native draft proof |
| MapLibre Compose / native SDK | Not selected | No map proof |
| Gradle / AGP / JDK | Not selected | JDK 17.0.20.1/JBR25.0.4 and cached Gradle9.5/9.6. Build pending |
| Xcode / iOS SDK | Not selected | Xcode27.2/SDK27.2 installed. Build/run pending |
| Android SDK | Not selected | Platform36/36.1. Build/run pending |
| Go / Gin / pgx / sqlc | Not selected | Go1.27.1 installed. No backend |
| PostgreSQL / PostGIS | Not selected | No database |
| Node / TypeScript / Vite | Not selected | Node26.8.2 installed. No admin app |

Android API 28+ and iOS 16+ are the target minimums in the specification and
remain unverified. Confirm dependency compatibility during P0.

Record official sources, manifest and lockfile versions, commands, platforms,
results and limitations for the selected matrix. Do not use latest.
