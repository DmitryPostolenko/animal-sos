# ASOS-068 — Final module and integration audit

Status: Completed

## Purpose / Big Picture

Verify every backend module against ADR 0006, including process entry points, transports, background jobs, administrative actions and independent tests.

## Non-Goals / Out of Scope

Preserve product behavior, access policy, wire contracts, database schema and
mobile clients. No hosted jobs, external keys or delivery to real providers.

## Progress

- [x] 2026-12-12 — Check the starting revision, constraints and verification scope.
- [x] 2026-12-12 — Close gaps in the platform and worker boundaries. Replace migration counts with permanent dependency and operation checks.
- [x] 2026-12-12 — Validate the result and record evidence.

## Surprises & Discoveries

The legacy module inventory is empty. Workload metrics still return a driver row, readiness shares a package with the pool factory, and the operation map does not fail on stale entries. The product contract includes six operations without registered routes.

The first expanded boundary check found transaction handling in the deletion composition root. Moving it into the adapter preserved serializable offline replay. An initial integration attempt ran out of Docker storage during restore. Removing unused, unshared application build layers freed space. The full rerun passed on the updated code.

## Decision Log

2026-12-12 — Keep the platform probes separate from PostgreSQL. Scan workload counters in their adapter. Validate registered routes and background work against real use cases and tests. Distinguish unimplemented contract operations from exercised routes.

## Outcomes & Retrospective

All seven local [ADR 0006 criteria](../../adr/0006-module-contracts.md#migration-and-acceptance) passed.

| Criterion | Observed result |
|---|---|
| 1. Handler isolation | All five commands delegate to process runners. The [transport dependency walk](../../../backend/internal/architecture/modules_test.go) includes HTTP helpers, health probes and worker transports. Local object routing moved out of the startup package. |
| 2. Inner layers | Eleven capabilities have reachable domain and application packages. The production source checks reject driver, framework and generated query dependencies there. Application tests also reject adapter imports. |
| 3. Repository results | No exported repository result in the inspected adapters exposes a driver row, command tag or generated query type. [Metrics](../../../backend/internal/app/workload/postgres/metrics_test.go) test scan order and partial failures. Typed lookup failures and empty results are covered by the module and integration suites. |
| 4. Operations | The configured router matched the [operation map](../../backend-operation-map.md) in four feature combinations. There are 113 product routes with media enabled, including 58 staff routes. All 149 exported application entry points taking a context first ran across 27 application packages without a database. The inventory also matched seven scheduled sweep bindings. |
| 5. Contracts and transactions | Integration verified nested work, rollback on outbox, audit and notice failures, replay after access loss, erasure and journal recovery. The [deletion adapter](../../../backend/internal/modules/deletion/internal/infrastructure/postgres/unit.go) owns transactions for mirroring, recovery and proof handling. |
| 6. Negative checks | Removed the temporary migration inventory. A disposable build rejected a missing route, absent test, renamed cleanup operation, omitted sweep binding, empty coverage, a pool in transport, Gin in a command and a row returned by workload metrics. Committed fixtures include driver aliases and code added to main. |
| 7. Local validation | Docker lint, unit tests, race detection, mock and sqlc regeneration checks, SQL validation, ShellCheck and hook tests passed. The full integration run passed 45 top-level tests with no top-level failures or skips. OpenAPI validation covered 119 operations, 69 fixtures and 46 inline examples. |

### Pilot and recovery evidence

The foreground load used 50 clients over 30 seconds with 10,000 cases,
1,000 open cases and 500 responder profiles. Observed p95 was 15.543 ms for
170 reads, 48.226 ms for 150 publications and 44.895 ms for 150 claims.
Twenty eligible contenders produced one stored active award and 19 conflicts.
The private grant was unavailable after release.

All eight failure phases passed, including SMTP, worker and database outages
and recovery. The encrypted restore drill rejected serving in recovery mode
and verified journal replay, cleanup and readiness. The synthetic snapshot
was 3 seconds old at outage and the restored API became ready after 13 seconds.

### Scope of the evidence

Local Compose overlays selected available private subnets and reused Go
build caches. The exercises used disposable data, Mailpit and local storage.
Execution coverage demonstrates that a function ran. It does not measure
all branches or prove product acceptance. The [six contract-only operations](../../backend-operation-map.md#contract-only-operations)
remain outside the implemented API. Hosted infrastructure, real delivery,
device and store acceptance remain separate.

## Context and Orientation

Depends on ASOS-067. See [architecture](../../standards/architecture.md)
and [testing](../../standards/testing.md). Update backend/internal/architecture, backend/internal/app, platform, scheduled retention, affected module adapters and tests, Docker verification and the operation map.

## Architecture

Keep the architecture test independent of the database. Compare Go source, registered paths and the operation map, then exercise mapped operations in Docker. Enforce current production boundaries without per-capability migration budgets.

## Plan of Work

Audit cross-module contracts, exposed database results, health dependencies and scheduled work. Add negative examples. Run unit, integration, race, load and recovery checks and record any limitations.

## Concrete Steps

From the repository root, use Docker for backend tools and run
`make backend-lint test-backend test-backend-race mocks-check sqlc-check contract-check`, `scripts/ci-integration.sh`, `scripts/pilot-load.sh foreground`, `scripts/pilot-failures.sh` and `scripts/restore-drill.sh`.

## Validation and Acceptance

All seven [acceptance criteria](../../adr/0006-module-contracts.md#migration-and-acceptance) have reproducible evidence. The route inventory must reject a missing operation. Verify one winner under contention, revocation, cleanup and restoration.

## Risks and Mitigations

Fail on missing input instead of skipping a check. Exercise negative dependencies and stale operation rows. Keep load and recovery scenarios isolated and leave unrelated Docker data intact.

## Idempotence and Recovery

Repeat checks in disposable containers. Revert this change as a unit. No data conversion is required.

## Interfaces and Dependencies

Keep the existing Go module, PostgreSQL/PostGIS and the local Docker toolchain.

## Artifacts and Notes

Use synthetic data only. Keep generated evidence and local credentials out of version control.
