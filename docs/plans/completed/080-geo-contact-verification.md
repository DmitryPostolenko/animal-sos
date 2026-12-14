# ExecPlan 080: Geo owns regional contact verification

Status: Completed

## Purpose / Big Picture
Let geo decide whether regional contact details and verification can change. Staff retains current access, locks, replay and audit. Preserve the regional contact behavior covered by ASOS-012 and the module rules in ASOS-064.

## Non-Goals / Out of Scope
No API, SQL, geographic policy, removal behavior, publication filter, provider, mobile, deployment or physical pilot changes.

## Progress
- [x] (2026-12-14) Traced the contact lifecycle and the staff transaction on main.
- [x] (2026-12-14) Pinned contact invariants and moved the write responsibility to geo.
- [x] (2026-12-14) Verified native Go, the local PostGIS suite and review evidence.

## Surprises & Discoveries
Expired contacts remain visible with an expired label. A DEMO contact never becomes public merely by changing its name. Explicit null contact fields differ from omission.

## Decision Log
- 2026-12-14: Use a geo-owned RegionalContact domain model with typed details and verification. Preserve the database clock sampled after synchronous validation and before the write.

## Outcomes & Retrospective
Code revision `d03d2ee29424a10603892647b2d1e066b7db6ab1` passed native Go
1.27.3 tests and vet, `make pr-check` (44 admin tests, 119 OpenAPI
operations and SQLC parity), `make shell-check secret-check`, and
`make test-integration` (46 synthetic checks and 11 live local OpenAPI
responses). Only isolated Docker subnets were assigned explicitly.

A real PostGIS fixture rejected a future verification and accepted a
corrected update with the same key. The existing audit count and expired,
demo, removal and replay assertions still pass. Staff contact SQL literal
comparison against the baseline was identical. No production, real
provider or physical pilot work was involved.

## Context and Orientation
Staff's application currently merges changes, validates verification and maps insert/update parameters. Its transaction owns authorization, scoped locking, idempotency and the audit. The geo PostgreSQL adapter owns the contact tables and clock.

## Architecture
Staff calls a typed geo save operation with the currently locked record (or its authorized region for creation). Geo applies a patch, evaluates its pure domain rules, checks verification against the bound database clock and persists through a narrow transaction-bound port. Staff handles errors and audits without starting a second transaction.

## Plan of Work
Pin verification, change detection, null/omission, and DEMO behavior first. Implement the domain and geo application; preserve scope, replay/locking and error handling. Run local tests and review one PR.

## Concrete Steps
Use native Go 1.27.3 without dependency downloads. Run the domain and geo/staff application tests, then the full local Docker suites. Compare unchanged SQL literals and staff request digest types.

## Validation and Acceptance
Run backend go test -count=1 ./..., go vet ./..., make pr-check, make test-integration and shell/secret checks. The real regional fixture verifies updated, expired, demo and removed contact behavior, permissions and audit. Reject changed details without newer verification and an explicit expiry; reject future verification and preserve existing status/errors.

## Risks and Mitigations
Preserve nullable detail fields, unchanged timestamps, case-insensitive DEMO names and the established current/expired projection. Keep unchanged visibility SQL and retain staff's replay ordering.

## Idempotence and Recovery
No digest or request normalization changes. Staff checks current scope and replay before geo changes the record. Revert the PR; no migration is needed.

## Interfaces and Dependencies
No external dependency. Reuse the authorized staff transaction, pgx adapter, and DB clock. Add a typed geo command and pure tests.

## Artifacts and Notes
See [ADR 0013](../../adr/0013-module-first-query-ports.md) and the [regional integration suite](../../../backend/internal/integration/regions_test.go). Synthetic fixtures only.
