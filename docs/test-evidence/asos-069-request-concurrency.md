# Pilot requests under slow I/O

Checked on 13 December 2026 in a clean checkout of 2b5ebfb with the ASOS-069
working changes. The host was macOS 26.7.3 on arm64. Use synthetic data only.

## Mobile session and photo requests

Run from the repository root with the project JDK and SDK.

```sh
scripts/with-mobile-env.sh mobile/gradlew -p mobile --offline --max-workers=4 \
  :androidApp:checkAndroidRuntimeLocks :composeApp:testAndroidHostTest \
  :androidApp:assembleDebug :androidApp:lintDebug :composeApp:compileKotlinIosSimulatorArm64
```

All 165 host tests passed with no skips. The debug APK, Android lint,
runtime lock check and Kotlin compilation for the iOS simulator passed.
The existing Room expect/actual and browser safe-call warnings remain.

- The photo test paused a protected stream in Ktor's mock engine. A case
  read completed through the same session and cancellation stopped the transfer.
- Concurrent and delayed challenges shared the outcome of a rotation. A
  cancelled leader left the original key for another caller. Replacing a
  login during refresh or download fenced the old result, including a login
  for the same owner. A failed secure-store clear barred reuse in that process.
- The client checked the distinct JSON, completion and transfer timeouts on
  outgoing requests. Storage received no bearer token.

## API, worker and ingress

Run `make backend-lint test-backend test-backend-race contract-check` and
`make test-integration` with Docker. The local Compose overrides selected
unused subnets, project names and separate Go caches for the test containers.
The Go module pins 1.27.3. All 45 top-level integration suite tests passed,
including private media, worker recovery and deletion replay.

- Lint, architecture checks, unit and race tests passed. OpenAPI validation
  covered 119 operations, including six contract-only operations.
- `TestMediaResponseDeadlines` used a real HTTP socket, Gin and a fake
  immutable store delayed by 5.25 seconds. Even with the original five-second
  server default, the initial POST returned 202 with the expected queued
  state. The protected stream returned JPEG under its own deadline.
- Separately, run the pinned Caddy image with `infra/Caddyfile` and the
  private ingress host settings. In its isolated network namespace, direct
  `api` to a loopback HTTP fixture on port 8080. Delay the headers for
  `POST /api/v1/uploads/demo/complete` by 23 seconds and return 202.
  Through port 8081 we observed one upstream call and a 202 after 23.6 seconds.
  The public listener returned 404 for the staff path. The adapted configuration
  gave completion 58 seconds to headers and other mobile requests 22 seconds.
- `TestSerialOutboxBatch` simulated 16 four-second deliveries on a virtual
  clock. The seventeenth job remained pending. In PostGIS, holding the case
  lock blocked the first delivery while the second job stayed pending with
  zero attempts. A second consumer took that job, then the first was recovered
  after cancellation and simulated expiry. Each produced one inbox entry.

## Limits

These are separate local checks. No physical-device or signed pilot exercise,
live object storage, production proxy, external delivery or store acceptance
was performed. A device storage failure across process restart is outside
the in-memory session fence. A lost network response still requires the
existing idempotent retry.
