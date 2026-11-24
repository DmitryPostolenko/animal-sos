# ASOS-018 — Atomic case assignment

Date: 2026-11-24. Base: b96ee11. Docker Compose used disposable PostgreSQL,
PostGIS and Mailpit with synthetic cases and accounts.

## Backend

- `make test-backend lint sqlc-check contract-check` passed. The contract
  validator checked 115 operations, 66 fixtures and 44 inline examples.
- `make test-integration` passed migrations and the existing authentication,
  region, case and responder suites, plus both assignment suites.
- Twenty authenticated eligible responders competed for one case. One received
  the participant projection. Nineteen received `CASE_ALREADY_ASSIGNED` with
  an error envelope. PostgreSQL recorded one active assignment.
- A claim waiting on the responder profile lock saw the committed suspension
  and failed before writing data. The tests also cover stale versions, pending
  verification, self-claim, bilateral blocks and paused eligibility.
- Claim and release roll back when an outbox insert fails. A successful
  release reopens the case and advances both version and dispatch generation.
  Replay requires the current session and preserves a single transition.
- Active assignment reads continue while the responder is paused. A release
  revokes exact data, private history cursors and phone consent. Replaying an
  old claim after reassignment returns at most the permitted public view.
- A compatible reporter edit commits in the current scope. An incompatible
  move leaves the existing point and assignment intact. Current-assignment
  consent controls phone disclosure. A staff decision releases incompatible
  assignments together and preserves compatible ones. A failed outbox insert
  rolls back the decision and releases.

The first integration run exposed an invalid optional organization name in the
pending application fixture. The corrected fixture and complete suite passed.

## Mobile

- `scripts/with-mobile-env.sh mobile/gradlew -p mobile --offline :composeApp:testAndroidHostTest :androidApp:checkAndroidRuntimeLocks :androidApp:assembleDebug :androidApp:lintDebug`
  passed with 67 tests. Android lint retained the existing target API, backup
  rules and app icon warnings.

- `ANIMAL_SOS_IOS_SIMULATOR=<simulator UDID> make ios-check` passed the debug
  simulator build and 71 tests on iOS 27.2.
- Shared tests cover current-assignee validation, expected version and
  idempotency headers, refresh before retry and clearing private detail.

## Operating limits

The checks use synthetic development data without external provider keys.
Outbox records are verified in the database. Notification delivery, terminal
outcomes and staff assignment follow in later milestones. Native UI
interaction for this flow has separate verification.
