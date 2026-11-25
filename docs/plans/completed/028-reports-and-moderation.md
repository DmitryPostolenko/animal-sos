# ASOS-027 — Reports and moderation

Status: Completed. Depends on ASOS-020, ASOS-021 and ASOS-026.

## Purpose / Big Picture

People can flag an accessible case, photo, message or user. In-scope staff can
review the report, decide an appeal and take a separate action on the target.
The existing case and its dispatch state survive a complaint and its review.

## Non-Goals / Out of Scope

Account deletion and its retention job are ASOS-028. Pilot contacts, signed
builds, hosted providers and production notifications are separate release gates.

## Progress

- [x] 2026-11-25: Reviewed moderation operations, current access and inbox contracts.
- [x] 2026-11-25: Implemented scoped submission, staff review, approved replies and appeals.
- [x] 2026-11-25: Implemented audited actions and transactional operator handoffs.
- [x] 2026-11-25: Connected mobile complaint forms, public operator lookup and staff actions.
- [x] 2026-11-25: Verified authority, replay, rollback and inbox delivery against PostGIS.

## Surprises & Discoveries

Complaint replies may refer to a user with no attached SOS case. An inbox
entry that describes a staff decision needs a case-independent event source.
An active assignment to a suspended user requires a real operator task.

## Decision Log

- 2026-11-25: Keep report and appeal decisions independent of target actions.
- 2026-11-25: Queue approved reply and warning keys in a dedicated PostgreSQL
  outbox. Use existing inbox pagination and avoid external messages.
- 2026-11-25: Move coordination to the regional operator if hiding a case or
  suspending a participant ends its current grant. Preserve the case record.
- 2026-11-25: A scoped moderator may suspend a non-staff account only when
  authoritative scope covers the relevant active coordination. Staff accounts
  require an administrator.

## Outcomes & Retrospective

Adjudication, moderation actions and private replies are implemented and
verified in the isolated server and client checks. The additional worker,
media and operator handoff regressions are recorded in the test evidence.

## Context and Orientation

See specification §8.5 and §15, ASOS-027 and the report, staff and notification
operations in OpenAPI. Reuse authenticated transaction, event, cursor and scope
primitives and the existing moderation enum values.

## Architecture

Mobile reports resolve targets under current access rules. Staff scope comes
from the report context or the related current domain record. Approved keys,
recipient IDs and source record IDs are the only outbox payload. Staff decisions,
audit, revocation, lifecycle change and handoff commit atomically as applicable.

## Plan of Work

1. Add report and appeal records, authenticated submission and the staff queue.
2. Add moderation decisions for cases, messages, photos and accounts.
3. Project report replies and account warnings through the existing inbox.
4. Connect the mobile and staff UI and check downgrade and retry behavior.

## Concrete Steps

Add migration 0018 for report intake, review and notice records. Layer the
content and account policy migration after it. Update migration replay,
database readiness, the OpenAPI notification contract and generated queries.

## Validation and Acceptance

Use synthetic accounts in disposable Docker PostGIS and Mailpit. Cover replay,
concealed out-of-scope access, audit, CSRF and fresh MFA, assigned and released
participants, message and media revocation, suspension and handoff, and safe
single-recipient inbox delivery. Verify Android/iOS common state and staff UI
with the existing local toolchains.

## Risks and Mitigations

Recheck privilege on replay and keep private details out of queue summaries,
inbox payloads and logs. Hide/remove should revoke future reads and delivery.
Current ordinary photo URLs may remain valid until their 60-second expiry.

## Idempotence and Recovery

Scope request keys to the caller and operation. Verify matching replays against
current permissions and prevent a new side effect. Pick notice work in bounded
transactions and use the inbox uniqueness constraint during retries.

## Interfaces and Dependencies

Versioned public and admin report operations, staff case/message/media/user
actions and the in-app inbox. No new service, SDK or external keys.

## Artifacts and Notes

Evidence: `docs/test-evidence/asos-027-moderation.md`.
