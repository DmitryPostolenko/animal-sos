# ASOS-012 — Regions, geodata and reference contacts

Status: Completed. Date: 2026-11-24.

## Purpose / Big Picture

Validate confirmed locations with PostGIS, expose public service areas and
approved reference contacts, and let authorized staff maintain them. Follows
ASOS-010/011 and specification sections 1.4, 7 and 15.

## Non-Goals / Out of Scope

Case creation and the mobile publishing flow are ASOS-013/015. This task uses
local fixtures and the disabled geocoder. Pilot approval and provider activation
are separate release work.

## Progress

- [x] 2026-11-24: Confirmed current main and reviewed the existing contract.
- [x] 2026-11-24: Implemented migration, region policy and public API.
- [x] 2026-11-24: Implemented scoped staff API and admin controls.
- [x] 2026-11-24: Passed Docker verification. Hosted checks and review are recorded in the PR.

## Surprises & Discoveries

The foundation stores operator hours as an object while the API specifies an
array of intervals. The empty foundation default must be migrated.

## Decision Log

- 2026-11-24: Keep region identifiers and polygon storage. Use named JSON
  coordinates, longitude-first PostGIS points and inclusive polygon boundaries.
- 2026-11-24: Public contacts include expired verification with an explicit
  status. Removed and DEMO entries stay out of the directory.
- 2026-11-24: Retain read-only reporting mode until case publication exists.
  The geocoder adapter can time out independently of coverage validation.
- 2026-11-24: Use a nominal 500 m default public grid with regional overrides.
  Omit sensitive pins and grid points outside the enabled polygon. Radius
  eligibility uses meter distances and caps them by the regional policy.
- 2026-11-24: Keep canonical HTTPS directory links and require re-verification
  before changing details or extending expiry. Remove contact fields on deletion
  and keep the row's scope and ID for authorized retries.

## Outcomes & Retrospective

The API validates confirmed points and returns public service areas and reference
contacts. Staff manage regions and regional directory data with current grants.
Docker verified the upgrade, fresh migrations, real PostGIS queries and both
authentication flows. Validation details are in the evidence document.

## Context and Orientation

The local Compose stack includes PostgreSQL/PostGIS, Mailpit, API, worker and
admin. Staff already has MFA, scope checks, CSRF and a controlled audit log.

## Architecture

The geo module validates points and regional policy using PostGIS. The public
projection excludes internal configuration. Staff writes combine the resource
change, audit and replay record in one transaction with current grants.

## Plan of Work

Extend the existing contract and migration ledger, expose public readers and
validation, implement staff routes and screens, then verify end-to-end.

## Concrete Steps

Implement migration 0004, geo queries and routes, staff editing, and admin views
for schedules, expiration, confirmation and MFA. Add real PostGIS integration
coverage to the existing Docker CI entry point.

## Validation and Acceptance

Check named coordinate ordering, polygon boundaries and holes, meter radius,
unknown/disabled areas, unavailable geocoding and expiration. Test regional
scope, current grants, CSRF, step-up, replay, and DEMO/public separation.
Run the repository Docker validation commands and hosted PR checks.

## Risks and Mitigations

Keep exact point inputs and contact values out of logs and audit. Filter scoped
rows before pagination. Use bounded geometries and timeouts.

## Idempotence and Recovery

Mutations recheck authorization before replay. Use versioned migrations and
the existing Docker migration replay and rollback checks.

## Interfaces and Dependencies

Public config, regions, regional contacts and geo endpoints. Staff regional
and directory routes use the existing same-origin MFA session. No provider keys.

## Artifacts and Notes

Planned evidence: docs/test-evidence/asos-012-regional-coverage.md.
