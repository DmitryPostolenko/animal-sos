# ExecPlan 079: Make geocoding a quota-consuming command

Status: Completed

## Purpose / Big Picture

Make it impossible to invoke an exported geo application search or reverse
lookup without its regional checks and shared account quota. Preserve the
ASOS-012/ASOS-064 behavior, specification §7.4 and private draft boundary.
This plan number is unrelated to the paused ASOS-079 pilot.

## Non-Goals / Out of Scope

No SQL, migration, route, DTO, authorization, region policy, cache, client,
provider configuration, deployment or pilot changes. No external access.

## Progress

- [x] (2026-12-14) Traced the existing call order, coverage cost and operation
  inventory. Started from clean main `be926a2` after the geometry change.
- [x] (2026-12-14) Pinned HTTP and application behavior on the original queries.
- [x] (2026-12-14) Moved geocoding and private validation into the command package.
- [x] (2026-12-14) Verified the native backend, vet and local document targets.
- [x] (2026-12-14) Verified local contracts, PostGIS integration and reviews.

## Surprises & Discoveries

The old `query.Locations` enforces quota, but the exported `query.Suggestions`
also exposes unmetered provider calls. Search checks only valid candidates
from the first ten; later results must not backfill omissions.

## Decision Log

- 2026-12-14: Treat a geocoding request as a command because it consumes
  durable capacity even if the provider fails. Do not hold a database
  transaction across the external call.
- 2026-12-14: Keep fresh per-candidate reads. A single statement would
  change which concurrent region edits can be observed between results.
  The local coverage sample below does not justify changing that behavior.

## Outcomes & Retrospective

On the working tree based on `be926a2`, the original application queries
and HTTP handlers passed the characterization tests. Moving the tests to
the command package first produced the expected `undefined: Geocoding`.
After implementation, focused geo, app inventory and architecture tests
passed. On the resulting working tree the full native Go 1.27.3
darwin/arm64 backend passed `GOPROXY=off go test -count=1 ./...` and
`GOPROXY=off go vet ./...`. Local Markdown targets and staged whitespace
checks passed. Native runs do not enable the Docker integration fixtures.
On code commit `9e268fb30997217ab2d75053ca4e9d970c5571b6`,
`make pr-check` passed, including 44 admin tests, 119 OpenAPI operations
and generated SQLC parity. `make test-integration` passed 46 synthetic
checks and 11 live local OpenAPI responses; only the isolated Docker
subnets were set explicitly. `make shell-check secret-check` passed.
No real provider, production change or physical pilot was used.

## Context and Orientation

In `backend/internal/modules/geo`, `application/query/location.go` checks
inputs and reserves quota. `application/query/geocode.go` calls the provider
and filters suggestions using `domain/geocode.go`. The module assembles the
operations; HTTP authenticates the account before parsing private requests.

## Architecture

Place both operations, their consuming ports and private validators under
`application/command`. Leave point validation, live coverage, radius policy
and PostgreSQL adapters in place. Pass only metered lookup operations to HTTP.

## Plan of Work

Characterize request, failure and output behavior; test port order and limits
without providers. Update assembly, HTTP bindings, the operation inventory,
ADR 0013 and the architecture standard. Remove the old entry points.

## Concrete Steps

Add tests under `backend/internal/modules/geo` and its application package.
Move the operations to the planned `application/command/geocoding.go`.
Retain strict point decoding and the four-second request budget. Apply the
1.5-second child deadline only to the provider; recheck results using the
original request context and requested region.

## Validation and Acceptance

Use Go 1.27.3 with `GOPROXY=off` in `backend`: focused geo tests, then
`go test -count=1 ./...` and `go vet ./...`. From the root use
`git diff --check`, `make pr-check` and `make test-integration`. Check
strict inputs, active coverage, provider absence, quota rejection and
sharing, timeout, redaction, no-store, null and empty results, bounds,
order, duplicates, late edits, and all-or-nothing coverage errors.

## Risks and Mitigations

No request or result logging. Check region bounds or the confirmed point
before checking provider availability and taking one slot. Use the same
live regional policy for each valid result, even repeated points. Keep the
independent manual validation path and directory error mappings intact.

## Idempotence and Recovery

No automatic retries or refunds. Each permitted call spends one shared
slot. Revert the isolated change without a schema or data conversion.

## Interfaces and Dependencies

Keep the current provider contract, PostgreSQL quota, active account check
and PostGIS `ST_Covers` with `FOR SHARE`. Add no dependency or provider.

## Artifacts and Notes

A local baseline measured the coverage stage alone through pgxpool, SQLC
and disposable PostGIS, using a single serial client, synthetic hits, hole
misses, boundary points and exterior misses. After 20 warmups per shape,
250 samples per shape gave p50/p95 of 0.200/0.401 ms for one result and
1.515/2.628 ms for ten. These are group times, not per-point times. They
exclude provider, auth and quota work and do not measure load or production
latency. See [the operation map](../../backend-operation-map.md#geo) and
[regional integration tests](../../../backend/internal/integration/regions_test.go).
