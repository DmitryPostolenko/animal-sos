# ASOS-017 — Responder verification

Date: 2026-11-24. Base: b3d45d5. Verification used synthetic users, cases and
regions in disposable Docker Compose with PostgreSQL, PostGIS and Mailpit.

## Backend and staff console

- `make test-backend contract-check lint sqlc-check admin-check` passed.
  OpenAPI validated 115 operations, 66 wire fixtures and 44 inline examples.
  The admin typecheck, production build and six React tests passed.
- `make test-integration` passed the migration, mobile and staff session,
  region, case and responder checks, including the final validation with
  shared region policy and suspension and rejection scenarios.
- Mobile can submit a pending application and replace a proposed area.
  Policy rejects a disabled or uncovered region, a radius outside its limit
  and client attempts to modify staff-controlled fields. The account role
  reflects current approval independently of availability.
- A scoped moderator can disclose contact through fresh MFA and CSRF, and
  each disclosure writes an audit event with a controlled reason. The queue
  and detail omit the contact. Cross-region and self-review attempts fail.
  Concurrent repeats create one review of the selected proposal. Replacing
  the proposal invalidates its old ID. Replays recheck step-up, scope and session.
- Matching uses approved geometry and current capability. The Docker tests
  distinguish exact radius matching from displayed public distance, confirm
  wildlife requirements and exclude blocked pairs, self reports and disabled
  regions. Pausing stops eligibility and preserves verification. Suspension
  removes the responder role and returns listed case detail to its public
  projection. A rejected applicant can submit a new proposal.

## Mobile

- `scripts/with-mobile-env.sh mobile/gradlew -p mobile --offline :composeApp:testAndroidHostTest :androidApp:checkAndroidRuntimeLocks :androidApp:assembleDebug :androidApp:lintDebug`
  passed with 61 tests. Android lint reported the existing target API, backup
  rules and app icon warnings.
- `ANIMAL_SOS_IOS_SIMULATOR=<simulator UDID> make ios-check` passed the debug
  simulator build and 65 tests on iOS 27.2.
- Shared tests verify own-session binding, current status, in-session retry of
  the same command and rejection of extra private fields in eligible cases.

## Operating limits

An organization name is self-declared. Staff approval controls the effective
service area and verified categories. The app accepts a manually entered fixed
center and radius. Provider keys were unnecessary for the development checks.
Assignment and release behavior begins in ASOS-018. The active assignment
scope is empty at this milestone. Native UI interaction and notification
delivery have separate verification.
