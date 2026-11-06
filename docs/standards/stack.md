# Stack and compatibility

Specification §2 defines the stack. Mobile manifests pin the selected versions.
docs/compatibility.md records verification status and limits.

## Mobile

Kotlin/Compose Multiplatform, Ktor, kotlinx.serialization, Coroutines/Flow,
Room KMP and MapLibre Compose/MapTiler. Android API 28+ and iOS 16+ are targets
from the specification and need confirmation in P0.

The foundation uses Kotlin 2.4.21, Compose Multiplatform 1.12.2, AGP 9.3.1
and Gradle 9.5. The local helper selects JDK 25 and Android SDK (JBR 25 is
available locally). MapLibre Compose 0.20.0 and the Android OpenGL runtime build
and run with the offline demo on both platforms. Room 2.8.5, SQLite 2.7.1 and
KSP 2.3.13 also pass Android/iOS database and draft checks.
ADR-0001 describes the separate Android host.

Check Kotlin, Compose, KSP, Room, MapLibre, AGP, Gradle, JDK and Xcode together.
Pin stable versions. Alpha, beta and RC versions require an ADR
and a replacement plan. Consider a native map fallback inside AnimalMap.

Add SDKs to the narrowest source set. commonMain does not import Java-only or
platform APIs. The Swift or Android host wires the SDK; shared logic stays in Kotlin.

## Backend and admin

Go/Gin, PostgreSQL/PostGIS and pgx/sqlc. Pin the Go version and database images
after checking the toolchain. The worker uses a PostgreSQL outbox.
Use React/TypeScript/Vite and a selected package manager with a lockfile.

## External systems

Private R2, FCM/APNs, SMTP/Mailpit, MapTiler, StoreKit 2 and Play Billing.
Each integration has a named dev adapter and separate evidence from the real
system. Missing credentials do not count as a successful check.

## New dependencies

In the plan, state the purpose, module or source set, affected platforms,
alternative, privacy/licensing/size impact and verification.
Keep broad toolchain updates separate from unrelated product work.
