# ASOS-012 — Regional coverage and reference contacts

Date: 2026-11-24. Base: 295d813. Verification uses synthetic inputs in
isolated Docker Compose projects, PostgreSQL 18.6/PostGIS 3.6.4 and Mailpit.

## Verification

- `make contract-check` validates 115 operations, 66 fixtures and 44 inline
  examples, including the separate public and staff projections.
- `make sqlc-check` confirms generated bindings match the migration and queries.
- Fresh migration, replay and atomic rollback passed on PostGIS. An independent
  upgrade check verifies the existing disabled DEMO region survives the schedule
  conversion from an empty object to an empty array.
- `make test-integration` runs existing mobile and staff sign-in probes and
  the regional suite. It uses real scoped staff sessions and database writes.
  The suite checks region creation and disablement, CSRF, fresh MFA, current
  grants, audit, retries, meter thresholds, polygon boundaries and holes,
  swapped coordinates, missing and duplicate input, privacy projection, and
  directory filtering, re-verification and removal.
- The regional suite also injects a synthetic provider that reaches its
  deadline and verifies independent coverage and the shared account request
  limit. The API container keeps its geocoder disabled.
- `make admin-check` passes TypeScript, Vite and four UI tests with simulated
  HTTP. `make lint`, `make test-backend`, the secret scan and the dependency scan passed. Real API behavior is
  covered by the Docker integration suite.

## Operating limits

The app remains in read-only mode until the SOS publication task. Region
enablement indicates eligibility only. The public directory may surface an
expired entry with an explicit status, and excludes removed and DEMO entries.
Staff attest to an approved source and supply dates. The service has no
external verification provider. No real pilot regions, reference contacts
or provider credentials were configured.
