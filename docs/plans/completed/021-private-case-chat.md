# ASOS-020 — Private case chat

Status: Completed. Depends on ASOS-019.

## Purpose / Big Picture

Let the reporter and assigned responder exchange plain text about an SOS case.
Keep permitted reporter history available and make every staff read auditable.

## Non-Goals / Out of Scope

Push delivery, user block mutations, reports, attachments, and native provider
configuration belong to the respective delivery, moderation, and media tasks.

## Progress

- [x] 2026-11-25: Confirmed the case lifecycle and message wire contract.
- [x] 2026-11-25: Implemented the participant and audited staff endpoints.
- [x] 2026-11-25: Wired participant chat in the mobile case flows.
- [x] 2026-11-25: Verified permissions, retry, ordering, and client lifecycle locally.

## Surprises & Discoveries

The API contract already distinguishes backward history from forward polling
and includes the assignment ID in each send command.

## Decision Log

- 2026-11-25: Use the existing case transaction and outbox for message writes.
  Jobs reference the event and assignment so delivery can recheck grants.
- 2026-11-25: Keep received messages and unsent input in screen-owned memory.
  Retry is explicit and cannot cross assignment or account changes.

## Outcomes & Retrospective

Docker integration and the local Android and iOS checks passed. The
verification report records the simulated failures and remaining pilot checks.

## Context and Orientation

Read specification §3, §9, §13 and §14, ADRs 0002 and 0003, and the
OpenAPI participant and staff message operations. The relevant acceptance
criteria are AC-21 and AC-25.

## Architecture

Add the message schema and bounded keyset reads over `(sent_at, id)`.
Validate current mobile identity, assignment and pair blocks before reading
or replaying. A reporter can read permitted history during retention and send
only with an active matching assignment. Staff read through their separate
session, case scope, CSRF, operational reason and audit transaction.

## Plan of Work

1. Add message persistence, grant checks, paging, and send receipts.
2. Add scoped staff chat access with explicit reason and a paged console view.
3. Wire shared mobile history, five-second foreground polling, and manual send
   and retry to the reporter and assigned responder case screens.
4. Validate and record results, then move this plan to completed.

## Concrete Steps

Run `make sqlc-generate` for schema/query changes. Use the existing Compose
checks for migrations, Go, staff UI and OpenAPI, then run both mobile checks.

## Validation and Acceptance

- `make test-integration` exercises matching replay, changed input, received
  order, equal timestamps, grant loss, staff audit and atomic outbox rollback.
- `make test-backend lint sqlc-check contract-check admin-check` checks touched
  server, contract and console code in Docker.
- `make mobile-check` and `make ios-check` exercise participant chat state and
  transport on both platforms.
- `make secret-check` and `git diff --check` verify the source changes.

## Risks and Mitigations

Recheck case access with the current assignment before returning text. Bind
cursors to case, current access, actor and direction. Staff access records a
reason without copying chat into the audit. Keep text and unsent drafts out of
outbox data, notifications, diagnostic output, and disk.

## Idempotence and Recovery

Preserve the durable case/sender/client message ID. Validate a distinct HTTP
request key against its request digest. Return the original message after a
lost success only if the current send grant still permits that exact send.
Rollback server binaries with the additive schema and message history intact.

## Interfaces and Dependencies

`GET/POST /cases/{id}/messages` and
`POST /admin/cases/{id}/messages/access`. No external keys are needed for
this milestone.

## Artifacts and Notes

Migration: `backend/db/migrations/0011_case_messages.sql`.
[Verification report](../../test-evidence/asos-020-private-case-chat.md).
