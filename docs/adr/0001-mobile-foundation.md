# ADR 0001: mobile hosts and P0 candidate matrix

Status: Accepted for foundation; build/run evidence recorded.
Date: 2026-11-06.

## Decision

Use mobile/androidApp as Android application shell, mobile/composeApp as KMP
library/shared UI and static ComposeApp framework, mobile/iosApp as UIKit host.
Android uses the official Android-KMP library plugin; no legacy application+KMP
combination. This refines the target structure in specification §11.3/§14.

Validated foundation: Kotlin2.4.21, Compose Multiplatform1.12.2, AGP9.3.1, Gradle9.5.0,
JBR25.0.4 runtime with JVM17 bytecode; Android compile37/target36/min28;
iOS deployment16.0, installed Xcode27.2. Both Xcode configurations use arm64;
CMP1.12 resource synchronization does not support x86_64 simulator.
Info.plist enables CADisableMinimumFrameDurationOnPhone, required by Compose.

Room2.8.5/KSP2.3.13/SQLite2.7.1, Ktor3.6.1 and MapLibre Compose0.20.0 are
candidates for later P0 tasks, not validated integrations. Add dependencies only
when their first task uses them. Store/package identifiers remain unapproved;
dev.animalsos.spike is isolated development packaging.

## Rationale and limits

Compose1.12 needs API37. AGP9.3.1 is within Kotlin's explicit range; JBR25 avoids
its documented JDK17 lint issue. Xcode27.2 exceeds Kotlin's published Xcode26.4
row, so local compilation/run and the unverified floor are recorded explicitly.
Use stable components, not alpha versions copied from Room3 setup examples.

MapLibre0.20 supplies its native iOS runtime via Maven and needs system linker
flags later, reducing legacy cinterop/SPM wiring. Its API remains unstable behind
AnimalMap. If this matrix fails, investigate before downgrading; SDK36 + CMP1.10.3
and MapLibre0.13.1 is a documented fallback requiring native iOS6.25.1 linkage,
not an unreviewed automatic switch.

## Android pilot configuration

Android release packaging requires a normalized HTTPS API origin and a
complete versioned policy catalog. The application uses the platform trust
store and rejects cleartext. The debug source set owns the emulator URL and
map probe. The release shows manual location and the nearby list. A change
of origin selects a separate scope for secure sessions, installations,
chat drafts, report drafts and cached cases. See the
[build runbook](../runbooks/android-pilot.md).

## Primary sources checked

- https://kotlinlang.org/docs/multiplatform/multiplatform-compatibility-guide.html
- https://developer.android.com/kotlin/multiplatform/plugin
- https://developer.android.com/build/releases/agp-9-3-0-release-notes
- https://developer.android.com/develop/ui/compose/setup-compose-dependencies-and-compiler
- https://maplibre.org/maplibre-compose/getting-started/
- https://kotlinlang.org/docs/multiplatform/multiplatform-direct-integration.html
- https://developer.apple.com/xcode/system-requirements

## Evidence

[ASOS-002 evidence](../test-evidence/p0-foundation.md): Android API36 emulator
and iOS26.4 simulator build/run passed, including EN/BG resource rendering.
Unsigned iOS device build passed; physical devices and minimum runtime floors
remain untested. No map/Room/provider integration is implied.
