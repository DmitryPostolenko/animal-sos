# ASOS-027 reports and moderation

Verified on 2026-11-25 using synthetic accounts and disposable Docker projects.

## PostGIS and Mailpit

- The full `make test-integration` suite passed with the running inbox and
  media workers. A focused rerun verified the handoff after participant
  blocking as well as rollback, moderation and notification regressions.

- Fresh migration, replay and forced rollback passed for the reporting and
  moderation schema. The updated OpenAPI validates 116 operations, 67 wire
  fixtures and 44 inline examples. SQLC output matches the current queries.
- Complaint tests cover case, media, message and user visibility, authorized
  replay, a lost response, changed keys, foreign staff scope, CSRF, fresh MFA,
  competing decisions and a forced rollback on failure to enqueue the reply.
  Resolving a complaint leaves the existing case status and assignment intact.
  Reopening can produce a new final decision with a separate appeal slot.
- Content and account tests cover versioned restriction, hiding, restoration,
  message cursor invalidation and replay revocation after hide or restore, in-app reply and warning isolation,
  suspension, relinquished coordination and scoped operator handoff.
- Complaint and warning notices contain approved localization keys and go
  through a PostgreSQL outbox to the recipient's private inbox. They have no
  case location, evidence, complaint explanation or push delivery.

## Clients

- `make admin-check` passed the staff SPA typecheck and build and 17 UI tests.
  The focused case, message and account action tests and lint also passed.
- `make mobile-check` passed 117 shared Android tests, assembly and lint.
  `make ios-check` passed 121 shared iOS tests and the simulator app build.
  Shared tests cover authentication ownership, idempotent retries, and appeals
  after new final decisions. The shared chat test clears visible history after
  a stale cursor and reloads a restored message. The English and Bulgarian forms preserve drafts
  for retries in memory.

## Limits

The public operator directory surfaces only verified regional contacts. It can
be opened without a session. Real pilot contacts and signed-device acceptance
remain open. Moderator contact disclosure is a separate audited action scoped
to an operational case or current complaint. Media and message state changes
stop new ordinary access; a previously issued photo URL can survive its
remaining lifetime, bounded to 60 seconds. Removed messages remain available
through justified staff history until the applicable retention cutoff.
