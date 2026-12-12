# ASOS-057 — Backend routing and startup

Status: Completed

## Purpose / Big Picture

Give the API, worker and media worker explicit entry points. Keep mobile route registration independent of case publication.

## Non-Goals / Out of Scope

Keep the existing API, schema, access policy, release gates, clients and
deployment unchanged. No external keys, hosted jobs or real delivery.

## Progress

- [x] 2026-12-12 — Trace current callers, invariants and coverage on main.
- [x] 2026-12-12 — Move the responsibility and remove the old path.
- [x] 2026-12-12 — Verify the changed behavior in isolated containers.

## Surprises & Discoveries

The previous shutdown path cancelled background tasks without waiting for completion. A listener failure now also cancels and joins them. The first media run inherited disabled reports from the read-only rehearsal and stopped at the configuration assertion. Enabling reports in the media profile fixed the setup. The passing run used local storage and synthetic media.

## Decision Log

2026-12-12 — Follow [ADR 0004](../../adr/0004-case-module-boundaries.md)
one boundary at a time, keeping transaction ownership explicit.

## Outcomes & Retrospective

API and worker assembly moved into `internal/app`. Each process now waits for its background jobs before closing the pool. See [ADR 0004](../../adr/0004-case-module-boundaries.md).
Local Docker with PostGIS and Mailpit. Passed make backend-lint and make test-backend, the ten case-publication-test integration suites and 8 additional integration tests. The 26 case-related methods, paths and handlers matched the previous registration. With the worker stopped, liveness stayed at 200 and readiness returned 503. Both returned 200 before stopping it and after restart. Read-only publication left no records. A local photo reached ready. Both worker processes exited with code 0. Passed make test-backend-race and make contract-check in Docker. No external delivery, hosted CI or device testing.

## Context and Orientation

Depends on ASOS-056. See specification §11.2 and ADR 0003.
The affected sources under backend/ include internal/platform/server.go, internal/cases/create.go and cmd.

## Architecture

Place process wiring under internal/app. Keep HTTP, readiness, database startup and coordinated shutdown in internal/platform. Register case routes, messaging, inbox and devices explicitly.

## Plan of Work

Preserve the externally observable behavior with existing PostGIS fixtures.
Move the selected responsibility, add focused tests and document the boundary.

## Concrete Steps

Run make backend-lint, make test-backend, make test-backend-race and make contract-check in Docker.
Use the reports-enabled Docker Compose environment from scripts/ci-integration.sh
with admin and api healthy, Mailpit, push off and worker delivery disabled.
Run case-publication-test, then notification, device push, operator and
moderation tests. Enable worker delivery for TestNotificationWorkerCompose.
From the backend-test container probe /healthz and /readyz on port 8080 of
the API, repeat after stopping the worker and again after starting it.
Disable reports for TestCasePublicationReadOnly and discard the database.

On a fresh media profile set ANIMAL_SOS_REPORTS_ENABLED=true, use local
storage and the Compose upload endpoint, with delivery and push disabled.
Run TestMediaWorkerCompose with ASOS_MEDIA_WORKER=1 in media-test.
Stop the media worker. Inspect both worker exit codes after Compose stop.

## Validation and Acceptance

Check route parity, provider opt-outs and recovery mode. Verify worker shutdown, API liveness and readiness while the worker is down and after restart.

## Risks and Mitigations

Check that delivery opt-outs skip provider setup. Restrict journal recovery
to the worker command and prevent serving during recovery. Verify task
cancellation on SIGTERM and listener failure. Keep private data out of evidence.

## Idempotence and Recovery

Use disposable Compose projects. Revert the code change as one unit.
No persisted values, receipts or migrations require conversion.

## Interfaces and Dependencies

internal/platform/server.go, internal/cases/create.go and cmd. Existing Go toolchain, Gin, pgx and sqlc. No new dependencies.

## Artifacts and Notes

Base 8646878. Clean feature checkout before the change.

Docker Compose on Linux arm64 with disposable databases, separate publication modes and synthetic fixtures. Top-level integration tests passed in this order.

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
- TestDevicePushIntegration
- TestOperatorResponseIntegration
- TestModerationActionsIntegration
- TestReportModerationIntegration
- TestNotificationWorkerCompose
- TestCasePublicationReadOnly
- TestMediaWorkerCompose
