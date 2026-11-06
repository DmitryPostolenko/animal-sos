# Compatibility matrix

Status: versions have yet to be selected or verified. Update in ASOS-001/002.

| Component | Selected version | Evidence |
|---|---|---|
| Kotlin / Compose | Not selected | No build/run |
| Ktor / serialization / Coroutines | Not selected | No integration |
| Room / SQLite / KSP | Not selected | No native draft proof |
| MapLibre Compose / native SDK | Not selected | No map proof |
| Gradle / AGP / JDK | Not selected | Environment inventory pending |
| Xcode / iOS SDK | Not selected | iOS build/run pending |
| Android SDK | Not selected | Android build/run pending |
| Go / Gin / pgx / sqlc | Not selected | No backend |
| PostgreSQL / PostGIS | Not selected | No database |
| Node / TypeScript / Vite | Not selected | No admin app |

Android API 28+ and iOS 16+ are the target minimums in the specification and
remain unverified. Confirm dependency compatibility during P0.

Record official sources, manifest and lockfile versions, commands, platforms,
results and limitations for the selected matrix. Do not use latest.
