# ASOS-066 — Notifications, outbox and background delivery

Status: Completed

## Purpose / Big Picture

Move device ownership, inbox reads, dispatch and background delivery into notifications. Remove direct query calls from process startup and retention scheduling.

## Non-Goals / Out of Scope

Preserve product behavior, access policy, wire contracts, database schema and
mobile clients. No hosted jobs, external keys or delivery to real providers.

## Progress

- [x] 2026-12-12 — Check the starting revision, constraints and verification scope.
- [x] 2026-12-12 — Extract the remaining notification endpoints and job execution paths. Remove the legacy cases and notifications packages.
- [x] 2026-12-12 — Validate the result and record evidence.

## Surprises & Discoveries

The remaining cases receiver only serves inbox and device operations. The job loop accepts generated records and mixes leasing, response evaluation and inbox writes. The process scheduler calls generated pruning statements directly.

## Decision Log

2026-12-12 — Bind inbox delivery and lease acknowledgement to the same transaction. Use an explicit provider outside that transaction and separate device encryption from optional delivery. Keep the operator signal in dispatch. Assign retention to the corresponding owner.

## Outcomes & Retrospective

All 45 top-level Docker integration tests passed with PostGIS, Mailpit, local storage and the worker. Unit tests, race detection, lint, generated mock verification and contract checks passed. Independent ports cover all five HTTP routes and six delivery operations including partial batch failure, expired events, lost leases and moderation delivery. No push was sent to a real device.

## Context and Orientation

Depends on ASOS-065. See [architecture](../../standards/architecture.md)
and [testing](../../standards/testing.md). Replace backend/internal/notifications and the remaining cases package with backend/internal/modules/notifications. Update the app scheduler, retention operations, Docker tests and operation map.

## Architecture

Use typed ports for accounts, devices, inbox reads, dispatch observations, moderation notices, push targets and job completion. Keep SQL mapping, token encryption and provider errors private to adapters.

## Plan of Work

Separate device and inbox routes from PostgreSQL, then migrate queue leases, dispatch, overdue cases and provider delivery. Check pruning, current grants, retries and cancellation before removing old packages.

## Concrete Steps

From the repository root, use Docker for backend tools and run
`make backend-lint test-backend test-backend-race contract-check mocks-check` and `scripts/ci-integration.sh`.

## Validation and Acceptance

Test each endpoint and job with in-memory ports. Run the Docker stack with synthetic targets and no real push delivery. Preserve threshold policy, retry fencing, provider error redaction and moderation inbox isolation.

## Risks and Mitigations

Never retain provider tokens in results or logs. Bind ciphertext to the correct installation and user. Discard work on a lost lease, avoid duplicate delivery on replay, preserve the operator deadline and handle one failed event independently of other cases.

## Idempotence and Recovery

Repeat checks in disposable containers. Revert this change as a unit. No data conversion is required.

## Interfaces and Dependencies

Keep the existing Go module, PostgreSQL/PostGIS and the local Docker toolchain.

## Artifacts and Notes

Use synthetic data only. Keep generated evidence and local credentials out of version control.
