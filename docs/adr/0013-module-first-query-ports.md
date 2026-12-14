# ADR 0013 — Module-first layers and driver-free query composition

Accepted 2026-12-14 for the initial geo and public configuration slice.
This changes folder placement for these modules only and retains the
ownership, access and transaction rules of [ADR 0006](0006-module-contracts.md)
and the stateless read of [ADR 0010](0010-simple-query-boundaries.md).

## Context

The module roots mixed portable assembly with concrete clients. A second
`internal` directory provided a useful compiler-enforced fence but added
nesting. The public configuration read also defined HTTP fields in the
application model. The product is and stays a modular monolith.

## Decision

Keep layers grouped by capability under `backend/internal/modules`. Use
direct layer directories for geo and public configuration. The architecture
checks enforce ownership for the direct layout and the named unconverted
owners. Other capabilities use the canonical contracts. Application and
transport cannot import foreign implementations or reach a driver.
Application defines the narrow read ports; only the explicit PostgreSQL
assembly adapts the existing data source and transaction bindings.
Transport owns serialization. Keep the configured PostgreSQL implementation;
do not add a runtime cache or weak fallback for current coverage.

### Service region writes

Staff invokes the typed geo command after authorization, step-up, locking and
replay. The geo application validates the boundary and applies the change
through a geo-owned storage port. PostgreSQL still validates topology. Both
modules use the same staff-owned transaction; staff records the audit there.
Public projections and the staff wire contract are unchanged.

### Geometry formats

Keep `Point` and `Polygon` as shared geo contract values. Passive coordinate
tags and field order preserve existing case, responder and staff command
digests. They are not an input validator. Geo, responder and staff HTTP
requests use the shared strict point input, followed by the geo bounds check.
Case locations retain their own flat parser for source and confirmation.

The region command checks ring shape and dispatches a typed change. Only the
PostgreSQL adapter encodes longitude-first GeoJSON, validates topology and
uses that same encoding in the write. An omitted polygon skips both encoding
and validation. Public and staff readers use the same database decoder.

### Geocoding quota and coverage

Search and reverse consume the same account quota, so both belong to the
geo command package, not a read-only query. HTTP gets the two metered
operations, not a separate provider lookup. A valid request needs enabled
bounds (search) or a covered point (reverse) and a configured provider
before reserving a slot. The reservation survives provider failure.

Never hold a transaction while waiting for the provider. Apply its shorter
deadline only to that call. Check each valid result against the requested
region with the original request context. Search examines at most the first
ten candidates, in order, including duplicates. A region edit can become
visible between checks. Do not reuse a bounds read or an earlier result
as proof of coverage. Manual point validation remains independent.

### Regional contact verification

The same caller-owned staff transaction binds geo contact changes. Staff
authorizes, locks, rechecks replay and records the audit. Geo's regional
contact owns valid details, newer verification on changes and sticky DEMO
status. The geo application checks verification against the database clock
before persistence. Removal, publication and current/expired SQL projections
are unchanged.

## Consequences

Tests can compose queries with plain in-memory dependencies, and production
still exercises PostgreSQL/PostGIS. This is not evidence for a different
database, cached authorization, or different transaction semantics.
Migrating additional owners requires updating the exact layout inventory
and rechecking the import graph. Do not add empty layers for symmetry.
