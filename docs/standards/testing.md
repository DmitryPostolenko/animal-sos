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
| Mobile service wiring | Run the shared HTTP suites using the production [bindings](../../mobile/composeApp/src/commonMain/kotlin/animalsos/FeatureClients.kt). Check simultaneous 401 responses, owner changes, startup without a backend and isolated storage namespaces. |
| Mobile navigation | Check saved paths, account changes and revoked access on the host. Run [Activity recreation and Back](../../mobile/androidApp/src/androidTest/kotlin/dev/animalsos/spike/NavigationRecreationTest.kt) on an Android emulator with the debug host. |
| Map, push, photo and auth adapters | Android and iOS platform or device scenarios |
| Purchases | Lifecycle tests and real store sandbox scenarios |
| Admin | Typecheck, build, access and CSRF flows, and relevant UI checks |
| Infrastructure | Configuration, synthetic load, provider failures and a backup/restore drill |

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
| `make backend-lint` | Check command delegation, dependencies, routes, application coverage, gofmt, go vet, module integrity and depguard in Docker |
| `make test-backend-race` | Run Go tests with the race detector and CGO enabled in the tooling container. Run PostGIS concurrency tests separately |
| `make test-backend` | Run the Go tests in the tooling image; database probes run separately below |
| `make test-integration` | Test fresh/replayed/failed migrations, applied-byte integrity and legacy detection, then mobile and staff authentication, regional coverage, and case publication, access, edits, follow-up, responder verification, assignment races, case lifecycle, private chat, participant blocking, inbox/worker and device push delivery, and operator escalations and queues with real PostGIS and Mailpit, plus private HTTPS upload, libvips and deletion recovery on disposable stacks |
| `make lint` | Check Go analysis, mock drift, SQL, shell scripts, workflow syntax and admin lint/format |
| `make sql-lint` | Run PostgreSQL SQLFluff rules on migrations and [sqlc vet](https://docs.sqlc.dev/en/v1.31.1/howto/vet.html) on named queries |
| `make mocks` | Regenerate Go test doubles from source directives in an isolated copy |
| `make mocks-check` | Detect missing, stale and orphaned generated mocks without changing the tree |
| `make commit-check` | Validate a Conventional Commits message from standard input |
| `make pr-check` | Run the local pull request suite against the committed HEAD in a disposable snapshot |
| `make test-pr-check` | Check revision selection, isolation and push rejection using a local Git receiver and a stand-in suite |
| `make hooks-check` | Check whitespace and run backend checks against the staged snapshot when relevant |
| `make test-backend-tools` | Exercise hook installation, partial staging, invalid SQL, invalid messages and mock drift in a disposable repository |
| `make sqlc-check` | Regenerate query bindings in a temporary directory and fail on drift without changing the checkout |
| `make secret-check` | Scan the current Git source snapshot in Docker with fully redacted Gitleaks output |
| `make dependency-check` | Scan locked Go, npm, Python, Android and Swift dependencies, including dev dependencies; HIGH/CRITICAL findings fail |
| `make workflow-check` | Validate Actions workflow syntax and embedded shell commands in Docker |
| `make test-restore` | Encrypt, restore and reconcile a synthetic PostgreSQL/PostGIS snapshot in separate Docker networks. Check target grants, service identities and RPO/RTO through restored readiness. |
| `make test-public-deletion` | On a private local network verify the dedicated assets and public path list, account confirmation, receipts, failed mail and the unchanged tester boundary. |
| `make test-pilot-load` | Measure the synthetic pilot workload and validate concurrent claims and private access on isolated PostGIS |
| `make test-pilot-failures` | Stop and recover local mail, worker and database services in a fresh project and verify feature-flag behavior |
| `make test-mobile-auth` | Run sign-in, session and revocation scenarios with PostgreSQL and Mailpit. Verify nested work, committed denial and rollback with a one-connection pool. |
| `make test-staff-auth` | Run staff sign-in, MFA, role, CSRF and audit scenarios in an isolated Compose project |
| `make contract-check` | Check generated staff types, compare OpenAPI with the operation map, validate wire examples and run response validator regression tests in Docker |
| `make admin-wire-generate` | Regenerate `admin/src/cases/wire.generated.ts` from the selected staff schemas and their dependencies |
| `make admin-wire-check` | Compare the committed types with fresh output without writing to the source tree |
| `make admin-check` | Typecheck, build and run staff UI tests in Docker |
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

### Integration isolation

Run `make test-integration` locally. Core cases, operator work, private media
and deletion run sequentially on fresh Compose projects with separate databases,
test keys and mail state. The first stack checks the normal shared sign-in
allowance before switching to the higher limits for synthetic accounts.
Build caches belong to a phase and are discarded with its volumes.

If Docker has exhausted its automatic address pools, choose a free private
IPv4 subnet that does not overlap another network or VPN. Pass it as
`ANIMAL_SOS_TEST_SUBNET` for this invocation only. Each phase releases its
bridge before the next phase starts. Keep automatic allocation on other hosts.
Before cleaning up a failed test, the runner tries to report the highest
one-hour count for a single authentication scope. It prints no identifiers.
A missing database or diagnostic result preserves the original failure.

Run `bash scripts/test-integration-runner.sh` to check command sequencing,
cleanup and failure propagation with a stand-in. Real service acceptance
requires the Docker run above.

### Live case contracts

`make test-integration` runs [TestCaseResponseContracts](../../backend/internal/integration/case_response_contract_test.go)
against the disposable reporting stack. It captures publication and replay,
an unauthenticated rejection, anonymous and reporter reads, staff history
and staff detail before assignment, after assignment, after completion and
after a deletion marker, plus the authorized Staff Operations backlog summary.
The marker is set directly on the synthetic row to observe the state before cleanup. Deletion workflows have separate tests.

The [response validator](../../contracts/live_responses.py) selects the
operation, status, content type and cache policy. It verifies the actual body
and the grant-specific case shape. A skipped test, incomplete batch or
schema mismatch fails the suite. Keep failures free of response bodies.
The faster `make contract-check` runs offline after its images are built.

### Local pull request checks

Commit the work, update the local base with `git fetch origin main` and run
`make pr-check`. The [revision selector](../../scripts/pr-check.sh) checks
HEAD. It uses a private index and a temporary copy of tracked files. Local
edits, ignored configuration and staged changes are excluded. The command
needs a revision that contains the [suite](../../scripts/pr-check-suite.sh).

The suite runs migration coverage, replay, checksum drift, legacy classification
and atomic failure on disposable PostGIS, Go lint and architecture checks, Go tests, OpenAPI and generated staff type checks, sqlc
regeneration and comparison, and the admin typecheck, build and tests.
The database and migration runner share a loopback network. The Compose
project, database, Go build volume and snapshot are removed on exit.

Changes under `mobile/` or to the mobile environment and check scripts also
run the Android runtime lock check, shared host tests and debug APK build.
The comparison starts at the merge base with `origin/main`, falling back to
local `main`. Set `PR_BASE` to compare with a different local ref or SHA.
Mobile runs conservatively if there is no common base. Keep running relevant
integration, race, lint, device and release checks separately.

With the optional [pre-push hook](../../.githooks/pre-push), Git checks the
actual commits being pushed to branches. A failed check stops the push.
Tags and deletions are skipped. Multiple branches pointing to the same
commit share one run. This is local enforcement for trusted revisions only.
Hosted checks remain manual.

### Local development tools

Use `make hooks-install` to opt in to [pre-commit](../../.githooks/pre-commit),
[commit-msg](../../.githooks/commit-msg) and [pre-push](../../.githooks/pre-push)
hooks for this clone, including
linked worktrees. The installer refuses existing hook settings and executable
hooks. To undo this installation, check that the local setting is still
`.githooks` and run `git config --local --unset core.hooksPath`.
The hooks need Docker. The first build downloads the pinned tools.
No hosted workflow is triggered by installation.

For a partial commit, `git checkout-index` materializes only the staged tree
in a temporary directory. An unrelated unstaged edit stays untouched. Run
`printf 'fix: preserve the current grant\n' | make commit-check` to check a
subject before committing.

Add a `//go:generate moq -out mock_example_test.go . Example` directive
next to a consumer-owned interface. Use `mock_*_test.go` for generated
filenames. Run `make mocks`, review the test-only output and commit it.
Remove obsolete generated files explicitly when deleting or moving a directive.
Use a handwritten fake when state or call order is easier to express directly.

The [Go lint configuration](../../backend/.golangci.yaml) enables correctness,
resource, spelling, identifier and package checks. SQLFluff checks PostgreSQL
migrations only. The named queries contain sqlc macros and locking clauses
that its parser misreads. Run sqlc vet for query checks, including the guard against
DELETE statements with no WHERE clause in the query, and `make sqlc-check` for generated bindings. Real migration
and locking behavior still requires the PostGIS integration suite.

### Backend dependency checks

Run `make backend-lint` to enforce the [module rules](../adr/0006-module-contracts.md)
and check the [operation map](../backend-operation-map.md). The Docker
service mounts this file read-only. The staged snapshot used by the hooks
includes the map. The backend-test and backend-lint services also mount
canonical SQL queries read-only for the [Rescue writer guard](../../backend/internal/architecture/rescue_writer_guard_test.go).
The guard uses Go receiver types, not method names, and separately checks
known static SQL forms. Scope and database effects outside it are listed in
the [exception ledger](../../backend/internal/architecture/testdata/rescue-write-exceptions.md).
Keep the following in sync when changing the backend.

1. Document each registered product route with its method, Gin path,
   application entry point and independent test. The router test builds
   each combination of reporting and local media settings without a pool.
2. Include jobs, administrative commands and shared operations. The inventory
   checks exported application functions and methods on public receivers
   taking a context first. It checks the worker sweep separately.
3. Name tests from the owning module's application packages. Lint discovers
   both `<module>/application` and `<module>/internal/application` trees;
   only those packages supply coverage. It fails if a mapped entry point
   was never exercised. Execution alone does not establish correct behavior.
   Check outcomes, error paths and side effects in tests using fake ports.
4. Run `make contract-check`. Each declared API operation must have exactly
   one route or a contract-only entry. Move an entry when its implementation
   becomes available. Test transport, locking and rollback in Docker as well.

For detailed output run
`docker compose -f infra/compose.dev.yaml run --rm --build backend-test go test -count=1 -v ./internal/architecture ./internal/app`.
This command inspects registration, package boundaries and map entries.
The coverage check runs in `make backend-lint`.

### Pilot operations

Run the load and failure checks separately. Both use disposable Docker projects.
The load command uses Python 3 on the host to sample Docker resources.
Avoid overlapping benchmarks with builds or other workloads on the same host.
See [pilot performance evidence](../test-evidence/performance.md) for the
workload mix, measures and required hosted follow-up.

### Private pilot ingress

Run the isolated [private pilot rehearsal](../runbooks/private-pilot.md#local-docker-rehearsal)
for loopback bindings, tester route restrictions and policy-version parity.
Record the emulator CA override separately from default Android trust and
tailnet device access. Use the [Android case journey](../test-evidence/asos-040-android-pilot-case-journey.md)
for ordinary claim, two-way chat, access loss after release and receipt-loss
retries against the same restricted ingress. The [stale notice probe](../test-evidence/asos-041-stale-eligibility-notice.md)
opens the same synthetic notification intent before assignment and after the
case state changes. Use the actual worker inbox ID with push disabled.
Run the [Android location probe](../test-evidence/asos-042-android-pilot-location.md)
for real system permission outcomes, manual fallback and a synthetic GPS fix.
The [Android 9 pilot check](../test-evidence/asos-043-android-api28-pilot.md)
uses the actual API 28 device specification for bundletool and covers the
same emulator's HTTPS case journey.

### Private media

The [slow request checks](../test-evidence/asos-069-request-concurrency.md)
cover session rotation during download, delayed completion through HTTP,
proxy timeouts and inbox competition.

The Compose media profile supplies a localhost HTTPS upload endpoint, its
project CA, private filesystem storage and a separate decoder worker.

```sh
ANIMAL_SOS_MEDIA_STORAGE_MODE=local docker compose -f infra/compose.dev.yaml --profile media up --build --wait api media-store media-worker
docker compose -f infra/compose.dev.yaml run --rm --build media-test
```

The combined Docker suite uses a separate test project with synthetic accounts,
a private trust root and no external upload. Real R2 acceptance uses a
private test bucket with explicit authorization.

Use the [Android pilot photo rehearsal](../test-evidence/asos-044-android-pilot-photos.md)
to exercise native gallery selection, upload, processing and access revocation
over the private HTTPS rehearsal. Use a fresh emulator with an empty gallery.

Use the [staff photo moderation rehearsal](../test-evidence/asos-045-android-photo-moderation.md)
for browser decisions and volunteer access on the same active Android assignment.
Use the [open viewer check](../test-evidence/asos-046-open-photo-moderation.md)
to measure what happens to an already displayed image during a staff block.
Use the [photo lifecycle rehearsal](../test-evidence/asos-047-android-photo-lifecycle.md)
for emulator-only loss of network and return from Home after a staff block.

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
[draft evidence](../test-evidence/p0-drafts.md). Room schemas are exported under
mobile/composeApp/schemas/. Preserve stored drafts through versioned migrations.
The [mobile publication evidence](../test-evidence/asos-015-mobile-publication.md)
records the opt-in Android and iOS scenarios and their disposable Docker setup.

For foreground contact withdrawal, run `scripts/android-live-contact.py` with
Python 3 and two dedicated debug emulators. The [reproduction steps](../test-evidence/asos-051-live-contact.md#reproduction)
cover the Docker seed, APKs and required order of the device arguments.
Add `--replacement` to check [consent after volunteer replacement](../test-evidence/asos-052-contact-after-release.md#reproduction)
on a separate clean fixture.

For native messaging compilation and unconfigured startup, use the Android
instrumentation and hosted XCTest commands in [push evidence](../test-evidence/p0-push.md).
Provider registration and delivery require separate configured-device evidence.

Billing probes are explicit opt-in checks. Android requires a dedicated offline
emulator and billingSdkProbe=true; remove the test diagnostic queue before
reconnecting. The AnimalSOSStoreKit scheme selects the isolated local StoreKit
probe. Both are separate from the ordinary native suite. See
[billing evidence](../test-evidence/p0-billing.md) for commands and unresolved results.

Record foundation results in docs/test-evidence/p0-foundation.md.
Run `make mobile-check` for the strict Android runtime dependency lock check,
common host tests, debug APK build and Android lint. Update the committed lockfile
intentionally after a dependency change:

```sh
scripts/with-mobile-env.sh mobile/gradlew -p mobile :androidApp:checkAndroidRuntimeLocks --write-locks
```

Run `make ios-check` on arm64 macOS with Xcode 27.2 and an iPhone 18 Pro iOS 27.2
simulator for the unsigned simulator build and shared/native Kotlin tests. Override
`ANIMAL_SOS_IOS_SIMULATOR` with an installed simulator UDID if needed.
Physical-device, store and provider checks remain separate.

For pilot UI changes, build both test APKs with `:androidApp:assembleDebugAndroidTest`
and `:composeApp:assembleAndroidDeviceTest`. See the
[readiness checks](../test-evidence/asos-048-pilot-readiness.md) for device
test selectors and fixture boundaries. An APK build proves compilation only.

### Continuous integration

Run the applicable checks locally before merging a pull request. The optional
GitHub Actions workflow runs only when dispatched manually. It covers the same
backend, OpenAPI, admin, PostGIS, dependency, secret, Android and iOS checks.
Actions use pinned commits and read-only repository permissions. Standard Linux
and `xcode-27` arm64 macOS runners require the account's existing Actions allowance;
no runner installation, billing settings or paid runner provisioning is part of
these checks. Missing runner/toolchain access fails or leaves a pending check;
it is never recorded as an iOS pass.

The scanner snapshot includes tracked files and new unignored source files in the
current working tree. It excludes ignored local configuration, caches and build
outputs. Gitleaks checks that source snapshot, not Git history. Trivy checks
the Go, Python, Android, Swift and npm manifests and locks against current
advisories, including the staff UI generator and development dependencies. Lower-severity advisories, runtime container OS
packages and dependencies absent from these manifests are outside this gate.
Tool/advisory network failures fail the command. Do not add blanket exclusions
or suppress scanner failures to obtain a green run.

Formatting is enforced for Go and the admin. Android lint covers the app and KMP
Android dependencies; a single documented existing Firebase notification-permission
baseline remains until the permission flow is implemented. Existing warnings stay
visible. Kotlin-wide formatting is not claimed by this initial CI. The admin UI
tests use happy-dom and mocked HTTP; real cookie/CSRF, MFA and access checks run
in the Docker integration suite. Runtime integration for future product features
belongs to their owning tasks.

## Evidence

Save a short report in docs/test-evidence/: date, head and working tree state,
OS, toolchain, device, command, result, observed behavior and limitations.
Do not store real user data or tokens.

Record builds, simulator runs, physical device runs, provider proof, sandbox
and store approval separately. Reuse a result when code and environment are
unchanged. Repeat after a relevant edit, failure or unresolved concern.
