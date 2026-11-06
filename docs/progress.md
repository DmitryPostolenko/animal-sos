# Progress

Date: 2026-11-06.

## Current state

Private repository: https://github.com/DmitryPostolenko/animal-sos
ASOS-001/002 completed and verified the environment inventory and KMP foundation.
One shared screen launches on Android and iOS. An operational SOS service has
yet to be implemented.

## Completed

- Reviewed the specification, broke down ASOS-001–036 and mapped them to ACs.
- Created the private GitHub repository and defined the development workflow.
- Completed the bootstrap, environment inventory, Android/iOS hosts and Gradle wrapper.
- Android API36 emulator and iOS26.4 simulator build/run passed.
- Unsigned iOS device build passed. EN/BG resource rendering was verified.
- Fixed native startup and architecture issues found during verification.

## Next step

ASOS-003 covers AnimalMap, manual point selection and map failure. ASOS-004
follows with the Room draft. Work proceeds without external keys as directed
by the owner. A local map fixture does not satisfy the MapTiler provider gate.
Push and billing require separate evidence.

## Verification and limitations

[Foundation evidence](test-evidence/p0-foundation.md), [compatibility matrix](compatibility.md).
Physical devices, Android API28/iOS16 runtime, release signing and store/provider
acceptance are unverified. Backend, map, Room, native push/billing and CI are absent.
The visual reference assets/design/reference.jpg was not provided.
Product questions to resolve before claim are in §13 of the implementation plan.
They do not block P0.

Completed plans:
- docs/plans/completed/001-project-foundation.md
- docs/plans/completed/002-p0-environment.md
- docs/plans/completed/003-kmp-foundation.md
