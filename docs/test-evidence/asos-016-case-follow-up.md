# ASOS-016 — Case follow-up

Date: 2026-11-24. Base: 063bc18. Checks use the feature branch and synthetic
data in disposable Docker Compose with PostgreSQL, PostGIS and Mailpit.

## Backend and contract

- `make test-backend contract-check lint sqlc-check` passed. The contract
  validator checked 115 operations, 66 wire fixtures and 44 inline examples.
- `make test-integration` passed, including fresh and replayed migrations,
  mobile and staff authentication, regional coverage, read-only publication,
  case creation, views and the new follow-up suite.
- The duplicate suite checks the 299 m and 301 m boundaries, public versus
  exact coordinates, observation age, pagination, filter-bound cursors and
  current public visibility. A separate submission creates an independent case.
- Following is unique under competing requests. Unfollow removes only the
  authenticated caller's relation and returns the same result for an absent
  relation and an inaccessible case.
- The observation suite checks private reporter history, safe read projections,
  idempotent receipts, conflict on changed input, and current session, region and
  case visibility on replay. An injected failure when writing the retry record
  rolls back the observation, private event and follow together.

The initial geography fixture call failed because PostGIS exposed two overloads.
The final fixture casts the distance and bearing to double precision. All
integration scenarios pass with that fixture.

## Mobile

- `scripts/with-mobile-env.sh mobile/gradlew -p mobile --offline :composeApp:testAndroidHostTest :androidApp:checkAndroidRuntimeLocks :androidApp:assembleDebug :androidApp:lintDebug`
  passed with 56 tests. Android lint reported the existing target API, backup
  rules and app icon warnings.
- `ANIMAL_SOS_IOS_SIMULATOR=<simulator UDID> make ios-check` passed the debug
  simulator build and 60 tests on an iOS 27.2 simulator.
- Shared tests cover approximate lookup input, candidate allowlists, account and
  draft changes, and retrying an uncertain observation with the same command.
  HTTP tests check the required status and safe response fields.

## Operating limits

The server compares the public point to the mobile client's approximate center.
A matching situation can fall outside the hint radius. Follow-up uses the
current signed-in account. Mobile holds the observation retry in memory during
the current session. Backend idempotency keys are valid for 24 hours.

Evidence covers real HTTP and database behavior and shared logic on both
platforms. Native UI interaction for this flow and delivery of follow
notifications have separate verification. The checks use local development
configuration without external provider keys.
