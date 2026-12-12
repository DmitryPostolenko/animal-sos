# ASOS-054 — Case release and revocation

Status: Completed

## Purpose / Big Picture

Keep responder release and operational revocation in the case module. Preserve private access checks and regional handoff.

## Non-Goals / Out of Scope

Keep the existing API, schema, access policy, release gates, clients and
deployment unchanged. No external keys, hosted jobs or real delivery.

## Progress

- [x] 2026-12-12 — Trace current callers, invariants and coverage on main.
- [x] 2026-12-12 — Move the responsibility and remove the old path.
- [x] 2026-12-12 — Verify the changed behavior in isolated containers.

## Surprises & Discoveries

Suspension can require operator handoff even for an unassigned case. Visibility moderation must finish its updates before queueing the handoff. A host file-sharing delay interrupted formatting. Formatting a snapshot inside the container succeeded and the final Go formatting check passed.

## Decision Log

2026-12-12 — Follow [ADR 0004](../../adr/0004-case-module-boundaries.md)
one boundary at a time, keeping transaction ownership explicit.

## Outcomes & Retrospective

Release decisions now belong to cases. One PostgreSQL adapter reopens the case and writes the release event, notices and dispatch. See [ADR 0004](../../adr/0004-case-module-boundaries.md).
Local Docker with PostGIS and Mailpit. Passed make backend-lint and make test-backend, the ten case-publication-test integration suites and 6 additional integration tests. Moderation, operator and deletion selectors passed. Outbox and operator queue failures rolled back the review and grants. Voluntary release with a system-like reason kept ordinary effects in the domain test.  No external delivery, hosted CI or device testing.

## Context and Orientation

Depends on ASOS-053. See specification §11.2 and ADR 0003.
The affected sources under backend/ include internal/cases/assignment.go, internal/cases/blocks.go, internal/admin and internal/deletion.

## Architecture

Use a pure release policy. Bind PostgreSQL writes to the caller's transaction. Separate free-form reasons from trusted causes. Moderation queues handoff only after visibility changes.

## Plan of Work

Preserve the externally observable behavior with existing PostGIS fixtures.
Move the selected responsibility, add focused tests and document the boundary.

## Concrete Steps

From the repository root run make backend-lint and make test-backend.
Use the reports-enabled Docker Compose environment from scripts/ci-integration.sh
with admin and api healthy, Mailpit, push off and worker delivery disabled.
Run case-publication-test and the relevant additional selectors below.

## Validation and Acceptance

The current assignee can release a hidden case. An outsider must not learn its state. Check dispatch, delivered receipts, concurrent blocks, eligibility rollback, staff suspension and deletion.

## Risks and Mitigations

Preserve the actor, current scope, lock order, If-Match and idempotency semantics.
Keep changes to assignments, cases, events and outbox atomic. Exercise denied
access and replay. No private data goes into evidence.

## Idempotence and Recovery

Use disposable Compose projects. Revert the code change as one unit.
No persisted values, receipts or migrations require conversion.

## Interfaces and Dependencies

internal/cases/assignment.go, internal/cases/blocks.go, internal/admin and internal/deletion. Existing Go toolchain, Gin, pgx and sqlc. No new dependencies.

## Artifacts and Notes

Base 22c4c46. Clean feature checkout before the change.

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
- TestModerationActionsIntegration
- TestReportModerationIntegration
- TestOperatorResponseIntegration
- TestDeletionAuthIntegration
- TestDeletionReadProjections
- TestStaffDeletionIntegration
