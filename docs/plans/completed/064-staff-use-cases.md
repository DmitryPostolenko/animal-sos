# ASOS-067 — Staff, moderation and deletion

Status: Completed

## Purpose / Big Picture

Isolate staff access, moderation and erasure in the modular monolith. Keep the public endpoints, recovery tools and workers compatible with existing installations.

## Non-Goals / Out of Scope

Preserve product behavior, access policy, wire contracts, database schema and
mobile clients. No hosted jobs, external keys or delivery to real providers.

## Progress

- [x] 2026-12-12 — Check the starting revision, constraints and verification scope.
- [x] 2026-12-12 — Migrate staff operations, reporting, moderation and deletion to typed application ports and remove the last legacy handlers.
- [x] 2026-12-12 — Validate the result and record evidence.

## Surprises & Discoveries

The staff receiver combines session keys, the pool, inter-module bindings and routing. Some denials must commit audit or attempt records. Deletion can run in the caller transaction, in the worker and during journal recovery.

The HTTP deletion handler already checked explicit confirmation. The use case also rejects missing confirmation, empty reasons and unknown targets. A failed journal write leaves the entry pending. The cleanup worker checks the deletion marker before each case and only acknowledges a job once object cleanup has finished.

## Decision Log

2026-12-12 — Keep staff authentication and audit on the same transaction as the requested operation. Bind capabilities through explicit contracts. Isolate journal storage and cryptography from proof, cleanup and recovery orchestration.

## Outcomes & Retrospective

Replaced the three legacy roots and their 116 driver row returns. All 262 SQL fragments from those adapters remain present. The migration inventory is empty. The [operation map](../../backend-operation-map.md) covers 58 staff routes, two report routes and four erasure routes, including the two challenges handled by identity. All 113 registered product routes have entries.

Docker unit tests, lint, race detection, mock regeneration and contract validation passed. The contract describes 119 operations, 69 fixtures and 46 inline examples. The integration suite passed all 45 top-level tests, including Mailpit, PostGIS, private media, staff audit and step-up, blocked reads, cleanup and restored snapshot replay. Local Compose overrides selected unused subnets and reusable Go build caches. No live provider or hosted checks ran.

ASOS-068 will remove the migration inventory, check the operation map automatically and include platform health and workload metrics in the boundary audit.

## Context and Orientation

Depends on ASOS-066. See [architecture](../../standards/architecture.md)
and [testing](../../standards/testing.md). Replace backend/internal/admin, moderation and deletion with modules under backend/internal/modules. Update composition, local verification scripts and the operation map.

## Architecture

Use narrow transaction-bound ports. Keep staff credentials, policy denials and decisions independent of drivers. Make key material, filesystem operations, row scanning and provider I/O adapter responsibilities.

## Plan of Work

Separate reporting and appeals, then deletion, cleanup and replay. Move staff authentication, scope, audit, directory management, moderation and operational workflows. Preserve lock order, command digests, proof consumption and replay behavior.

## Concrete Steps

From the repository root, use Docker for backend tools and run
`make backend-lint test-backend test-backend-race contract-check mocks-check` and `scripts/ci-integration.sh`.

## Validation and Acceptance

Exercise each operation through fake ports, then verify existing Docker integration tests including scoped access, step-up, replay, audit rollback, deletion jobs and recovery. Confirm that no legacy package remains.

## Risks and Mitigations

Do not commit partial updates on infrastructure failures. Preserve replay keys, signed grants, media access, retention and safe journal recovery. Keep sensitive values out of logs.

## Idempotence and Recovery

Repeat checks in disposable containers. Revert this change as a unit. No data conversion is required.

## Interfaces and Dependencies

Keep the existing Go module, PostgreSQL/PostGIS and the local Docker toolchain.

## Artifacts and Notes

Use synthetic data only. Keep generated evidence and local credentials out of version control.
