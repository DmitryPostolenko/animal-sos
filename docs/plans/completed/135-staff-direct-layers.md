# ExecPlan 135: Give Staff direct layers and explicit PostgreSQL wiring

Status: Completed

## Purpose / Big Picture

Remove Staff's nested internal tree (ADR 0014). Workforce still owns its
privileged sessions, scope, MFA, audit and receipts. Staff still coordinates
existing owner operations through their contracts and does not take over
Rescue, Participants, Moderation, Delivery, Geo or Erasure decisions.

## Non-Goals / Out of Scope

No new product behavior, SQL, schema, API, policy, rollout, device or hosted
proof. Do not move Cases in this slice or introduce a new service, table or
transaction. Use no real account, message, media, or credential.

## Progress

- [x] 2026-12-17: Verify #158, map Staff's transaction and process bindings.
- [x] 2026-12-17: Characterize #158: 234 local tests/subtests and 11 live OpenAPI responses.
- [x] 2026-12-17: Move layers, isolate concrete bindings and enforce imports.
- [x] 2026-12-17: Compare ten legacy command digests, both API directions,
  Go race, the live pruning worker and the restore drill.
- [x] 2026-12-17: Match the 234 baseline tests/subtests and 11 OpenAPI responses.

## Surprises & Discoveries

The scope ordering and field names in cursor and command encodings are
compatibility boundaries. Keep claim normalization and immutable request
fingerprints in their original order. The cursor leaf preserves role
encoding (including nil versus empty scopes) and filter omission rules;
it cannot be imported from Staff transport or another module.

The first baseline invocation combined deletion cleanup with already-created
accounts. Its fresh-database precondition rejected the test. Follow the
existing CI order: migrate a fresh database, run cleanup before sign-in,
then test the same independent workflows in both snapshots.

## Decision Log

- 2026-12-17: Keep all current Staff transaction binders, including Erasure's
  use of Staff grant retirement. Compose portable routes with typed work
  units. Bind the PostgreSQL unit, SQL-backed pruning and bootstrap only in
  explicit wiring. Define narrowly scoped formats rather than permitting
  HTTP fields on general Staff application types.

## Outcomes & Retrospective

Staff composes ten typed work units without a database driver. Only the
PostgreSQL wiring binds scoped routes, bootstrap, pruning and Erasure grants.
The original Staff transaction, owner adapters, operation order and audit
remain. Cases is the only remaining nested module and is outside this slice.

## Context and Orientation

Base d7f71ce (#158), ADR 0013, ADR 0014 and the Staff operation map.
Protect ASOS-010 and ASOS-067, including each original typed binding.
The admin and mobile API keep the same routes. See the
[operation map](../../backend-operation-map.md#staff),
[Staff root](../../../backend/internal/modules/staff/module.go), and
[PostgreSQL wiring](../../../backend/internal/modules/staff/wiring/postgres).

## Architecture

Place the existing domain, application, infrastructure and transport
directories beside the contract. Replace the old compiler fence with
direct-layout import checks. Bind a pool and caller transaction only at
PostgreSQL infrastructure assembly, preserve narrow owner ports, keep
boundary formats at their consumers. Keep a private, pure leaf for
authenticated cursor compatibility. Use typed HTTP DTOs for the existing
response shapes, optional values and normalized directory commands.

## Plan of Work

Freeze actual Staff auth, scope, cursor, receipt, audit, moderation, media
access, restore and case-operation behavior. Move Staff as one slice, update
file-based pins and concrete import inventory, then verify pre/post parity.

## Concrete Steps

Use the Staff, regional, case, operator, moderation, media and deletion
suites from `scripts/ci-integration.sh`, including the 11 live OpenAPI
response checks. Use separate temporary networks and run empty-database
cleanup immediately after migration. From backend run `go test -count=1
./internal/architecture ./internal/app ./internal/modules/staff/...
./internal/integration` and `go test -race -count=1 ./internal/architecture
./internal/app ./internal/modules/staff/...`. At the repository root run
`make test-restore`, `git diff --check` and `make pr-check`. The last command
checks the exact committed revision separately.

## Validation and Acceptance

Preserve all runtime contracts, request digests, signed cursor bytes, locks
and transaction outcomes. Characterization should distinguish allowed writes,
scoped denials, fresh MFA, current session proof, replay and late rollback.
The portable entry point cannot import pgx or generated SQL.

## Risks and Mitigations

Cursor or request fingerprints can change silently if field names, order,
nil/empty values or query flags move. Preserve representative legacy byte
fixtures and compare against the original runtime. Prevent new private
implementation imports at both source and transitive dependency level.

## Idempotence and Recovery

Upgrades and rollback do not require a database migration. Existing sessions,
receipts, grants and cursor keys stay valid under the original rules.

## Interfaces and Dependencies

Use the ten existing scoped work units and their owner contracts. Introduce
no new drivers, persisted fields, global interfaces or transport clients.

## Artifacts and Notes

- macOS Go 1.27.1; disposable local PostGIS, Mailpit, synthetic TLS and
  object fixtures. No device, provider or hosted evidence is implied.
- Both snapshots passed the same 234 checks, with no skips, and 11 live
  OpenAPI response validations. The real bootstrap command and admin HTTP routes exercise scoped
  sessions, MFA rotation, replay and rollback alongside owner operations.
  Candidate-specific tests also prove that a driver-free port can serve
  scoped `GET /api/v1/admin/me` and deny a removed role.
- Old and new APIs shared one fresh database in both directions. Sign into
  either build, then read the same session and step up through the other.
  Replay the exact region, contact or role command across builds. Check
  one region audit write, two contacts for two different keys, and the
  same cursor page and expiry rules. Logout through the other build denies
  access on the issuing version. Ten normalized command digests matched
  #158, including field omission, nested points, versions, nulls and
  contact timestamps truncated to database precision.
- Start the real worker, age synthetic pending and session rows, and
  verify their removal while an active session still authorizes. The
  restore drill recovered two authorized derivatives, excluded six stale
  or unauthorized derivatives, replayed the journal and passed cleanup
  and API readiness. Domain and adapter bodies, all migrations, generated
  SQL, contracts and clients match #158.
- Review and exact-commit gates are separate from release acceptance.
