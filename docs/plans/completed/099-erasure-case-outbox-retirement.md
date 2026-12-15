# ExecPlan 099: Route deletion-intake job retirement to Rescue

Status: Completed

## Purpose / Big Picture

Rescue owns retiring its case-outbox jobs when Erasure hides a case at
intake. A staff case deletion, an account's authored-case intake and
serializable journal recovery still use the transaction that opened the case
operation.

## Non-Goals / Out of Scope

Do not change request, replay, lock or file ordering, SQL, wire behavior,
migrations, deliveries, worker lease policy, cleanup batches, inbox clearance,
operator review tasks, provider/pilot settings or ASOS-078/079.

## Progress

- [x] 2026-12-15: Verify and isolate #122.
- [x] 2026-12-15: Characterize actual rollback and all caller paths on #122.
- [x] 2026-12-15: Move the one writer and remove its one guard exception.
- [x] 2026-12-15: Verify exact committed checks.

## Surprises & Discoveries

Staff creates the case receipt and audit before calling intake. Intake writes
the database journal row before writing its durable file. A fault on the
journal INSERT can witness both prior Staff writes and the superseded lease
before any journal file is written.

## Decision Log

- 2026-12-15: Preserve the standalone UPDATE and logical order. Bind a
  narrow Rescue retirement port to the Erasure unit's existing transaction.

## Outcomes & Retrospective

The same transaction-bound UPDATE is owned by Cases. The ownership guard
now sees 24 Rescue writes and five exact foreign writes, from 23 and six.
The Staff, account-intake and recovery suites passed on #122 and on the
candidate. On Staff rollback, no journal row or file survived and the
original lease and inbox were restored; retry and replay left one
request and journal record.

## Context and Orientation

[ADR 0014](../../adr/0014-backend-context-boundaries.md) assigns case outbox
ownership to Rescue. `deletion/internal/infrastructure/postgres` owns the
current intake sequence and the order of journal persistence. `Unit.Store`
is shared by Staff, mobile/worker composition and recovery.

## Architecture

Keep Erasure's case, media, task and inbox writes in order. After inbox
clearance, invoke a transaction-bound Cases adapter with only the case ID.
Move the existing UPDATE FROM case_events exactly, with no new transaction,
results or policy. Remove only the matching exception from the test's ledger.

## Plan of Work

Prove the existing behavior against #122, move the write, rerun the same
disposable PostGIS suites, and verify the ownership guard and committed gate.

## Concrete Steps

1. In the Staff case deletion test, hold a real message lease, create real
   delivered inbox and job siblings, then inject a targeted failure just before
   the database journal INSERT. Use a non-transactional witness only after the
   earlier writes are visible. Check complete rollback and same-key recovery.
2. Assert account-owned case intake and serializable recovery retire an
   existing case job in their real tests. Preserve done and unrelated jobs.
3. Transfer the identical statement and transaction dependency, remove one
   exception and run Go, race, architecture and exact PR checks.

## Validation and Acceptance

Verified on macOS arm64 with Go 1.27.3 and disposable PostGIS 18/3.6:

- Exact #122 with only characterization tests and the candidate passed
  `TestStaffDeletionIntegration` with the exact Linux API and worker
  mounted read-only. The injected database journal fault only fired once
  the released assignment, hidden case, cleared inbox, task, job
  supersession and matching prior Staff receipt/audit were visible. It
  preserved the original full lease and all prior rows after 503. Same-key
  retry retired pending/leased/failed work, including freshly created case
  jobs, without changing done, already superseded or other-case rows. The
  original lease and same-key replay could not recreate delivery effects.
- The Staff test also observed the scratch encrypted journal through a
  separate read-only mount: no record after failure and one matching
  record after successful retry and replay. The first run hit a full
  Docker VM volume when retry attempted the file write. A bounded 16 MiB
  scratch tmpfs with explicit UID/mode fixed both read/write mounts;
  the evidence checks application file publication, not host or database
  restart durability. No production Compose configuration changed.
- `TestDeletionCleanupIntegration` proved the account's authored case
  supersedes its pending job before later cleanup.
  `TestReplayRestoredSnapshot` proved serializable recovery clears a
  restored case's original lease and preserves attempts across replay.
  The fixture needed an explicit UUID cast before constructing its text
  dedup key; the corrected fixture passed on baseline and candidate.
- `GOTOOLCHAIN=go1.27.3 GOPROXY=off go test -count=1 ./...` in `backend/`
  passed 65 tested packages. Architecture, app, Cases persistence,
  Erasure and unit-of-work targeted race checks passed. Exact raw SQL,
  cleanup batches, schema, generated code and guard implementation match
  #122. The original five other ledger entries are byte-identical.

The committed `make pr-check` passed on `f127176`: migrations, backend
lint and tests, the 119-operation OpenAPI contract, generated SQL/admin
wire parity and 44 admin tests. The final commit only moves and completes
this plan and repeats the exact-head gate. All data and journal files
were synthetic. Push/providers, hosted release and pilot were off.

## Risks and Mitigations

Do not create a separate pool mutation, retire another case's job or write
a file on a failed database journal INSERT. Do not reuse this exception for
cleanup or the mixed signal. Keep synthetic controls scoped to their scratch
database and do not log credentials or private payloads.

## Idempotence and Recovery

No data migration. Existing Staff replay, durable journal identity and
serializable replay remain unchanged. A source revert needs no data repair.

## Interfaces and Dependencies

One narrow bound Cases job-retirement port. No new runtime package.

## Artifacts and Notes

Verified base: `df71e7ac73e4750b43a6b71d334ff293bda282d5` (#122).
