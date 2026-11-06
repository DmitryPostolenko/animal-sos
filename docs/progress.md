# Progress

Date: 2026-11-06.

## Current state

Private repository: https://github.com/DmitryPostolenko/animal-sos
ASOS-001/002: environment inventory and KMP foundation completed.
ASOS-003: offline map and manual location flow verified on Android and iOS.
MapTiler and native GPS permission checks remain open. An operational SOS service
has yet to be implemented.

## Completed

- Reviewed the specification and mapped ASOS-001–036 to acceptance criteria.
- Created the private repository, Android/iOS hosts and Gradle wrapper.
- Android API36 and iOS26.4 simulator builds and launches pass.
- The foundation also passes an unsigned iOS device build and EN/BG rendering checks.
- MapLibre renders a local demo style and pin; gestures update the viewport.
- Valid coordinates require explicit confirmation. Editing clears confirmation.
- Manual entry works with unavailable GPS and a failed map style.
- Seven common domain tests, four Android UI scenarios and three iOS UI scenarios pass.
- Android activity recreation resets both form and map camera.

## Next step

ASOS-004: persist the local draft with Room, restore it after process restart,
exclude it from cloud backup and verify cleanup.
P0 uses local adapters without external keys. The local map fixture does not
satisfy the MapTiler provider gate. Push and billing require separate evidence.

## Verification and limitations

[Foundation evidence](test-evidence/p0-foundation.md),
[map evidence](test-evidence/p0-map.md), [compatibility matrix](compatibility.md).

Physical devices, Android API28/iOS16 runtime, release signing and store/provider
acceptance are unverified. Backend, Room, native push/billing and CI are absent.
The visual reference assets/design/reference.jpg was not provided.
Product questions to resolve before claim are in §13 of the implementation plan.
They do not block P0.
