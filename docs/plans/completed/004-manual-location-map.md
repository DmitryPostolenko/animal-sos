# ExecPlan: ASOS-003 — map and manual location

Status: Completed
Created: 2026-11-06
Task: ASOS-003

## Purpose / Big Picture

Android/iOS users can select a map point or enter coordinates and explicitly
confirm the location. Map failure and unavailable GPS leave the manual path usable.

## Non-Goals / Out of Scope

No MapTiler configuration, geocoding, backend, SOS submission,
Room, production GPS adapter, or publication. The offline DEMO style is not a
street map or proof of MapTiler integration. Do not invent local contacts.

## Progress

- [x] (2026-11-06) ASOS-002 merged; foundation builds and runs on both platforms.
- [x] (2026-11-06) MapLibre0.20 APIs/native linkage checked against primary sources.
- [x] (2026-11-06) Seven domain tests pass: validation, explicit confirmation, reset on edits.
- [x] (2026-11-06) MapLibre adapter, offline DEMO style, pin and EN/BG form implemented; Android build passes.
- [x] (2026-11-06) Four Android and three iOS native UI scenarios pass: manual entry, map taps/gestures, failed style and unavailable GPS.
- [x] (2026-11-06) iOS map build/run, screenshots, evidence and compatibility recorded.
- [x] (2026-11-06) Native validation and independent code review completed; camera lifecycle and pan assertion findings resolved.

## Surprises & Discoveries

MapLibre0.20 uses snapshot StyleLoadState and the new MapInteractions DSL.
Its iOS runtime is supplied through Maven; Xcode links the system libraries.
Style Ready does not prove remote tile availability.
The Android SDK declares INTERNET/ACCESS_NETWORK_STATE through its manifest;
the fixture contains no remote data sources. No GPS/background permissions are added.
Native XCTest UI tests run on a dedicated simulator.
The Android v1 Compose test rule resumed a map callback off the main thread;
the v2 rule fixes dispatcher scheduling. Normal debug launches also render the map.
testTagsAsResourceId is Android-only and is excluded from commonMain.
XCTest checks that the keyboard Done button is hittable before tapping it.

## Decision Log

- Decision: use a keyless local DEMO style with synthetic geometry.
  Rationale: external configuration is unavailable; the provider gate remains open.
  Date: 2026-11-06.
- Decision: keep coordinate/selection domain free of Compose/SDK types and validate finite named lat/lon.
  Rationale: prevent coordinate reversal and stale confirmation after edits.
  Date: 2026-11-06.
- Decision: ManualOnlyLocationProvider returns Unavailable and requests no GPS permission.
  Rationale: P0 verifies the independent manual path; real GPS adapters and
  permission proof remain separate work before product acceptance.
  Date: 2026-11-06.
- Decision: inject invalid-style scenarios through dev launch arguments/intent extras.
  Rationale: reproduce native style failure without provider keys or debug controls in the form.
  Date: 2026-11-06.
- Decision: use the ASCII keyboard and disable autocorrection for coordinates.
  Rationale: decimal keypads can omit the minus sign on either platform.
  Date: 2026-11-06.

## Outcomes & Retrospective

Android/iOS builds, four Android UI scenarios and three iOS UI scenarios pass. Seven
unchanged domain tests pass. Screenshots show the pin, moved viewport and manual
confirmation after style failure. The local flow is verified; MapTiler provider
proof and native GPS permission scenarios have not run.

## Context and Orientation

INV-07, FR-REPORT-01/02, specification section7; AC-02/03 partially.
Branch feat/manual-location-map starts at the merged foundation.

## Architecture

GeoPoint(lat, lon) and LocationSelection are immutable SDK-free domain types.
AnimalMap accepts GeoPoint/callbacks and hides MapLibre/Spatial K.
LocationPicker renders selection/status and sends actions.
ManualOnlyLocationProvider has an explicit unavailable result.
App wires the screen and dev scenario. Persistence belongs to ASOS-004.
An explicitly confirmed point recenters the map; typing does not force recentering.

## Plan of Work

Add MapLibre0.20 and its Android OpenGL runtime plus iOS system linker flags.
Implement critical selection tests, state, adapter and UI. Use EN base/BG draft
resources. Keep fields and confirmation available during loading/failure.
Editing either field or choosing a new point clears confirmation.
Use native test frameworks to check real controls and gestures.

## Concrete Steps

Implemented files: animalsos/location/GeoPoint.kt and LocationProvider.kt,
animalsos/report/LocationSelection.kt and LocationPicker.kt,
animalsos/map/AnimalMap.kt; common/native tests, map_strings.xml and host wiring.
Executed: scripts/with-mobile-env.sh mobile/gradlew -p mobile
:composeApp:testAndroidHostTest :androidApp:assembleDebug.
Executed: :androidApp:assembleDebugAndroidTest.
Record native runner commands/results in docs/test-evidence/p0-map.md.
Failure injection: Android boolean extra simulate_map_failure; iOS argument
-AnimalSOSMapFailure. These belong to the development spike.

## Validation and Acceptance

Test finite/range boundaries, lat/lon ordering, decimal comma and invalid text,
explicit confirmation and reset on edits/map selection; unavailable GPS is safe.
On the dedicated Android API36 emulator and iOS26.4 simulator: inspect the fixture/pin and gestures,
confirm valid coordinates without GPS, then verify failed-style fallback.
No publication or persistence is claimed before the corresponding tasks.
Real MapTiler tiles/attribution, native GPS permission handling, minimum OS versions
and physical devices remain explicitly unverified gates.

## Risks and Mitigations

Clearly label the synthetic style DEMO. Do not show raw native error reasons,
which could later contain URLs/client keys. Map errors must not clear selection.
Do not log coordinates; test fixtures are synthetic.
Map camera state is excluded from saved UI state; activity recreation resets
the form and viewport together. Persistent restoration belongs to ASOS-004.

## Idempotence and Recovery

Install only dev.animalsos.spike and its test runner. Do not clear global caches,
alter other simulators, or perform provider operations.
Process persistence is not promised until Room. Reverting this PR affects no server data.

## Interfaces and Dependencies

MapLibre Compose0.20.0 in commonMain, Android OpenGL runtime only.
Spatial K types stay inside the map adapter. iOS uses -lc++/-lz and the system
frameworks from MapLibre's official setup. Minimum versions remain API28/iOS16.
Android UI tests use AndroidX Compose1.12.1/runner1.7.0; iOS uses XCTest.
These native tests are distinct from common tests and provider proof.
MapLibre Compose declares BSD-3-Clause; retain required notices before distribution.
The native renderer adds package weight (current debug APK: 66.6 MiB, all bundled
ABIs; not a store download size). The fixture makes no provider requests. A native
adapter remains the alternative if shared-map compatibility later fails.

## Artifacts and Notes

Evidence: docs/test-evidence/p0-map.md.
Primary: https://maplibre.org/maplibre-compose/getting-started/
https://maplibre.org/maplibre-compose/interaction/
https://kotlinlang.org/docs/multiplatform/compose-test.html
https://developer.android.com/jetpack/androidx/releases/test
