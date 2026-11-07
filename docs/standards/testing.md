# Testing and evidence

## Current checks

For documentation, run git diff --check, verify local Markdown links, check task
IDs, dependencies and AC coverage, and scan the diff for secrets. Location domain
tests run on the host; map/manual-entry scenarios use Android instrumentation
and XCTest. Draft state/retention uses common tests; database close/reopen uses
Android device tests and iOS simulator tests. Record build and device evidence separately.
A missing check does not establish product success.

## Behavior checks

| Change | Check |
|---|---|
| Go domain and permissions | Unit tests and negative scenarios |
| SQL, transactions and geo | Integration tests with real PostgreSQL/PostGIS |
| API and DTOs | `make contract-check`, handler and client contract checks, and privacy filtering |
| Mobile state and drafts | Common tests and Room or native persistence checks as applicable |
| Map, push, photo and auth adapters | Android and iOS platform or device scenarios |
| Purchases | Lifecycle tests and real store sandbox scenarios |
| Admin | Typecheck, build, access and CSRF flows, and relevant UI checks |
| Infrastructure | Configuration, provider failures and a backup/restore drill |

Critical gates: 20 concurrent claims → one success; a lost response → one case or
message; private replay after revocation exposes no data; a worker crash does
not lose inbox entries; overwriting an upload does not change the final object;
deleted data is not resurrected by a late worker or restore; payment does not affect rescue.

## Commands

### Local stack

Run from the repository root with Docker Engine and Compose. Go, npm, sqlc,
PostgreSQL and the servers run in containers.

| Command | Check or operation |
|---|---|
| `make dev-up` | Build images, apply migrations and start the local stack |
| `make db-migrate` | Run the versioned migration against the Compose database |
| `make db-seed` | Add the optional disabled DEMO region |
| `make test-backend` | Run the Go tests in the tooling image |
| `make test-mobile-auth` | Run the API sign-in, session and revocation scenarios with PostgreSQL and Mailpit |
| `make test-staff-auth` | Run staff sign-in, MFA, role, CSRF and audit scenarios in an isolated Compose project |
| `make contract-check` | Validate OpenAPI and synthetic wire examples in Docker |
| `make admin-check` | Typecheck and build the admin assets in Docker |
| `make sqlc-generate` | Regenerate the committed query bindings in Docker |
| `make dev-down` | Stop the project and preserve its database volume |

See the [ASOS-007 evidence](../test-evidence/asos-007-local-stack.md) for the
observed health, migration, failure and restart behavior. See the
[ASOS-008 evidence](../test-evidence/asos-008-api-contract.md) for schema and
fixture validation.

Use a dedicated Compose project for the authentication scenarios. The probe
creates synthetic accounts and moves their test clocks in PostgreSQL. The API
and Mailpit stay up for a local device check until the project is stopped.

```sh
make test-mobile-auth COMPOSE_PROJECT_NAME=animal-sos-auth-check
make dev-down COMPOSE_PROJECT_NAME=animal-sos-auth-check
```

### Mobile

See the [ASOS-009 evidence](../test-evidence/asos-009-mobile-auth.md) for the
mobile authentication commands and platform results.

Run these foundation commands from the repository root. The commands' presence
does not prove a successful build:

```sh
scripts/with-mobile-env.sh mobile/gradlew -p mobile :androidApp:assembleDebug
xcodebuild -project mobile/iosApp/iosApp.xcodeproj -scheme AnimalSOS -configuration Debug -destination 'generic/platform=iOS Simulator' -derivedDataPath .local/ios-build CODE_SIGNING_ALLOWED=NO build
```

Run the location domain tests and build the Android UI test APK:

```sh
scripts/with-mobile-env.sh mobile/gradlew -p mobile :composeApp:testAndroidHostTest :androidApp:assembleDebugAndroidTest
```

Run native map scenarios on a dedicated emulator/simulator using the commands in
[map evidence](../test-evidence/p0-map.md). Android Compose tests use the v2 rule
so native map callbacks stay on the main thread.

For Room round trips and process-restart checks, use the exact native commands in
[draft evidence](../test-evidence/p0-drafts.md). Schema version1 is exported under
mobile/composeApp/schemas/; do not use destructive migration fallback.

For native messaging compilation and unconfigured startup, use the Android
instrumentation and hosted XCTest commands in [push evidence](../test-evidence/p0-push.md).
Provider registration and delivery require separate configured-device evidence.

Billing probes are explicit opt-in checks. Android requires a dedicated offline
emulator and billingSdkProbe=true; remove the test diagnostic queue before
reconnecting. The AnimalSOSStoreKit scheme selects the isolated local StoreKit
probe. Both are separate from the ordinary native suite. See
[billing evidence](../test-evidence/p0-billing.md) for commands and unresolved results.

Record foundation results in docs/test-evidence/p0-foundation.md.
CI and runtime integration checks follow in ASOS-011 and the owning feature tasks.

## Evidence

Save a short report in docs/test-evidence/: date, head and working tree state,
OS, toolchain, device, command, result, observed behavior and limitations.
Do not store real user data or tokens.

Record builds, simulator runs, physical device runs, provider proof, sandbox
and store approval separately. Reuse a result when code and environment are
unchanged. Repeat after a relevant edit, failure or unresolved concern.
