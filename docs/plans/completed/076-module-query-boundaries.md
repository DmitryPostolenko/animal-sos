# Module-first query boundaries

Status: Completed

## Purpose / Big Picture

Prove that geo directory reads and public configuration can use named,
consumer-owned dependencies without making their application or HTTP code
depend on PostgreSQL. Keep feature-first modules, with layers inside each.

## Non-Goals / Out of Scope

No public contract, schema, policy or production behavior changes. No real
cache or extra database, no scope expansion to assignment or the pilot.

## Progress

- [x] 2026-12-14: established offline Go, PostGIS lifecycle/assignment and
  eleven live response baselines on main.
- [x] 2026-12-14: flattened both modules and separated public HTTP DTOs.
- [x] 2026-12-14: proved mixed-layout ownership and API/PostGIS parity.

## Surprises & Discoveries

The architecture guard and operation map explicitly encode the nested
folder. Flattening without updating both would either fail the build or
accidentally weaken ownership.

## Decision Log

- 2026-12-14: preserve module-first organization and manually composed
  interchangeable read ports; add no production storage or caching.

## Outcomes & Retrospective

The exact code snapshot 908b7c36bcbbe65ed3fb424ff604a87f9a3d008a passed the
offline Go suite and the repository's local PR suite. Tests exercise the
real HTTP handlers with an injected source, exact public response shape and
cursor format, live coverage, safe errors, and both positive and negative
import graphs. Go lint returned zero issues, 119 OpenAPI operations and
generated SQLC matched, and 44 admin tests passed.

The isolated PostgreSQL/PostGIS suite passed 46 top-level scenarios
and validated eleven real OpenAPI responses. Only the disposable internal
network subnets differed from the stock integration harness; the Docker
default subnet pool was exhausted. ShellCheck and secret scanning passed.
No public schema, migration, transaction rules, mobile code, provider
configuration, hosted service, actual cache, or pilot was changed or used.

## Context and Orientation

See the [approved design](../../superpowers/specs/2026-12-14-backend-module-persistence-design.md)
for the template comparison. ADR 0006 remains authoritative for the tenets
of ownership and atomic writes; only the two approved modules change layout.

## Architecture

Move files to `modules/{geo,publicconfig}/{application,domain,infrastructure,transport}`
as appropriate. Only typed public contracts cross ownership, except explicit
composition entrypoints. PostgreSQL-specific constructors and transactions
live in infrastructure/composition. A geo public read receives the port its
consumer owns and can run with an in-memory test adapter. Keep sensitive
states and PostgreSQL-specific atomic behaviors untouched.

## Plan of Work

1. Write or preserve tests that pin HTTP output, nullable/empty fields and
   no-store, coverage freshness and sanitized failures. At the same HTTP
   entry point, demonstrate use of an injected geo read implementation
   without driver or DB.
2. Relocate the two modules while preserving public contracts. Split public
   configuration view from HTTP representation; use typed port injection for
   geo reads. Do not relocate or reinterpret actual spatial rules or SQL.
3. Revise architecture tests for the exact two modules, reject cross-module
   implementation imports and transitive driver reachability, and update
   operation-map coverage. Track legacy layouts explicitly and keep their
   existing checks.
4. Pass Go tests, the local PR gate, and synthetic PostGIS live regressions,
   then record exact evidence and omissions before review.

## Concrete Steps

From the isolated branch verify baseline main `4595760`, compare imports
and routes, and run `go test ./...` in backend, `make pr-check`,
`make secret-check`, and the isolated integration runner with synthetic
fixtures. Do not run real providers. Run `git diff --check` before review.

## Validation and Acceptance

The HTTP shape, status, headers, query pagination and current coverage
match the baseline. Geo query tests can substitute the reader without
pgx. Architecture negatives catch foreign implementation imports, forbidden
driver reachability and wrong layouts. PostgreSQL tests enforce real
read parity and no collateral transaction change.

## Risks and Mitigations

Direct layer packages lose the compiler's per-module nested internal fence.
Replace that protection with explicit import-graph checks. Avoid a blanket
legacy bypass, alternate storage claims or a default cache.

## Idempotence and Recovery

No migrations or state changes. Reverting the PR restores old wiring and
paths. Tests run in disposable isolated projects.

## Interfaces and Dependencies

Keep Go/Gin/PostgreSQL/PostGIS and existing external contracts. No new
dependency or runtime setting. Use current test-only in-memory readers.

## Artifacts and Notes

See [ADR 0013](../../adr/0013-module-first-query-ports.md) and the
[operation inventory](../../backend-operation-map.md).
