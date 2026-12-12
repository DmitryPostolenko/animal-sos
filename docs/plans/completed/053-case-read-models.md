# ASOS-056 — Case queries and audience projections

Status: Completed

## Purpose / Big Picture

Keep scoped staff SQL and mobile case projections separate from request parsing. Preserve role-specific read access and replay filtering.

## Non-Goals / Out of Scope

Keep the existing API, schema, access policy, release gates, clients and
deployment unchanged. No external keys, hosted jobs or real delivery.

## Progress

- [x] 2026-12-12 — Trace current callers, invariants and coverage on main.
- [x] 2026-12-12 — Move the responsibility and remove the old path.
- [x] 2026-12-12 — Verify the changed behavior in isolated containers.

## Surprises & Discoveries

The lock already checked the staff region. History and candidates now also apply that scope in SQL. The event cursor still binds the case, account and current roles.

## Decision Log

2026-12-12 — Follow [ADR 0004](../../adr/0004-case-module-boundaries.md)
one boundary at a time, keeping transaction ownership explicit.

## Outcomes & Retrospective

Staff case queries now use the transaction and current region scope. Mobile reads use separate projections for each audience. See [ADR 0004](../../adr/0004-case-module-boundaries.md).
Local Docker with PostGIS and Mailpit. Passed make backend-lint and make test-backend, the ten case-publication-test integration suites and 7 additional integration tests. The staff history test denied an out-of-region request and advanced from creation to assignment. The other suites exercised permissions, private replay, notifications, operator handoff, moderation and deletion. The OpenAPI contract check passed for 119 operations, 69 fixtures and 46 examples.  No external delivery, hosted CI or device testing.

## Context and Orientation

Depends on ASOS-055. See specification §11.2 and ADR 0003.
The affected sources under backend/ include internal/admin/case_views.go, internal/admin/assignment_candidates.go and internal/cases/read.go.

## Architecture

Bind staff queries to the transaction and the current region scope. Keep authentication and audit in admin. Keep separate allowlisted mobile projections for public, eligible, current participant and former assignee views.

## Plan of Work

Preserve the externally observable behavior with existing PostGIS fixtures.
Move the selected responsibility, add focused tests and document the boundary.

## Concrete Steps

From the repository root run make backend-lint and make test-backend.
Use the reports-enabled Docker Compose environment from scripts/ci-integration.sh
with admin and api healthy, Mailpit, push off and worker delivery disabled.
Run case-publication-test and the relevant additional selectors below.

## Validation and Acceptance

A past assignment does not grant current access. Verify regional staff reads, cursor binding, private filtering on replay and the closing summary.

## Risks and Mitigations

Preserve the actor, current scope, lock order, If-Match and idempotency semantics.
Keep changes to assignments, cases, events and outbox atomic. Exercise denied
access and replay. No private data goes into evidence.

## Idempotence and Recovery

Use disposable Compose projects. Revert the code change as one unit.
No persisted values, receipts or migrations require conversion.

## Interfaces and Dependencies

internal/admin/case_views.go, internal/admin/assignment_candidates.go and internal/cases/read.go. Existing Go toolchain, Gin, pgx and sqlc. No new dependencies.

## Artifacts and Notes

Base 175e2a0. Clean feature checkout before the change.

Docker Compose on Linux arm64 with a disposable database, reports enabled and synthetic fixtures. Top-level integration tests passed in this order.

- TestCaseAssignmentPolicyIntegration
- TestCaseAssignmentIntegration
- TestCaseCreationIntegration
- TestCaseFollowUpIntegration
- TestCaseLifecycleIntegration
- TestCaseMessagesIntegration
- TestCaseViewsIntegration
- TestBlockPairIntegration
- TestResponderVerificationIntegration
- TestVolunteerOnboardingIntegration
- TestNotificationIntegration
- TestOperatorResponseIntegration
- TestModerationActionsIntegration
- TestReportModerationIntegration
- TestDeletionAuthIntegration
- TestDeletionReadProjections
- TestStaffDeletionIntegration
