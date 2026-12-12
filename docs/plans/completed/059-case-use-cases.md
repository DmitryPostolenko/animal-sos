# ASOS-062 — Cases module

Status: Completed

## Purpose / Big Picture

Make publication, updates, reads, assignment, lifecycle, follow-up and blocks independently testable. Keep mobile and staff writes on the same locked path and preserve public, eligible, participant and former assignee projections.

## Non-Goals / Out of Scope

Preserve product behavior, access policy, wire contracts, database schema and
mobile clients. No hosted jobs, external keys or delivery to real providers.

## Progress

- [x] 2026-12-12 — Check the starting revision, constraints and verification scope.
- [x] 2026-12-12 — Move the case operations into the module, bind collaborators through contracts and reduce the legacy inventory.
- [x] 2026-12-12 — Validate the result and record evidence.

## Surprises & Discoveries

The current handler owns the pool as well as HTTP methods. Staff and deletion call case operations with a live transaction. Inbox, chat and device routes still share helpers with cases.

The initial media worker test ran out of Docker space while building.
Use a compiler cache mount for the five binaries so intermediate layers
do not each store a full build cache. The complete retry passed.

## Decision Log

2026-12-12 — Use small command and query ports. Bind staff and deletion to the existing transaction until the calling modules migrate. Keep chat, inbox and devices available during the transition.

## Outcomes & Retrospective

The [operation map](../../backend-operation-map.md#cases) covers 19 HTTP
routes and four contract operations. Checked the rows against the registered
routes, methods and tests. All 22 pre-existing test names remain covered.
The application has 18 independent tests, including denial, replay, role
changes, page boundaries, radius caps and failed commits. The legacy cases
package now has six Gin files and eight database-facing files, down from
15 and 26. It continues to serve chat, inbox and devices.

Docker unit tests, race detection, lint and OpenAPI validation passed
(119 operations, 69 fixtures, 46 examples). In a disposable copy, depguard
rejected HTTP and nested SQL imports in the domain and pgx in application.
The full integration script passed 45 top-level tests with isolated network
and build-cache overrides. Rechecked views and lifecycle after narrowing
the result types. Staff rollback, replay, media, worker and recovery passed.

The 50-client foreground workload passed. Read, create and claim p95 were
64.275, 103.092 and 57.166 ms. One of twenty contenders won, 19 saw conflicts
and release removed private access. This is local evidence only.

## Context and Orientation

Depends on ASOS-061. See [architecture](../../standards/architecture.md)
and [testing](../../standards/testing.md). Start at backend/internal/cases, admin, deletion and app. Create backend/internal/modules/cases and the required cross-module contracts.

## Architecture

Maintain a driver-free application and pure domain. Validate requests in HTTP, verify the actor inside each transaction, coordinate replay and decisions through operation-specific ports, and translate storage outcomes in infrastructure. Staff retains MFA, region scope and audit. Use one write path for both channels.

## Plan of Work

Separate the typed read models and access checks first. Then migrate publication, patch, follow-up, assignments, blocks and lifecycle. Test real use cases with fake stores, move request decoding, wire the existing routes and check the final import graph.

## Concrete Steps

From the repository root, use Docker for backend tools and run
`make backend-lint test-backend test-backend-race contract-check`, `scripts/ci-integration.sh` and `scripts/pilot-load.sh foreground`.

## Validation and Acceptance

Exercise the same case operations without PostgreSQL and against PostGIS. Verify access and replay after revocation, twenty competing claims, public point filtering, staff decisions, blocking, completion and deletion.

## Risks and Mitigations

Preserve durable digest fields, encrypted cursor scope and default limits. Acquire locks in the current order, enforce versions and grants, and commit the receipt, event and outbox together. Fail closed on stale projections. Do not disclose private fields through replay.

## Idempotence and Recovery

Repeat checks in disposable containers. Revert this change as a unit. No data conversion is required.

## Interfaces and Dependencies

Keep the existing Go module, PostgreSQL/PostGIS and the local Docker toolchain.

## Artifacts and Notes

Use synthetic data only. Keep generated evidence and local credentials out of version control.
