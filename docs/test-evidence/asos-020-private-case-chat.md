# ASOS-020 — Private case chat

Date: 2026-11-25. Base: 83b3fad. The server and staff console were checked
in Docker with disposable PostgreSQL/PostGIS, Mailpit and synthetic users.

## Backend, contracts and staff console

- `make lint test-backend sqlc-check contract-check` passed. OpenAPI validation
  checked 115 operations, 66 fixtures and 44 inline examples.
- The full `make test-integration` suite passed. It checked fresh migrations,
  replayed migration state, rollback, and the earlier access and lifecycle flows.
- Chat checks covered a discarded send response, stable replay after HTTP key
  expiry, changed text or assignment, sender and case scope, and chronological
  paging over equal timestamps. The 30-send limit allowed replay of a committed
  message and returned a retry delay for a new send beyond the limit.
- Reassignment, closure, both block directions, reporter retention expiry,
  unrelated users, and out-of-scope operators were checked. Staff reads require
  CSRF and an audited reason on each page. A simulated audit failure withheld
  private text. A simulated outbox failure rolled back the entire send.
- The console passed Biome, typecheck, production build and nine UI tests,
  including scoped pagination and rendering the message as plain text.
- `make secret-check dependency-check` passed. Gitleaks found no leaks and
  Trivy reported zero high or critical findings across the five inputs.

## Mobile

- `make mobile-check` passed runtime dependency locks, 79 host tests, debug
  assembly and lint with 14 warnings and one existing baseline suppression.
- `make ios-check` passed the unsigned iOS 27.2 simulator build and 83 tests.
  Kotlin/Native emitted nonfatal debug-symbol warnings.
- Shared tests exercised empty history, directional cursors, equal timestamps,
  deduplication, foreground polling, retry with the same key, grant changes,
  and read-only mode. The first Android test compile needed an explicit type
  for the expected nullable cursor pairs. Both platforms passed after the fix.

## Operating limits

Chat uses local polling and synthetic data. Native interaction, measured polling
load, and delivery to physical devices are release checks. The outbox records
contain safe references. The delivery worker and real push are separate milestones.
