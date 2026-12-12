# ASOS-055 — Lifecycle transitions and staff actions

Status: Completed

## Purpose / Big Picture

Give cases one vocabulary and one write path for progress, closure, reopen and merge. Retain staff MFA and reporter-only review requests.

## Non-Goals / Out of Scope

Keep the existing API, schema, access policy, release gates, clients and
deployment unchanged. No external keys, hosted jobs or real delivery.

## Progress

- [x] 2026-12-12 — Trace current callers, invariants and coverage on main.
- [x] 2026-12-12 — Move the responsibility and remove the old path.
- [x] 2026-12-12 — Verify the changed behavior in isolated containers.

## Surprises & Discoveries

Progress read the same milestone twice on new mobile commands. Recording once under the case lock preserves mobile replay. Staff must check both expected versions before mutating a merge.

## Decision Log

2026-12-12 — Follow [ADR 0004](../../adr/0004-case-module-boundaries.md)
one boundary at a time, keeping transaction ownership explicit.

## Outcomes & Retrospective

The cases module owns lifecycle validation, milestone recording, terminal history and both writes of a merge. See [ADR 0004](../../adr/0004-case-module-boundaries.md).
Local Docker with PostGIS and Mailpit. Passed make backend-lint and make test-backend, the ten case-publication-test integration suites and 4 additional integration tests. The notification, operator and moderation selectors passed. Failed notice inserts rolled back completion and both halves of a staff merge. The field order and JSON tags of both command fingerprints match main.  No external delivery, hosted CI or device testing.

## Context and Orientation

Depends on ASOS-054. See specification §11.2 and ADR 0003.
The affected sources under backend/ include internal/cases/lifecycle.go, internal/cases/lifecycle_transition.go and internal/admin/case_actions.go.

## Architecture

Separate pure decisions and transaction-bound persistence. Preserve replay and version precedence in each channel. Keep audit and both halves of a merge in one transaction.

## Plan of Work

Preserve the externally observable behavior with existing PostGIS fixtures.
Move the selected responsibility, add focused tests and document the boundary.

## Concrete Steps

From the repository root run make backend-lint and make test-backend.
Use the reports-enabled Docker Compose environment from scripts/ci-integration.sh
with admin and api healthy, Mailpit, push off and worker delivery disabled.
Run case-publication-test and the relevant additional selectors below.

## Validation and Acceptance

Mobile progress retries can succeed after a version change. Staff writes check the version first. Check milestone visibility, concrete outcomes, cancellation requests, terminal access, scoped audits and rollback of both merge revisions.

## Risks and Mitigations

Preserve the actor, current scope, lock order, If-Match and idempotency semantics.
Keep changes to assignments, cases, events and outbox atomic. Exercise denied
access and replay. No private data goes into evidence.

## Idempotence and Recovery

Use disposable Compose projects. Revert the code change as one unit.
No persisted values, receipts or migrations require conversion.

## Interfaces and Dependencies

internal/cases/lifecycle.go, internal/cases/lifecycle_transition.go and internal/admin/case_actions.go. Existing Go toolchain, Gin, pgx and sqlc. No new dependencies.

## Artifacts and Notes

Base a1f8dc2. Clean feature checkout before the change.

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
