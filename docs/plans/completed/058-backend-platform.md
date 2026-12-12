# ASOS-061 — Configuration, Unit of Work and HTTP infrastructure

Status: Completed

## Purpose / Big Picture

Give each process one typed source of settings, share HTTP problem serialization and let commands express transaction outcomes independently of the PostgreSQL driver.

## Non-Goals / Out of Scope

Preserve product behavior, access policy, wire contracts, database schema and
mobile clients. No hosted jobs, external keys or delivery to real providers.

## Progress

- [x] 2026-12-12 — Check the starting revision, constraints and verification scope.
- [x] 2026-12-12 — Wire configuration, problems and transaction boundaries into existing production paths.
- [x] 2026-12-12 — Validate the result and record evidence.

## Surprises & Discoveries

API wiring reads credentials and policy versions while registering routes. Seven error writers repeat the same envelope. Failed proofs can intentionally write state.

The non-root media test process hit `permission denied` on the generated
provider mock after regeneration. The media tooling image now makes its
source copy readable without changing host permissions or runtime images.
The request ID helper also imported a PostgreSQL type for string formatting.
It now formats the same random UUID without a driver dependency.

## Decision Log

2026-12-12 — Load settings per process role. Keep provider construction in app. Use an explicit committed denial and a single transaction owner for nested work.

## Outcomes & Retrospective

Checked a clean base at `43a65dc` plus the ASOS-061 changes in local
Docker projects with explicit temporary subnets. Backend lint, Go tests,
race tests and OpenAPI validation passed (119 operations, 69 fixtures and
46 inline examples). The mobile and staff service wrappers now delegate to
the shared transaction runner. Existing capability-specific transaction
bodies remain in place until their owning modules migrate.

The integration suite passed in stages (45 distinct top-level tests). After the test-image fix, reran
the media and deletion phases on fresh projects. Ran the new
`TestUnitOfWorkIntegration` separately against the same PostGIS service.
With a one-connection pool, either failure left both writes absent, and
an explicit denial and success each preserved both writes. The unit tests
also cover commit failure, cancellation, panic, ignored nested errors and
attempts to reuse a finished transaction.

All eight phases of `scripts/pilot-failures.sh` passed. The synthetic
`scripts/restore-drill.sh` run rejected a wrong digest and serving during
recovery. It restored the database, replayed the journal, checked deletion
and reached API readiness with a 12 s recovery point and 27 s recovery
time. These observations are specific to the disposable local environment.

## Context and Orientation

Depends on ASOS-060. See [architecture](../../standards/architecture.md)
and [testing](../../standards/testing.md). Start with backend/internal/app, platform, identity and admin.

## Architecture

Only infrastructure owns the concrete transaction. Use cases see scoped ports. HTTP helpers receive a sanitized code and retry duration. Settings contain plain values.

## Plan of Work

Consolidate environment parsing and pool creation. Introduce the Unit of Work and exercise mobile and staff authentication. Route the common error envelope through one helper. Keep per-route authorization and cache controls intact.

## Concrete Steps

From the repository root, use Docker for backend tools and run
`make backend-lint test-backend test-backend-race` and `scripts/ci-integration.sh`.

## Validation and Acceptance

Test begin, commit, rollback, cancellation, panic, nested work, committed denials, request IDs, retry headers, environment separation and existing local flows.

## Risks and Mitigations

Keep disabled providers independent of their credentials. Keep journal recovery isolated. Return commit errors ahead of business denials. Never expose an internal error in the response.

## Idempotence and Recovery

Repeat checks in disposable containers. Revert this change as a unit. No data conversion is required.

## Interfaces and Dependencies

Keep the existing Go module, PostgreSQL/PostGIS and the local Docker toolchain.

## Artifacts and Notes

Use synthetic data only. Keep generated evidence and local credentials out of version control.
