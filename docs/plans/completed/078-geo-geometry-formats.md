# ExecPlan 078: Isolate geo geometry formats

Status: Completed

## Purpose / Big Picture

Keep WGS84 coordinates and region shape checks usable without decoding an HTTP
body or producing a database string. Preserve the ASOS-012 regional contract,
ASOS-064 module ownership, FR-REPORT-01 and the AC-22 public-point boundary.

## Non-Goals / Out of Scope

No route, schema, SQL, grant, provider, quota, batch, client or deployment
changes. Do not restructure geocoding or introduce a region aggregate.

## Progress

- [x] (2026-12-14) Traced consumers on clean base `9971eb1`, including nested
  staff and volunteer bodies, case projections and replay digests.
- [x] (2026-12-14) Pinned strict point input and response/digest bytes.
- [x] (2026-12-14) Isolated HTTP parsing and storage formats; retained coverage limits.
- [x] (2026-12-14) Verified native Go, public contracts, and local PostGIS.

## Surprises & Discoveries

The same point is embedded in case locations, volunteer command hashes and
staff directory hashes. Its flat field names and order are durable. Case
locations already have a separate strict parser for source and confirmation.

## Decision Log

- 2026-12-14: Keep passive `lat`/`lon` tags for byte compatibility. Remove
  active parsing from the shared value. Retain geo's bounds and ring rules.
- 2026-12-14: Give the repeated 1,000–50,000 m eligibility bound a single
  geo domain rule without changing per-region database checks.

## Outcomes & Retrospective

The original handlers passed the characterization tests. Removing only the
shared parser made all three responder inputs and both staff operations
accept malformed points. The two geo endpoints returned 200/503 instead of
400. The new transport decoder restored the original outcomes. With the
new typed ports and adapter in place, native tests on the working tree
based on `9971eb1` passed (darwin/arm64, Go 1.27.3). A final simplification
of the staff DTO passed focused HTTP tests and `go vet ./...`.

Committed code `5ad905e7265c67abbeafcd44bf109e6a1ed2f552` passed native
`go test -count=1 ./...`, `make pr-check` (including 44 admin tests, 119
OpenAPI operations and SQLC parity), `make shell-check secret-check` and the
disposable `make test-integration` suite (46 passing checks; 11 live OpenAPI
responses). The harness assigned only private subnets explicitly. A separate
native differential probe against the baseline agreed on 56,616 synthetic
point inputs and 564 polygon shape/encoded-byte comparisons. No real provider,
production changes or physical pilot work.

## Context and Orientation

At `9971eb1`, `backend/internal/modules/geo/contract/geometry.go` handled
HTTP parsing and GeoJSON. The geo region command passed encoded strings to
the staff PostgreSQL adapter. Staff owns the transaction, authorization,
replay and audit. Public and staff region readers both unpack GeoJSON.

## Architecture

Keep geo values and pure validation available via the canonical contract.
HTTP transports decode strict point input via a shared HTTP helper. Pass a
typed polygon through the application boundary. PostgreSQL owns conversion,
longitude-first coordinates and the exact pre-write topology check.

## Plan of Work

First pin point ingress, flat outputs and rejection behavior. Add shape,
coverage and adapter tests; move the formats without changing SQL or handlers'
access order. Update ADR 0013 and the routed architecture standard.

## Concrete Steps

Use `backend/internal/platform/http/point.go` for strict point inputs and
`backend/internal/modules/geo/infrastructure/postgres/geometry.go` for GeoJSON.
Use the codec in both readers and the staff adapter. Reuse staff's transaction
for every SQL call. Run focused tests, then the suites below.

## Validation and Acceptance

In `backend`, use Go 1.27.3 with `GOPROXY=off` for focused tests and
`go test -count=1 ./...`. Check duplicate, missing, null, wrong-case, extra
and out-of-range coordinates, accepted limits, holes, open rings, oversized
polygons, dateline edges, longitude order, topology and omitted patches.
Check unchanged wire keys, digest order and public/private projections.
Run `git diff --check`, `make pr-check` (includes contract checks) and
`make test-integration` from root. Only the disposable local stack proves
PostGIS, replay and audit behavior.

## Risks and Mitigations

Ordinary JSON decoding folds names, ignores extras and accepts partial
coordinates. Keep strict parsing at each affected ingress and test it before
removing the shared method. Preserve omitted and explicit empty boundaries
as distinct inputs. Do not expose private points in failures.

## Idempotence and Recovery

Preserve request normalization and canonical command serialization. No new
transaction or persistent format. Revert the isolated change to roll back;
there is no migration.

## Interfaces and Dependencies

No external dependencies or access. The shared decoder uses Go 1.27.3's
standard `encoding/json/v2` only on a two-number DTO; it matches case and
rejects duplicate and unknown names. Pointer fields reject absent/null
values without rejecting zero. HTTP helpers cannot import capabilities.
Staff uses the existing geo contract; changes to storage ports stay internal
to geo. No concurrent state or client-side authority is introduced.

## Artifacts and Notes

See [ADR 0013](../../adr/0013-module-first-query-ports.md), [the architecture
standard](../../standards/architecture.md) and [regional integration
coverage](../../../backend/internal/integration/regions_test.go). Use synthetic
data only.
