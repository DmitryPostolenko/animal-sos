# ExecPlan 129: Give Moderation direct layers and explicit PostgreSQL wiring

Status: Completed

## Purpose / Big Picture

Remove Moderation's nested internal through a complete capability migration.
The existing application work unit remains replaceable. Keep the report
and appeal routes, staff scope and audit, sanctions and notice projection.

## Non-Goals / Out of Scope

No policy, schema, query, transaction, cache, API or deployment changes.
Do not migrate Staff, Delivery or target owners. No pilot or real delivery.

## Progress

- [x] 2026-12-16: Locate Moderation's stores, callers, and projection pins on main.
- [x] 2026-12-16: Move all layers and enforce the adapter and seal boundaries.
- [x] 2026-12-16: Run the driver-free and PostgreSQL parity checks.

## Surprises & Discoveries

The report receipt has JSON tags in application. Move the wire representation
to HTTP without changing its fields. A sealed delivered marker is used by a
single Delivery statement; changing its registration must not change its SQL.

## Decision Log

- 2026-12-16: Reuse Reports' existing transaction and repository ports and
  Staff's typed Review contract. Bind concrete work in wiring/postgres, not
  the module's root or transport. Keep the seal limited to trusted binding.

## Outcomes & Retrospective

Moderation now has direct layers and a driver-free root. Staff uses the
same Review contract on its own transaction. Delivery executes the same
notice projection. Seven legacy module internals remain out of scope.

## Context and Orientation

Baseline 435b139 (PR #152), ADRs 0013 and 0014, and the moderation projection
boundary. Staff owns access and audit; Moderation owns reports, notice intent
and decisions; Delivery owns its inbox and polling.

## Architecture

Direct application, domain, transport/http, and infrastructure/postgres beside
contract. Only the explicit wiring may bind pgx transactions or the pool.
Staff receives the same Review bound to its transaction. The worker receives
the same marker and uses the original PostgreSQL statement.

## Plan of Work

Observe the existing HTTP and projection behavior. Move the complete
capability and update the import allowlist, path-based registration, source
inventory and links. Verify a driver-free route assembly and negative edges.

## Concrete Steps

Run the app, architecture and Moderation package tests. Run report and appeal,
sanction, projection and media target tests against isolated Compose. Compare
the moved adapter, query and projection sources. Run make pr-check on the
exact committed candidate.

## Validation and Acceptance

The report and appeal receipt shape and replay are stable. Staff late audit
failure still rolls back related effects. The projection preserves concurrent
batch selection, recipient snapshot, and single-statement rollback. Reject
misplaced packages, foreign imports and attempts to widen access to the seal.

## Risks and Mitigations

Pin the same executable declarations and SQL. Keep blessed imports narrow
and verify the affected entry points with clean PostGIS fixtures.

## Idempotence and Recovery

No database or stored digest changes. Revert package layout without
invalidating issued receipts or duplicating delivery.

## Interfaces and Dependencies

Keep the existing Reports, Repository and Review dependency boundaries and
the typed delivered update. No added library or runtime configuration.

## Artifacts and Notes

On macOS arm64 with Go 1.27.3, the app, architecture, Moderation and
Delivery adapter tests passed normally and with the race detector. The
report and appeal HTTP routes were assembled over an in-memory repository
using the existing work unit. The Moderation root's 327 dependency
packages include no database driver, generated queries or database platform
packages. The direct cross-capability import inventory still has 121 edges.

Negative real-file witnesses in a separate snapshot were rejected: a nested
internal package, a pool in the module root, a seal import in the root, and
a concrete Moderation adapter import in Staff. The projection registration
function and SQL hashes stayed the same.

Both the baseline and the runtime candidate passed the same six isolated
Compose suites on PostGIS (49 tests and subtests each, none skipped):
TestReportModerationIntegration, TestModerationActionsIntegration,
TestReportMediaTargetIntegration, TestModerationMediaIntegration,
TestModerationProjectionIntegration and TestNotificationWorkerCompose.
These covered grant rechecks, replay, appeal and late audit rollback,
sanction fences, recipient snapshots, selection of unlocked batches,
and the actual worker's notice marker. The database, contracts, Delivery
projection SQL and chosen executor remained unchanged. No real external
recipient, provider or release environment was used. Committed checks and
PR review are separate merge gates.
