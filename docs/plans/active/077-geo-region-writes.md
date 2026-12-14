# ExecPlan 077: Geo-owned service region changes

Status: Active

## Purpose / Big Picture
Move region mutation decisions and geometry validation behind the geo module's transaction-bound command. Staff remains responsible for authorization, step-up, replay and audit.

## Non-Goals / Out of Scope
No schema, SQL behavior, API, geocoder, contacts, mobile, deployment or pilot changes. Do not add a rich aggregate unless it enforces a real rule.

## Progress
- [x] (2026-12-14) Confirmed scope and traced the existing staff transaction.
- [ ] Introduce and exercise the geo command; bind it into the caller transaction.
- [ ] Verify native and local PostGIS behavior, then submit for review.

## Surprises & Discoveries
A disabled region remains in the reference directory. Coverage and contact visibility intentionally differ.

## Decision Log
- 2026-12-14: Preserve the staff lock and replay order. Move the geometry check and create/update dispatch to geo. Keep PostGIS topology validation and all SQL unchanged.

## Outcomes & Retrospective
Pending implementation and verification.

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
See ADR 0013 and the regional integration suite. Only synthetic local data is used.
