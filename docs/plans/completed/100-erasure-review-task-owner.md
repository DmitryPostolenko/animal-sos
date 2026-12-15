# ExecPlan 100: Route the erasure review task to Rescue

Status: Completed

## Purpose / Big Picture

Rescue owns creating the operator review task for an open case that Erasure
hides at intake. Staff requests, account-owned cases and serializable ledger
recovery still run the operation in their original transaction.

## Non-Goals / Out of Scope

Do not change SQL, open-case eligibility, ordering, existing task resolution,
handoff, cleanup, the mixed operator signal, staff authorization/replay, wire,
schema, provider, deployment, or ASOS-078/079 behavior.

## Progress

- [x] 2026-12-15: Verify and isolate #123.
- [x] 2026-12-15: Characterize assigned, closed, and duplicate task behavior on #123.
- [x] 2026-12-15: Move the exact INSERT and retire one guard exception.
- [x] 2026-12-15: Verify the exact committed checks.

## Surprises & Discoveries

The old function is named closeTasks but only inserts a review task. Releasing
an assignee advances the case's dispatch generation before the task is created.
Hiding an unassigned case at the same generation can resolve an existing
review row before the duplicate INSERT sees its conflict.

## Decision Log

- 2026-12-15: Extend the already transaction-bound Cases ErasureJobs contract
  with the one review-task operation. Keep the existing locked Open guard in
  intake. Do not move the case visibility trigger.

## Outcomes & Retrospective

Cases now queues the existing review task through the original Erasure
transaction. The writer guard moved from 24 Rescue writes and five exact
exceptions to 25 and four. The three real suites passed both before and
after the transfer, including late rollback, no closed-case INSERT and
the actual same-generation conflict.

## Context and Orientation

[ADR 0014](../../adr/0014-backend-context-boundaries.md) assigns operator
tasks to Rescue. The previous
[erasure outbox slice](099-erasure-case-outbox-retirement.md)
established the Cases binding on every Erasure unit's transaction.

## Architecture

After the existing case access update, the locked Open branch calls the
Cases writer before media, inbox and case-outbox retirement. Its INSERT
selects the current case region and generation, uses the same PostgreSQL
clock, and leaves bare ON CONFLICT DO NOTHING unchanged. No new transaction
or results are introduced.

## Plan of Work

Add characterization to the existing three disposable suites, run it on
exact #123 before any production edit, then move the INSERT. Rerun the
same suites, writer check, native tests and the committed gate.

## Concrete Steps

1. Require the assigned case's physical review row at the post-release
   generation in the existing late journal fault; compare complete rollback
   and no durable record before the same request succeeds once.
2. Witness that a genuinely closed case does not attempt the INSERT.
   On an open unassigned case, preseed a task at the unchanged generation,
   witness a real conflicting INSERT, and verify the original row ID, due
   time and resolution survive the duplicate and replay.
3. Verify authored-case intake and serializable recovery use the same port.
   Move the exact statement and delete only its guard registration.

## Validation and Acceptance

Verified on macOS arm64 with Go 1.27.3 and disposable PostGIS 18/3.6.

- `TestStaffDeletionIntegration` passed against exact #123 with only the
  characterization tests and against the candidate. A non-transactional
  witness only fired after the one physical review row was open in the
  current region and post-release generation, with assignment, outbox and
  Staff effects in the same transaction. The journal INSERT fault rolled
  back all rows before file creation. Same-key retry created one review
  with a database-clock deadline and one file; replay changed neither.
- The closed case was actually cancelled by its reporter, then a fresh
  Staff delete succeeded with zero task INSERT attempts. The unassigned
  open case retained its generation; a non-transactional BEFORE INSERT
  witness saw one conflicting write attempt. The existing hide trigger
  resolved the preseeded task; ON CONFLICT DO NOTHING preserved its ID,
  due time and resolution. The same-key replay made no second attempt.
- `TestDeletionCleanupIntegration` and `TestReplayRestoredSnapshot`
  passed in separate migrated disposable databases on both revisions.
  They verified the physical review for an authored case and a recovered
  case. Recovery reads the current region and generation, and repeated
  ledger replay preserves the first recovered due time.
- The Staff API and worker used read-only exact Linux arm64 binaries.
  The separate read-only test mount observed no file after rollback and
  one on success/replay. Synthetic journal and database used bounded
  scratch tmpfs; this is not a crash or host-restart durability test.
- Native `GOTOOLCHAIN=go1.27.3 GOPROXY=off go test -count=1 ./...` passed
  all 65 tested packages. Race checks passed for architecture, app, Cases
  persistence, Erasure and unit of work. The raw INSERT, original binder,
  outbox writer, handoff, application flow, cleanup SQL, schema and
  remaining four exact ledger entries were verified unchanged.

Committed `make pr-check` passed on `dd536a9`: migrations, backend lint
and tests, the 119-operation OpenAPI contract, generated SQL/admin wire
parity and 44 admin tests. Only this plan is moved and completed on the
final commit, which repeats the exact-head gate. No data from a live
environment, providers, deployment or pilot execution was used.

## Risks and Mitigations

The new adapter must use the original transaction and the post-release Case
row without introducing a read or copying the pre-release generation into
its input. A resolved preseeded task must not reopen. A failed database
journal INSERT still occurs before the external journal file.

## Idempotence and Recovery

The same request receipt and journal replay logic remain in place. No data
migration or repair is needed to revert the source change.

## Interfaces and Dependencies

Extend the existing Cases ErasureJobs port with one method accepting the
case ID. Do not change its binder, dependencies or wire contract.

## Artifacts and Notes

Verified base: `2d08a40900ab7dd723a9c10c1215a8e36a5f0b8f` (#123).
