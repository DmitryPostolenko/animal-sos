# ASOS-014 — Case views and updates

Date: 2026-11-24. Base: 72166f6. Verification uses synthetic inputs in isolated
Docker Compose with PostgreSQL/PostGIS and Mailpit.

## Verification

- `make contract-check` validates 115 operations, 66 wire fixtures and 44
  inline examples. `make sqlc-check` confirms the generated queries match the
  migration and SQL.
- `make test-backend` checks request validation, encrypted cursor integrity
  and the existing case creation behavior. `make lint`, `make shell-check`,
  `make secret-check` and `make dependency-check` pass.
- `make test-integration` verifies migration coverage, replay and rollback.
  The mobile and staff sign-in, region, read-only and publication suites pass.
- The case view suite verifies closed public field allowlists, owner grants,
  non-owner and disabled-region access, the 90-day terminal read boundary,
  muted staff-only events, and private cursor binding. The reporter can save
  and clear an optional phone. Public reads omit it and consent for a missing
  assignment returns a conflict.
- Box and radius probes confirm the exact point never drives public spatial
  results or distance ordering. The suite verifies stable pagination ties,
  the regional radius cap, a viewport that is too large, and the 500/501 point
  boundary even with a single-item page.
- Competing patches with the same version commit one edit, one safe event and
  one dispatch job. The other request gets VERSION_CONFLICT. Replaying the
  original command returns the current allowed case. Logout stops replay.
  Injecting an outbox error rolls back the edit, version, event and retry record.

The first combined run hit the sign-in IP limit before reaching a case edit.
The final CI script increases the IP budget only for the disposable case
phase, where multiple suites sign in from a reused Compose address. The
default budget is used for the authentication checks.

## Operating limits

Maps can cluster the safe points in the pilot client. Public bbox area is
limited to 10,000 square kilometers. Public radius input is capped at 50 km
and further constrained by the enabled region's configured radius. Closed
cases are readable by their reporters for up to 90 days. This verifies the
read boundary. Data cleanup and legal approval have separate milestones.

Assignment grants and assignment-scoped consent require the later assignment
schema. The accepted list is currently empty. Mobile wire-up and dispatch
execution have separate milestones.

## Android viewport search

Nearby starts with the unfiltered public feed. After the map settles, searching
the visible area sends its bounds to the public cases endpoint. Moving the
camera alone leaves the previous search active. The list and pins use the
current result set. Clearing the area restores the unfiltered feed.

The isolated Docker run of
[TestCaseViewsIntegration](../../backend/internal/integration/case_views_test.go)
passed with PostgreSQL/PostGIS. Bounding-box and radius queries matched a
synthetic case at its public point and excluded a query around its exact
point. The same run checked the regional radius limit, stable pagination,
and the 500/501 visible-point boundary.

The full Android host test task passed (140 tests, zero skipped). It includes
controller regressions for replacing an in-flight area search, retrying
pagination with the same bounds, refreshing after a session change, handling
the server's zoom-in response, and keeping a selected area separate from the
unfiltered offline preview. The HTTP client test checks the coordinate order
and encoded cursor on the anonymous request.

On an API 36 emulator, the closed-pilot release used the bundled MapLibre
style and a local HTTPS route to the Docker API. The ordinary Nearby screen
initially displayed both synthetic cases. Centering the map on the dog and
choosing **Search this area** left just the dog. A tap on its rendered pin
opened its public detail. After clearing, the same steps in the cat's area
showed and opened only the cat. The cat filter survived switching to My cases
and back. The final clear restored both cases.

The local observer counted six anonymous successful list requests in that
run. The sets returned in order were both, dog, both, cat, cat and both. The
two bounding boxes matched the expected public points in PostGIS. Case
versions, assignments and events were unchanged after browsing.

To repeat, use the [local Android TLS rehearsal](asos-044-android-pilot-photos.md#rehearsal)
and publish two ordinary synthetic cases (dog and cat) far enough apart that
centering on one excludes the other. Run the following instrumentation method
with their IDs in the existing rehearsal environment:

```sh
adb -s "$ANDROID_SERIAL" shell am instrument -w \
  -e class 'dev.animalsos.spike.PilotCaseJourneyTest#searchesTwoNativeMapViewportsAndRestoresThePublicList' \
  -e pilotViewportSearch true -e pilotCaseA "$DOG_CASE_ID" -e pilotCaseB "$CAT_CASE_ID" \
  dev.animalsos.spike.test/androidx.test.runner.AndroidJUnitRunner
```

The run identified two issues. The Android pilot previously selected manual
mode for both screens, and the map's point-selection callback consumed pin
taps on Nearby. Nearby now enables the labeled offline style and passes taps
to the pin layer. On the same build, the report picker still offered manual coordinate entry and confirmation.
Hosted tiles, attribution and physical-device checks remain open.
