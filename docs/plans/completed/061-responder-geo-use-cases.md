# ASOS-064 — Responders, regions and public configuration

Status: Completed

## Purpose / Big Picture

Move volunteer enrollment, verification decisions, coverage, directory queries and public service availability into independent operations. Preserve ordinary access, specialist approval, revocation and regional privacy.

## Non-Goals / Out of Scope

Preserve product behavior, access policy, wire contracts, database schema and
mobile clients. No hosted jobs, external keys or delivery to real providers.

## Progress

- [x] 2026-12-12 — Check the starting revision, constraints and verification scope.
- [x] 2026-12-12 — Separate the three capabilities and bind staff decisions to typed responder operations in the existing audit transaction.
- [x] 2026-12-12 — Validate the result and record evidence.

## Surprises & Discoveries

The staff handler owns the review write, profile status and notification. Two geo callers use transaction-specific helpers. Profile input and public responses use driver values, and public configuration reads generated queries directly.

The focused regional test initially ran with writes enabled. Its public settings assertion requires the read-only phase of the integration script. The follow-up run used that phase.

## Decision Log

2026-12-12 — Keep staff authorization, replay and audit with the staff channel. Let responders own the decision and invoke case revocation through its contract. Use the same coverage operations for publication and moderation. Leave directory administration for the staff migration.

## Outcomes & Retrospective

The [operation map](../../backend-operation-map.md#responders) covers ten HTTP routes and five bound operations. Docker unit tests, lint, architecture checks, race detection and OpenAPI validation passed. All 45 top-level checks in the local Compose suite passed without skips. Separate PostGIS reruns exercised a point that rounds outside its region and rollback when the notice insert fails. The same approval key then succeeded and replayed exactly once. The regional suite passed with its required read-only startup settings. No external geocoding provider or device was used.

## Context and Orientation

Depends on ASOS-063. See [architecture](../../standards/architecture.md)
and [testing](../../standards/testing.md). Migrate backend/internal/geo, publicconfig and responders into backend/internal/modules. Update staff review coordination, API composition, public settings and the operation map.

## Architecture

Use pure transition rules, typed read models, scope-bound cursors and transaction-bound repositories. Geo owns coverage tests and the list of enabled regions. Staff supplies the locked, authorized responder and identity, then records its receipt and audit in the same transaction.

## Plan of Work

Extract the coverage and directory queries and public settings, then enrollment, application, preferences and verification. Exercise the operations with fakes and real PostGIS. Check that only public fields leave the directory, and confirm appointment and handoff behavior.

## Concrete Steps

From the repository root, use Docker for backend tools and run
`make backend-lint test-backend test-backend-race contract-check` and `scripts/ci-integration.sh`.

## Validation and Acceptance

Exercise each route without PostgreSQL. Check the API against PostGIS and synthetic users. Include invalid areas, disabled regions, filtering, key reuse, role and proposal checks, ordinary and specialist profiles, approval and suspension.

## Risks and Mitigations

Keep the publication coverage lock until commit. Retain the current capability, scope and geography checks, digest formats and grant revocation. Never grant a role from profile input or disclose unverified contact data.

## Idempotence and Recovery

Repeat checks in disposable containers. Revert this change as a unit. No data conversion is required.

## Interfaces and Dependencies

Keep the existing Go module, PostgreSQL/PostGIS and the local Docker toolchain.

## Artifacts and Notes

Use synthetic data only. Keep generated evidence and local credentials out of version control.
