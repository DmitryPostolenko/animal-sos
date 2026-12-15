# ExecPlan 098: Guard the Rescue outbox, task and response writers

Status: Completed

## Purpose / Big Picture

Prevent new direct backend Go mutations of the Rescue-owned case outbox, operator
tasks and response observations outside Rescue. Keep existing behavior and
record each remaining exception as narrowly scoped, visible debt.

## Non-Goals / Out of Scope

Do not change runtime Go, generated code, SQL, migrations, job behavior, read
scopes, the physical inventory, the three-column operation map, infrastructure
settings beyond verifier inputs, providers, deployment or ASOS-078/079. Do not
split the mixed CTE, move Erasure SQL or build a general SQL analysis tool.

## Progress

- [x] 2026-12-15: Isolate exact #121 on a new branch and identify the debt cohort.
- [x] 2026-12-15: Prove positive and negative fixtures and add the guard.
- [x] 2026-12-15: Verify the real repository inventory, native tests and the committed server gate.

## Surprises & Discoveries

Delivery has a same-named schedule contract call, not a generated SQL call.
Messaging already belongs to Rescue. The Delivery signal query contains a task
write in its CTE, not its outer inbox insert. Erasure passes static SQL through
a variadic helper that queues a pgx batch.

## Decision Log

- 2026-12-15: Guard three concrete tables and direct generated/static Go write
  sites. Give existing exceptions exact source identities and occurrence
  budgets, rather than exempting a package or SQL name.

## Outcomes & Retrospective

The checked baseline discovers ten canonical mutators, 23 Rescue source
occurrences and six exact legacy exceptions. An empty exception ledger
rejected all six. In a separate disposable copy, the real compiler-typed
Delivery receiver and a folded-constant writable CTE queued by real
`pgx.Batch` produced exactly two new violations; a neighboring row-locking
SELECT did not. No product behavior changes.

## Context and Orientation

[ADR 0014](../../adr/0014-backend-context-boundaries.md) and the
[physical inventory](../../../backend/internal/architecture/testdata/context-ownership.md)
assign `outbox_jobs`, `operator_tasks` and `case_response_observations` to
Rescue. Cases, Messaging and Media are its sub-capabilities.
Canonical SQL is in `backend/db/queries`. The test-only guard and its debt
ledger belong in `backend/internal/architecture`.

## Architecture

Associate each canonical writing query with its actual generated
`sqlc.Queries` method, using the compiler's Go type information. Scan static Go
SQL, including constants and batch input, and recognize INSERT, UPDATE and
DELETE inside writable CTEs. Scope each exception to a Go file and declared
function or receiver method, SQL source, direct usage, table, verb, normalized whole SQL
fingerprint and exact count. Non-matching or unused exceptions fail the test.

## Plan of Work

Write focused scanner, attribution and exact-debt negative fixtures first.
Run them on the new guard and inspect the real baseline. Add read-only verifier
mounts of the canonical queries, and document what the guard does not cover.

## Concrete Steps

1. Derive the initial ten generated mutators and enumerate the six remaining
   foreign write sites. Record the reason, retirement condition and behavior
   evidence for each.
2. Pin positive owner and exact-debt behavior and negative foreign generated,
   writable CTE, moved/changed/repeated and stale debt behavior.
3. Run native and exact committed Compose checks. Verify runtime artifacts are
   unchanged.

## Validation and Acceptance

Verified on macOS arm64, Go 1.27.3, and the disposable local Docker gate.

- The real source produced ten canonical mutators. Twenty generated and
  three direct Rescue occurrences passed, including the Messaging write.
  The one generated Delivery occurrence and five direct Erasure
  occurrences matched six exact debt rows, one occurrence per row.
- The fixtures failed against the empty guard and passed with the
  implementation. They cover generated methods vs. identical contract
  spellings, nested writable CTEs, direct vs. extracted use, scoped/count
  changes, stale debt, normalized whole statements and read-only controls.
  The separate exact-base source mutation produced exactly two violations
  without executing the statements.
- `GOTOOLCHAIN=go1.27.3 GOPROXY=off go test -count=1 ./...` in `backend/`
  passed in all 65 tested packages. `go test -race -count=1 -v ./internal/architecture`
  passed with the same settings. Runtime Go, SQL, generated code, migrations,
  the operation map and the physical inventory have no diff.
- `make pr-check` exited zero on verification commit `0795e23`: migrations,
  backend lint/tests, the 119-operation OpenAPI contract, generated SQL/admin
  wire parity and 44 admin tests. Both backend verifier services mounted the
  canonical query directory read-only. The disposable project used temporary
  RAM-backed scratch because Docker storage was constrained. Only this plan
  moves/changes on the final commit, which runs the same exact-head check.

No behavior-specific PostGIS integration, hosted or pilot run was needed
for this test-only guard. The Docker gate ran the migration checks.

## Risks and Mitigations

Static scanning does not certify all database effects. Keep dynamic SQL,
database-native writers, cascading effects, and deliberate shared reads
explicit in the architecture documentation. Guard production Go files for the
current build target, not test fixtures or all possible build tags.

## Idempotence and Recovery

The guard only reads local source. Revert this change without data migration.
When retiring a current write, delete its exception in the same change.

## Interfaces and Dependencies

No new runtime dependency or schema. Go standard-library type and syntax
inspection plus the existing Go toolchain. Backend verifier services mount
canonical SQL read-only.

## Artifacts and Notes

Verified base: `922cb9b7f1f5a7e8386408735aa8bf25c2ac960c` (#121).
