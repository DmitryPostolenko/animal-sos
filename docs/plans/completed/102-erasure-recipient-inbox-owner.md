# ExecPlan 102: Route recipient inbox erasure to Delivery

Status: Completed

## Purpose / Big Picture

Delivery owns clearing all inbox rows for an account when Erasure starts
account intake. The existing foreign-key cascade removes only push jobs
attached to those rows. Another recipient's rows on the same case remain.

## Non-Goals / Out of Scope

Do not move case-scoped clearance, account marking, grant revocation,
cleanup SQL, mixed CTEs, push or lease policy, routes, schema, deployment
or ASOS-078/079. Keep the 25 Rescue sites and four debt rows unchanged.

## Progress

- [x] 2026-12-15: Verify and isolate #125.
- [x] 2026-12-15: Characterize the real recipient delete and late rollback on #125.
- [x] 2026-12-15: Transfer the same DELETE through the existing bound Delivery port.
- [x] 2026-12-15: Verify exact committed checks.

## Surprises & Discoveries

For case erasure the device remains active; account marking already revokes
the mobile family and disables the target device. A nil Push Target after
account intake is therefore not evidence of a physical inbox/Push cascade.
The worker can mirror auxiliary privacy records, so verify the main file by
its own durable record ID, not by counting the entire journal directory.

## Decision Log

- 2026-12-15: Use the existing Delivery inbox adapter with one additional
  recipient-scope operation. Keep markAccount, clearInbox and revokeGrants
  in their existing order in the original Erasure transaction.

## Outcomes & Retrospective

Delivery owns the unchanged recipient-scope DELETE through the existing
Erasure binder. The case-scope DELETE, account marking, grant revocation and
four known foreign Rescue writes are unchanged. The three real suites passed
on #125 and the candidate.

## Context and Orientation

[ADR 0014](../../adr/0014-backend-context-boundaries.md) assigns inbox and
outbound push data to Delivery. The previous
[case-inbox slice](101-erasure-case-inbox-owner.md) established
the existing bound Delivery adapter. The target in the new Staff fixture
is strictly an assignee, not a case author.

## Architecture

Issue the unchanged DELETE by recipient ID after account marking, before
revoking staff grants, in the original intake transaction for Staff and
recovery. Leave the existing case-scoped operation and account/assignment
triggers unchanged. PostgreSQL still cascades dependent push rows.

## Plan of Work

Prove account scope and rollback on the exact base using real disposable
PostGIS, Staff API, authenticated synthetic devices and a real push lease.
Transfer the SQL, rerun the same cohorts and verify exact-commit evidence.

## Concrete Steps

1. Hold a target inbox's push lease. Keep another target case-less notice
   and push child, plus a Reporter notice and push child on that same case.
2. Make the DB main journal INSERT fail only after the mark, release,
   physical cascades, active binding disable and grant revocation. Verify
   full rollback, current lease/token/session authorization and no main file.
3. Retry the same key, verify one main receipt/record and device revision
   increment, with Reporter rows intact. Check account and serializable
   recovery. Transfer the exact DELETE and run the committed gate.

## Validation and Acceptance

Verified on macOS arm64 with Go 1.27.3 and disposable PostGIS 18/3.6.

- Exact #125 with only characterization and the candidate passed
  `TestStaffDeletionIntegration` with the exact Linux API and worker
  mounted read-only. The assignee authored no case. A real installed
  device received two inbox/Push pairs, one case-linked and one case-less;
  the actual case job held a Push lease without calling a provider. A
  separate Reporter installation had physical inbox/push rows on the
  same case.
- The late main journal error only fired after case release, account
  marking, family and grant revocation, one device revision change, the
  two target cascades and a matching Staff receipt/audit. Rollback restored
  the original full account/inbox/lease rows and live target. The scratch
  key verified the original synthetic token, the existing mobile session
  could still authenticate, and no main file had appeared.
- Same-key retry removed both target pairs, disabled the target exactly once,
  and kept the Reporter inbox, push child and unrelated installation rows
  unchanged in physical checks. Replay and late UNREGISTERED completion
  did not change that outcome. One main SQL receipt/record and the matching
  immutable scratch file were checked by ID; other journal records were
  not counted as duplicates.
- `TestDeletionCleanupIntegration` and `TestReplayRestoredSnapshot`
  passed in separate migrated databases, proving recipient-only inbox
  clearance in account intake and recovery while another recipient's
  rows survive. The test mounts are synthetic, not a crash or restart
  durability test.
- Native `GOTOOLCHAIN=go1.27.3 GOPROXY=off go test -count=1 ./...`
  passed all 65 tested packages. Focused architecture, app, Delivery,
  Erasure and unit-of-work race passed. Exact raw SQL, case writer,
  original bindings, cleanup, Push, Cases and all four ledger rows were
  compared to #125; the guard still reports 25 Rescue sites and four
  foreign sites.

Committed `make pr-check` passed on `a954a53`: migrations, backend lint
and tests, the 119-operation OpenAPI contract, generated SQL/admin wire parity,
and 44 admin tests. Only this completed plan moves or changes on the final
commit, which repeats the exact-head gate. No real account, provider, hosted
deployment or pilot was used.

## Risks and Mitigations

Do not substitute case filtering for recipient filtering or infer row
absence from guard-driven target invisibility. Keep the original staff
transaction, triggers and main journal file order. Use no live provider
or account data.

## Idempotence and Recovery

Same-key replay and serializable recovery retain existing behavior. No
migration or data repair is necessary to revert this source move.

## Interfaces and Dependencies

Extend the existing bound Delivery inbox interface with one method that
accepts a recipient ID. No new dependency, binder or wire contract.

## Artifacts and Notes

Verified base: `7a2bdcb3174fb5d7004f5f3a1bb1c22e3e180942` (#125).
