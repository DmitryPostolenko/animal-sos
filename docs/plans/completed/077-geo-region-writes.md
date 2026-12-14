# ExecPlan 077: Geo-owned service region changes

Status: Completed

## Purpose / Big Picture
Move region mutation decisions and geometry validation behind the geo module's transaction-bound command. Staff remains responsible for authorization, step-up, replay and audit.

## Non-Goals / Out of Scope
No schema, SQL behavior, API, geocoder, contacts, mobile, deployment or pilot changes. Do not add a rich aggregate unless it enforces a real rule.

## Progress
- [x] (2026-12-14) Confirmed scope and traced the existing staff transaction.
- [x] (2026-12-14) Introduced and tested the geo command on the caller transaction.
- [x] (2026-12-14) Passed native and local PostGIS checks and requested review.

## Surprises & Discoveries
A disabled region remains in the reference directory. Coverage and contact visibility intentionally differ.

## Decision Log
- 2026-12-14: Preserve the staff lock and replay order. Move the geometry check and create/update dispatch to geo. Keep PostGIS topology validation and all SQL unchanged.

## Outcomes & Retrospective
The implementation at `9c1ef00d604762334cd02421bae3f78a7b271a3a` passed
native `go test -count=1 ./...` (Go 1.27.3), `make pr-check` (44 admin
tests, OpenAPI validation for 119 operations and generated SQLC parity), and
`make shell-check secret-check`. The disposable Docker/PostGIS suite passed
46 top-level checks and eleven live OpenAPI responses. Its only harness
override assigned private subnets because the default Docker pool was exhausted.

The regional HTTP fixture rejects an exterior hole before creating a region.
It then submits valid geometry with the same key, verifies the replay and
audits, and checks that disabling coverage leaves the directory visible.
No SQL, schema, wire contract, provider settings or production data changed.

## Context and Orientation
`staff/internal/application/regions.go` currently owns the region mutation and calls `geo/contract.Directory` for raw storage operations. The PostGIS implementation is in `geo/infrastructure/postgres/staff/regions.go`.

## Architecture
Staff calls one semantic geo write via the existing transaction-bound contract. Geo's command consumes a private storage port. The explicit PostgreSQL assembly supplies a transaction-bound implementation and does not commit.

## Plan of Work
Add command behavior tests first. Replace the public storage-shaped write methods with one typed operation. Keep authorization, input/response contracts and audit/replay coordination untouched. Register the command in the operation map and verify the exact accepted slice.

## Concrete Steps
Write tests for malformed shape, invalid topology and valid create/update; implement under `geo/application/command`. Bind the same adapter to the command and to the retained read/lock/contact operations. Run the suites below.

## Validation and Acceptance
Use native `go test -count=1 ./...` in `backend`; use `make pr-check` and `make test-integration` from the root. In the existing regional Docker test, verify disabled coverage, stable region identity and polygon, continued contact visibility, replay authorization and audit. Preserve public contracts and make no real provider calls.

## Risks and Mitigations
Check write dispatch, invalid geometry error mapping and the caller's lock/replay ordering. Keep SQL parameters and nil patch field behavior equivalent.

## Idempotence and Recovery
Staff retains the existing request digest, replay check and audit write on the same transaction; geo opens no transaction and does not change replay behavior.

## Interfaces and Dependencies
No new dependency. Pass a typed geo command through the existing staff transaction callback. PostgreSQL and PostGIS remain the durable implementation.

## Artifacts and Notes
See [ADR 0013](../../adr/0013-module-first-query-ports.md) and the [regional integration suite](../../../backend/internal/integration/regions_test.go). Only synthetic local data is used.
