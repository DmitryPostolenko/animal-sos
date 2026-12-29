# ASOS-058 — Backend module and command boundaries

Status: Completed

## Purpose / Big Picture

Keep each process entry point small enough to show what starts. Give all eleven
backend capabilities a tested place for business decisions and workflows.
Preserve API behavior while changing transport, persistence and transaction
boundaries. Keep the load driver and staff readiness logic outside entry files.

## Non-Goals / Out of Scope

No change to product eligibility, API shape, migrations, native clients, provider
configuration or deployment. No new service, framework or external delivery.

## Progress

- [x] 2026-12-12 — Trace callers, lock order, invariants and coverage from ASOS-057.
- [x] 2026-12-12 — Separate all commands, move SQL, wire capability rules and add negative architecture tests.
- [x] 2026-12-12 — Split the staff readiness panel and load driver from their entry points.
- [x] 2026-12-12 — Preserve absent event actors for journal recovery. Verify replay twice.
- [x] 2026-12-12 — Verify the final assignment, deletion and load scenarios.

## Surprises & Discoveries

The first regional test received a validation error before step-up. Moving
timezone validation had dropped the embedded timezone database required by the
minimal API image. Restoring the explicit import fixed the test.

The restore test exposed a separate bug in assignment release. A case deletion
journal deliberately lacks the staff identity. Converting a nullable actor to
bytes and back turned an absent UUID into a present zero UUID and violated the
event foreign key. The locked release path now preserves validity. Keep the
[restore assertion](../../../backend/internal/modules/deletion/wiring/postgres/journal_replay_test.go)
and the [live staff assertion](../../../backend/internal/integration/deletion_staff_test.go)
together when changing this boundary.

## Decision Log

2026-12-12 — Extend [ADR 0004](../../adr/0004-case-module-boundaries.md)
through [ADR 0005](../../adr/0005-backend-module-boundaries.md). Put narrow
operations next to their consumers. Keep lock acquisition and commit explicit.
An application can depend on its domain without exposing it to the outer package.
The architecture check accepts this indirect use.

## Outcomes & Retrospective

Each production command delegates to one runner. The module map documents
which decisions moved and where to change them. Access checks still use the
current transaction. Outer coordinators still use pgx, sqlc and some row scans.
The database scenarios caught regressions that Go compilation and package tests
could not observe.

## Context and Orientation

Depends on ASOS-057. See specification §11.2, [the replay contract](../../adr/0003-idempotency-and-refresh.md)
and the [module guide](../../adr/0005-backend-module-boundaries.md).
The main locations are backend/cmd, backend/internal, backend/tests/load,
admin/src and infra/compose.dev.yaml.

## Architecture

Transport captures input, headers, credentials and cancellation. The coordinator
loads current state under lock. A private application operation uses domain
decisions and transaction-bound ports. The coordinator commits the write,
receipt, audit and related events together. Use generated queries or the private
PostgreSQL adapter for persistence. Keep the load tool separate from production.

## Plan of Work

1. Trace each entry point and keep composition in the process runner.
2. Split Gin handlers from transaction coordinators. Move SQL and separate rules
   for authorization, retries, replay, coverage, cleanup and delivery.
3. Exercise each decision independently and check the Go dependency graph.
4. Compare contracts and generated bindings. Exercise live Docker scenarios and
   correct regressions before accepting the change.

## Concrete Steps

From the repository root with Docker available, run the following in order.

~~~sh
make backend-lint test-backend test-backend-race contract-check sqlc-check
make admin-check
docker compose -f infra/compose.dev.yaml run --rm --no-deps admin-check npm run lint
make test-integration
make test-pilot-load
make secret-check
~~~

Run load measurements without concurrent builds. Use disposable networks and
volumes, Mailpit, local media storage and synthetic data. Leave push off.
The integration script temporarily enables the local workers for their tests.

## Validation and Acceptance

Require one delegate per production command. Reject forbidden imports, SQL
outside adapters and mixed HTTP/database code. Check credential parsing,
role and scope checks, replay, contention, revocation, queue retries and
media grants. Verify the staff readiness client rejects inconsistent responses.

## Risks and Mitigations

Preserve lock and authorization order. Verify replacement and terminal actions
separately from release. Check both a missing actor in snapshot recovery and a
present actor in an authenticated staff deletion. Keep private data out of logs.

## Idempotence and Recovery

Use isolated Compose projects with fresh databases. Revert the code as a unit
if needed, preserving the nullable actor fix. No data or schema conversion is
required. Repeat recovery from the same pre-deletion snapshot.

## Interfaces and Dependencies

Go, Gin, pgx, sqlc, PostGIS, Mailpit, libvips, React and the existing Docker
toolchain. No dependency changes.

## Artifacts and Notes

Base 5b74d07. The local Docker address pool was exhausted. Temporary Compose
overrides assigned unused subnets and reused a disposable Go build cache.
The integration commands and assertions were unchanged.

- Docker lint, Go tests, race detection and negative architecture examples
  passed. sqlc regeneration matched. OpenAPI validated 119 operations, 69
  fixtures and 46 inline examples.
- Across the integration run and focused retries, 44 distinct top-level tests
  passed. After restoring embedded time zones the regional suite passed.
  After the release fix the journal, staff and account deletion, deletion
  worker and full case suite passed on fresh databases. The preceding media,
  authentication, operator, moderation and notification checks passed.
- Staff web type checks, production build, 29 Vitest tests and Biome passed.
- Local foreground workload with 10,000 cases and 50 clients passed. Read,
  create and claim p95 were 401, 405 and 513 ms. One of 20 competing claims
  won, the other 19 conflicted, and private access ended on release.
- The local secret scan and changed Markdown links passed. No hosted checks,
  native device run, external provider delivery or release acceptance.
