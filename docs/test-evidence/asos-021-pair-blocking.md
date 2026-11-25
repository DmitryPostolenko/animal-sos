# ASOS-021 — Participant blocking

Date 2026-11-25. The candidate was tested from base f5c5902 with Docker
PostgreSQL/PostGIS and Mailpit and synthetic accounts.

## Backend and API

- `make lint test-backend sqlc-check contract-check` passed. The OpenAPI
  checker validated 115 operations, 66 fixtures and 44 inline examples.
- `make test-integration` passed with migration 0012 and six block scenarios.
  The suite also reran mobile and staff authentication and all earlier case,
  responder and chat integration tests.
- Tests verified a scoped and directional edge, replay after an edge is removed
  or recreated, a safe projection of affected cases, multiple active assignments,
  and continued access for other potential responders. Unblocking left released
  assignments ended. A blocked participant lost the old private data and chat.
- Concurrent mobile claim, reciprocal block and message send scenarios passed.
  Pending and leased jobs from the pair became superseded. The operator outbox
  failure probe rolled back releases, the block, the receipt and delivery changes.
- Early full-suite attempts hit the email-verification cap shared by the synthetic
  case accounts. The final Compose case phase sets its own send and verification
  budgets to 160. The separate auth and regional phase uses the existing defaults.
- `make shell-check`, `make secret-check` and `make dependency-check` passed.

## Mobile

- `make mobile-check` passed 86 Android host tests, runtime locks, debug
  assembly and lint. Lint reported 14 warnings and one baseline suppression.
- `make ios-check` passed the unsigned iOS 27.2 simulator build and 90 tests.
  Kotlin/Native emitted nonfatal debug-symbol warnings.
- Shared tests cover counterpart proofs, block/unblock retries, the safe result
  projection and clearing loaded private case, assignment and chat state.
  The initial mobile test caught a response decoder that expected `items`
  instead of `affected_cases`. The final runs exercised the corrected field.

## Operating limits

The mobile action offers a current-account undo for the latest successful
block. Native interaction on physical devices, actual notification delivery
and the media pipeline have separate pilot checks.
