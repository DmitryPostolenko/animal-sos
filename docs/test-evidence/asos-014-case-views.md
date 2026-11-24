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
