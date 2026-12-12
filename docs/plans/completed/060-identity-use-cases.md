# ASOS-063 — Identity and sessions

Status: Completed

## Purpose / Big Picture

Isolate session, profile and email proof rules from Gin, SQL and SMTP. Let callers reuse existing transactions through identity contracts.

## Non-Goals / Out of Scope

Preserve product behavior, access policy, wire contracts, database schema and
mobile clients. No hosted jobs, external keys or delivery to real providers.

## Progress

- [x] 2026-12-12 — Check the starting revision, constraints and verification scope.
- [x] 2026-12-12 — Move credential, email, session and account operations and switch all callers to the new contracts.
- [x] 2026-12-12 — Validate the result and record evidence.

## Surprises & Discoveries

Refresh previously dispatched an action after the handler had already loaded and locked the parent. The old service also held the pool, encryption keys and mail configuration. Staff and deletion consume proofs inside their own transactions.

## Decision Log

2026-12-12 — Give each caller a transaction-bound operation. Keep lock ordering and proof consumption in application code. Bind mail delivery after commit and return no credentials on a failed commit.

## Outcomes & Retrospective

The [operation map](../../backend-operation-map.md#identity) includes eight
HTTP routes, nine proof and access operations and one retention job. Verified
the names against route registration, production methods and tests. The old
identity service has no callers or inventory exception. All eight previous
tests moved with their implementations. Eleven application tests run without
PostgreSQL, including storage and commit failures, lock order, role suspension,
delivery after commit, rate windows, purpose isolation and replay.

Docker unit, race, lint and architecture tests passed. OpenAPI validated 119
operations, 69 fixtures and 46 examples. The complete integration script
passed 45 top-level tests with local network and Go build cache overrides.
After moving the denial decision into the application, the mobile and staff
sign-in suites and the one-connection transaction test passed again with
Mailpit and PostGIS. No live account or external provider was involved.

## Context and Orientation

Depends on ASOS-062. See [architecture](../../standards/architecture.md)
and [testing](../../standards/testing.md). Replace backend/internal/identity with backend/internal/modules/identity. Update app, legacy consumers and the operation map.

## Architecture

Define plain authentication results, denial reasons and proof inputs. Separate normalized inputs, cryptographic primitives, rate limits, transaction-bound stores and HTTP responses. Preserve account-before-family locking, purpose-specific proofs and the existing authenticated replay binding.

## Plan of Work

Introduce ports for time, codes, digests, tokens and persistence. Move sign-in, staff and deletion proofs, rotation, logout and policy operations. Replace direct service calls, migrate tests and remove the identity inventory entry.

## Concrete Steps

From the repository root, use Docker for backend tools and run
`make backend-lint test-backend test-backend-race contract-check` and `scripts/ci-integration.sh`.

## Validation and Acceptance

Run independent tests for rotation, key reuse, replay, denial and rollback, proof attempts, throttling, account status, logout, profile and acceptance. Verify the same paths against PostGIS and Mailpit, including staff and deletion.

## Risks and Mitigations

A denial may need to preserve an attempt or revoke an entire family. Commit these explicitly and roll back storage errors. Keep plaintext credentials out of logs, return only public errors and preserve delivery limits even on a lost SMTP response.

## Idempotence and Recovery

Repeat checks in disposable containers. Revert this change as a unit. No data conversion is required.

## Interfaces and Dependencies

Keep the existing Go module, PostgreSQL/PostGIS and the local Docker toolchain.

## Artifacts and Notes

Use synthetic data only. Keep generated evidence and local credentials out of version control.
