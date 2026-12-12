# ASOS-053 — Case assignment boundaries

Status: Completed

## Purpose / Big Picture

Give responder claims and operator assignments one owner for awarding a case.
Retain distinct access checks, conflict precedence and audit. Exercise the new
module boundary with local Docker checks. Depends on ASOS-018/019 and ADR 0003.

## Non-Goals / Out of Scope

No change to routes, DTOs, permissions, schema, deployment, mobile clients,
providers or CI triggers. No framework migration or unrelated module rewrite.

## Progress

- [x] 2026-12-12 — Trace claim, staff replacement and release from HTTP to the outbox.
- [x] 2026-12-12 — Verify existing behavior and rollback against a disposable database.
- [x] 2026-12-12 — Isolate the decision, application command and transaction-bound SQL.
- [x] 2026-12-12 — Verify module boundaries, local tooling and end-to-end behavior.

## Surprises & Discoveries

Staff transactions can commit audited denials. Persistence errors must reach
the transaction owner unchanged so an interrupted replacement rolls back.
A nested-only lint glob missed files directly in each inner package. Probes
with forbidden imports demonstrated the gap and confirmed the revised match.
After splitting the HTTP files, vet flagged stale imports and a missing domain
import. The affected imports were corrected before repeating the suite.

## Decision Log

2026-12-12 — Split inside cases first. Keep pgx, sqlc and explicit construction.
Retain the outer transaction to include the existing idempotency and audit records.

## Outcomes & Retrospective

The original assignment, eligibility and lifecycle integration suites passed in Docker.
The new failure test passed against both original staff replacement paths after
updating the second fixture to supply its staff actor. After the change all 14 selected integration tests, unit and race
checks, module integrity, contract and import checks passed locally. Release
and other commands remain separate follow-up work.

## Context and Orientation

See specification §11.2, INV-08/09 and AC-07–10/21. The original mobile path in
backend/internal/cases/assignment.go and staff path in backend/internal/admin/case_actions.go
both wrote the same award. Only staff can request replacement.

## Architecture

Use domain rules, application commands and a PostgreSQL adapter inside
backend/internal/cases. Keep request validation, authentication, scope, lock
order and projection with the existing channel adapters. Keep eligibility under
lock and the unique active assignment constraint as the final arbiter.

## Plan of Work

Characterize rollback during replacement. Route both paths through one award.
Add an executable import check, document the decision and validate the API locally.

## Concrete Steps

Run `make backend-lint test-backend test-backend-race`. In a disposable Compose project
start admin and api as in scripts/ci-integration.sh with reports enabled and
delivery disabled. Run case-publication-test with the assignment and lifecycle
selectors first, then the case suite. Run git diff --check and make secret-check.

## Validation and Acceptance

The eligible winner is unique under 20 concurrent claims. A stale or denied
request preserves privacy. Retry reads current access. Staff replacement ends
the old assignment without an intermediate dispatch. Failure on the last
outbox write restores the previous assignment and permits retry with the same key.
State, event, notice and request record share one transaction.

## Risks and Mitigations

Keep actor and recipient distinct. Preserve conflict order, version limits and
the exact existing command digest. Reject transport and database imports in
the inner packages. Use only synthetic data and local services.

## Idempotence and Recovery

Reuse existing idempotency rows. Revert the code change to restore the two
write paths. Discard only the isolated test project after each run.

## Interfaces and Dependencies

Mobile POST claim and staff assign keep the same If-Match and idempotency
headers. No external keys or new application dependencies.

## Artifacts and Notes

Base 7e6dd6a, clean feature checkout before this plan. Local Docker only.
See [ADR 0004](../../adr/0004-case-module-boundaries.md) and
[verification results](../../test-evidence/asos-053-case-assignment.md).
The pinned golangci-lint 2.16.0 binary runs only in the lint stage. Its
depguard rules enforce the case domain and application import boundary.
