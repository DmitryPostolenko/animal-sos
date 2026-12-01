# ASOS-042 — Android pilot foreground location

Status: Completed

## Purpose / Big Picture

Cover the local Android path for AC-02. A reporter can ask Android for one
current position, review the proposed point and confirm it explicitly. Manual
coordinates remain usable when location is denied or unavailable.

## Non-Goals / Out of Scope

Map tiles, geocoding, iOS location permission, background tracking, configured
provider acceptance and physical-device sign-off are outside this plan.

## Progress

- [x] 2026-12-01: Located the existing location boundary and pilot manual form.
- [x] 2026-12-01: Wired the Android adapter and persisted coordinate provenance.
- [x] 2026-12-01: Verified manual and GPS paths, draft migration and the API payload.
- [x] 2026-12-01: Verified permission retry after cancellation and late callback handling.

## Surprises & Discoveries

The release currently omits the location action and the existing draft payload
always reports `manual`. Preserve the source and accuracy across Room reloads
so an interrupted publication keeps the same request body. Android lint flagged
Activity Result registration in the adapter with a Fragment requirement. The
host uses the existing runtime permission callback instead.

## Decision Log

- 2026-12-01: Use Android foreground permissions and one cancellable GNSS fix.
  Approximate-only permission leaves manual entry available. Existing drafts
  migrate with `manual` and no accuracy.

## Outcomes & Retrospective

The release emulator verified denial, precise grant and a disabled device
location setting. Android and iOS database tests preserved legacy drafts and
reopened GPS provenance. Android API 28 and signed physical-device acceptance
remain open.

## Context and Orientation

ASOS-003 and ASOS-015 provide coordinate confirmation and publication. ASOS-038
provides the release configuration with manual fallback. See INV-07,
FR-REPORT-01/02 and AC-02 in `docs/specification.md`.

## Architecture

The Android host implements the existing `LocationProvider` boundary. The
shared report screen manages a single request and uses the existing draft
confirmation path. The current API supports GPS source and accuracy.

## Plan of Work

1. Add the Android permission and cancellable one-fix adapter.
2. Connect the report screen and migrate draft location provenance.
3. Run focused Kotlin and Android release checks and record observed behavior.

## Concrete Steps

Use the existing Kotlin test targets and a dedicated Android emulator. Supply
synthetic pilot configuration and inject a synthetic location using the emulator
console. Test both responses to the Android permission dialog.

## Validation and Acceptance

- The permission prompt starts only on the location action.
- Denial and unavailable location preserve manual entry and confirmation.
- A fix populates an unconfirmed point. Editing it clears GPS provenance.
- GPS source and accuracy survive persistence and go only into the existing
  confirmed private publication projection.
- The draft migration preserves stored manual drafts.

## Risks and Mitigations

Cancel the request when the activity stops, the draft changes or the user
manually edits or confirms a point. Use a fixed timeout. The emulator's
synthetic coordinates are the only location records used for verification.

## Idempotence and Recovery

Persist provenance in the existing Room transaction with the coordinates.
Existing request identities and server access behavior remain authoritative.

## Interfaces and Dependencies

Android foreground location permission and AndroidX Core's location helper,
Room KMP and the existing case API. No new dependency or external service.

## Artifacts and Notes

See the [local evidence](../../test-evidence/asos-042-android-pilot-location.md).
