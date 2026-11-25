# ASOS-024 — Operator response and queues

Date 2026-11-25. The checks used disposable Docker Compose projects, PostGIS,
Mailpit and synthetic accounts and contacts. The branch starts at 95d50b1.

## Server and staff

- `make lint test-backend sqlc-check contract-check` passed for the initial
  candidate. The final timeline change was rechecked with backend lint, Go
  tests and OpenAPI validation.
- Eight focused PostGIS scenarios passed. They covered no candidates with an
  ineligible volunteer present, urgent and standard deadlines, a volunteer
  pausing before the deadline, a claim before the deadline, and an assigned
  case resuming activity. The reporter receives an in-app notice for a missed
  response or absent candidates.
- Staff tests covered filtering before pagination, staff-only timeline events,
  CSRF, fresh MFA, exact job identity, retry replay, audit and grant revocation.
  Push retries preserved the original expiry and refused a rotated binding,
  blocked pair or expired delivery. An expired lease appeared as retrying.
- The first combined integration run paired the newly added timeline
  assertion with an API container built before the timeline change. The
  focused run rebuilt the API and passed the complete operator suite.
- The next run reached the worker smoke after the new fixtures consumed the
  shared test verification budget. The expanded synthetic case phase now
  allows 200 attempts per IP. The default auth and regional checks run first.
- The final `make test-integration` passed end to end, including the
  active Compose worker smoke and the original migration and product suites.
- `make secret-check dependency-check` passed with no source leaks or
  high or critical dependency findings.

## Client checks

- `make admin-check` passed TypeScript, the production build and 10 UI tests.
  The added test verified the task-to-case navigation, reason, CSRF, fresh MFA,
  idempotency and visible requeue rejection.
- `make mobile-check` passed 104 Android host tests, runtime locks, the debug
  build and lint. `make ios-check` passed 108 shared tests and an unsigned
  iOS 27.2 simulator build.
- Client tests exercised region and response-state decoding, contact
  pagination, expiration, retry after network failure and a session change
  during lookup. Existing Docker regional contact tests verified the server's
  current and expired classifications.

## Operating limits

The worker defaults to 15 minutes for urgent reports and 60 minutes for other
reports. The settings in `.env.example` apply to the local worker. They control
internal signals. The existing lifecycle determines whether anyone accepted
the case. Local tests used synthetic contacts and in-app signals. Real contact
verification and pilot staffing remain open.
