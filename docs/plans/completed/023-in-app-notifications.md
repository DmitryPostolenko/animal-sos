# ASOS-022 — Outbox processing and in-app notifications

Status: Completed. Depends on ASOS-019, ASOS-011 and the current participant
message and block rules.

## Purpose / Big Picture

Run the persistent outbox and show delivered in-app entries to the current
account. Lease recovery and recipient deduplication must work across worker
restarts.

## Non-Goals / Out of Scope

Provider push, device registration, escalation clocks and the operator
management screens have their own milestones.

## Progress

- [x] 2026-11-25: Confirmed the outbox producers and inbox wire contract.
- [x] 2026-11-25: Implemented leasing, recovery, delivery and bounded retries.
- [x] 2026-11-25: Implemented scoped inbox reads and read acknowledgements.
- [x] 2026-11-25: Connected inbox UI and verified Docker and both platforms.

## Surprises & Discoveries

The existing outbox only records case events. Dispatch jobs need the generation
that was current when the job was written.

## Decision Log

- 2026-11-25: The worker commits the inbox effects and job completion together.
  Lease tokens fence stale workers and a unique event, recipient and channel
  constraint deduplicates deliveries.
- 2026-11-25: Keep inbox metadata safe and reauthorize links on each list read.

## Outcomes & Retrospective

Docker integration, legacy migration proof and both mobile checks passed.

## Context and Orientation

The current API and worker use PostgreSQL/PostGIS. See specification §6,
AC-15/17 and OpenAPI /notifications and /notifications/{id}/read.

## Architecture

Lease due jobs in short PostgreSQL transactions using SKIP LOCKED. Process
delivery under the current case and assignment rules. Recover expired leases,
use exponential backoff with jitter, and retain exhausted jobs for operator
review. Store in-app entries independently of push.

## Plan of Work

1. Add notification storage, dispatch generation and lease fencing.
2. Connect the worker to stored events and current recipient eligibility.
3. Serve safe inbox pages, stable read acknowledgement and mobile navigation.
4. Check delivery, crashes and stale work with a disposable database.

## Concrete Steps

Use migration 0013, SQLC and the existing Docker toolchain. Keep the generic
suite's synthetic outbox fixtures deterministic and run delivery checks in
a dedicated test phase. Run local Android and iOS checks.

## Validation and Acceptance

- Worker tests cover lease contention, expiry, crash recovery, duplicate
  effects, capped attempts and stale dispatch.
- Docker integration checks recipient-scoped inboxes, safe DTOs, pagination,
  read retries, and current assignment and block policy.
- Run `make lint test-backend sqlc-check contract-check test-integration`
  and source checks. Run `make mobile-check` and `make ios-check`.

## Risks and Mitigations

A worker can process a job more than once, so in-app inserts are idempotent.
The current case generation fences dispatch. Grant checks prevent delayed chat
from reaching a replacement. Keep private content out of stored inbox entries.

## Idempotence and Recovery

The lease token protects completion and retry transitions. Expired leases
return to processing within the attempt budget. Committed notification read
timestamps keep the first successful value. Application rollback preserves
outbox and inbox data.

## Interfaces and Dependencies

`GET /notifications` and `POST /notifications/{id}/read`. Use local
PostgreSQL/PostGIS and synthetic accounts. External keys are unnecessary.

## Artifacts and Notes

[Verification report](../../test-evidence/asos-022-in-app-notifications.md).
