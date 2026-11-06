# ExecPlan: ASOS-002 — KMP foundation

Status: Completed
Created: 2026-11-06 / Agent
Task: ASOS-002

## Purpose / Big Picture

Deliver a minimal working Android/iOS app with one shared Compose screen.
Record a verifiable matrix and reproducible build and run commands before
adding the map and Room.

## Non-Goals / Out of Scope

No backend, SOS publishing, maps, database, purchases, push notifications or
production signing. Room, MapLibre and Ktor versions are candidates for later
tasks; integration remains unverified. Do not automatically accept new licenses
or modify neighboring projects.

## Progress

- [x] (2026-11-06) ASOS-001 merged; the current environment and lack of keys were known.
- [x] (2026-11-06) Checked official compatibility and topology sources.
- [x] (2026-11-06) Created the Gradle wrapper and catalog, shared UI, and Android and iOS hosts.
- [x] (2026-11-06) Android and iOS simulator build/run and EN/BG screen inspection PASS; unsigned iOS device build PASS.
- [x] (2026-11-06) Recorded evidence and limitations; independent review found no actionable defects.

## Surprises & Discoveries

Xcode27.2 is newer than Kotlin's published Xcode26.4 compatibility row.
CMP1.12.2 requires compileSdk37. The exact catalog name is platforms;android-37.0.
The package was installed and explicit minorApiLevel=0 points to it.
Build Tools37 does not replace Android SDK Platform37.

## Decision Log

- Decision: primary candidate Kotlin2.4.21, CMP1.12.2, AGP9.3.1, Gradle9.5.0,
  JBR25, compileSdk37/target36/min28; iOS deployment16.
  Rationale: stable versions and a path to MapLibre0.20 without the legacy iOS SPM bridge.
  Date/Author: 2026-11-06 / Agent.
- Decision: a separate androidApp host and composeApp KMP library.
  Rationale: the official Android-KMP plugin does not replace the application plugin.
  Date/Author: 2026-11-06 / Agent.
- Decision: dev.animalsos.spike is a local development identifier.
  Rationale: leave it unregistered and do not claim it is an approved store ID.
  Date/Author: 2026-11-06 / Agent.

## Outcomes & Retrospective

Android assembleDebug: PASS. The first Xcode build compiled the native framework
but the generic simulator requested x86_64, which Compose1.12 no longer supports.
The project was limited to arm64 for Apple Silicon simulators and devices;
the repeat build passed. Launch revealed the required
CADisableMinimumFrameDurationOnPhone setting. After the plist fix, both iOS
builds and the visible simulator run passed. Android also passed. The evidence
contains details and identifies unverified minimum OS versions and physical devices.

## Context and Orientation

Source: specification §2.3/14/18, ASOS-002, AC-35.
The starting tree held only docs. The implementation added mobile/ and scripts/.
Branch feat/kmp-foundation.
An isolated agent owns mobile/iosApp and the iOS Kotlin entry; root owns Gradle,
Android, shared UI and docs. Another agent can prepare scripts/with-mobile-env.sh
without running builds. Root handles Git and builds.

## Architecture

mobile/androidApp is the application shell.
mobile/composeApp holds shared UI/domain/data and the native ComposeApp framework.
mobile/iosApp is the UIKit host; no SwiftUI/Figma translation is required.
The shared App() composable has no network side effects.
Use localized resources from the first screen; platform source sets implement native entry.

## Plan of Work

Create the platform hosts and selected Gradle topology. Add only dependencies
used by the implementation. Check SDK installation without automatically
accepting a new license. Root runs builds and launches and records commands
and the actual device/runtime.

## Concrete Steps

Created mobile/settings.gradle.kts, build.gradle.kts, the catalog and wrapper,
androidApp/composeApp source sets, the UIKit host and project, and
scripts/with-mobile-env.sh. See docs/test-evidence/p0-foundation.md for commands
run and device configurations. SDK37.0 was installed; no new licenses were accepted.
Android assembleDebug and Xcode simulator/device build: exit0.
The dedicated emulator and simulator displayed the shared screen in EN and BG.

## Validation and Acceptance

Android and iOS show one shared Animal SOS screen with no fake submit action.
Recorded build exit codes, screenshots and inspection, and exact toolchain and
runtime. iOS16 runtime and physical devices remain separately marked not run
when unavailable. Root checked agent changes; independent review of code and
evidence found no actionable issues. The staged Git diff check passed; the
specific commit and GitHub gates are recorded in the PR.

## Risks and Mitigations

Xcode27 is outside the published matrix. Run an actual build, preserve the
warning and do not claim official support. Investigate the exact cause of any
compilation blocker. Keys are unavailable, so SDKs requiring credentials are
not initialized. Do not stop another emulator or clear its apps.

## Idempotence and Recovery

Gradle clean is optional; do not delete global caches. Install a separate dev
package. The dedicated iOS test simulator can be stopped after verification.
Do not force-push or remove unrelated files as part of this plan.

## Interfaces and Dependencies

Kotlin2.4.21, CMP1.12.2, AGP9.3.1, Gradle9.5.0; runtime JBR25.
androidx.activity:activity-compose1.13.0; Compose Foundation/resources.
Room, KSP, MapLibre and Ktor are documented candidates and are added when first used.

## Artifacts and Notes

ADR: docs/adr/0001-mobile-foundation.md.
Evidence after execution: docs/test-evidence/p0-foundation.md.
Official sources are recorded in the ADR and compatibility matrix.
