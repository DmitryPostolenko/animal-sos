# ASOS-023 — Device push and notification links

Date 2026-11-25. Local checks used disposable PostGIS and Mailpit, synthetic
device tokens and a recording transport.

## Server

- `make lint test-backend sqlc-check contract-check shell-check` passed.
  The OpenAPI check covered 116 operations, 66 fixtures and 44 inline examples.
- `make test-integration` passed against the Compose API and worker.
  The device suite covered current-installation checks, ownership, token
  encryption, stable binding IDs, rotation, logout and logout-all, and
  revocation on a provider's unregistered result. A stale result did not
  disable a replacement token.
- The recording transport captured only safe data and identifiers. Tests
  covered late delivery after visibility, block, expiry or preference changes.
  Notification detail rechecks current access when a recipient opens a link.
- Adapter tests used a local HTTP endpoint for Firebase payload construction and
  response handling. No real Firebase or APNs request was sent.
- `make secret-check dependency-check` passed with no source leaks or high or
  critical dependency findings.

## Mobile

- `make mobile-check` passed 101 Android host tests, runtime dependency
  locks, debug assembly and lint. Three native instrumentation tests passed on
  Android API 36. They covered the unconfigured adapter, Firebase auto-init and
  parsing a typed activity intent once.
- `make ios-check` passed an unsigned build and 105 shared tests on the iOS
  27.2 simulator. Two hosted XCTest cases confirmed configuration-free startup
  and typed notification IDs. The installed Firebase SDK emitted deprecation
  warnings for the registration-token methods used by its current mode.

Shared tests exercise registration, token refresh, retry, opt-out and
session changes. Inbox tests distinguish foreground refresh from a user tap,
require a typed notification ID, and recheck authorization before navigating.

## Operating limits

Local Compose defaults to push mode `off`. `recording` uses synthetic delivery.
A configured environment selects `fcm` and supplies a Firebase project and
Google application credentials to the worker. The API and worker use the same
separate key for device tokens. Server provider acceptance does not mark an
inbox item read. A previously accepted push may arrive after access changes.

Signed Android and iOS tests with authorized Firebase/APNs configuration must
still cover real registration and delivery in foreground, background and cold
start, as well as denied permission and provider token rotation.
