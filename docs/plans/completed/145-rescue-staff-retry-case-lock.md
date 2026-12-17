# ExecPlan 145: Rescue owns the Staff retry parent-case lock

Status: Completed

## Purpose / Big Picture

A Staff retry must recheck and lock its current parent case and region before
writing a job or using its old receipt. Rescue owns that case lock. Staff
retains scope, replay, receipt and audit, and the job owners stay unchanged.

## Non-Goals / Out of Scope

No new capability, SQL behavior, schema, generated file, public API, job
projection, lease policy, retry policy, dispatch or notification delivery.
No provider, deployment, pilot or device work.

## Progress

- [x] 2026-12-17: Trace the shared Delivery projection and the separate parent lock.
- [x] 2026-12-17: Relocate the exact parent lock to the existing bound Cases adapter.
- [x] 2026-12-17: Verify the paired live paths and native race checks on the prepared tree.

## Surprises & Discoveries

The retry query locks both the case and its service region. The report
review lock is different and is not reused. Case jobs and push jobs share
the same retry discovery and parent lock, but have different write owners.
Jobs without a case skip the lock.

## Decision Log

- 2026-12-17: Keep the same Delivery joined reads. Bind the independent
  parent lock through Staff's existing transaction-bound Cases adapter,
  without a new transaction, permission surface or duplicated SQL.

## Outcomes & Retrospective

The ownership guard failed on the old Delivery adapter and passed with
the exact same 174-byte statement in Rescue. The guard pins the executor,
scope inputs and current Staff transaction path. The Staff command's
precondition tests retained both lost-scope denial before replay and
the original caseless push path.

Both the exact reviewed #144 base tree and the candidate compiled the
local API and passed the same 50 named OperatorResponse and Notification
tests without skips. During the controlled late-audit test, PostgreSQL
showed the retry waiting for the case lock while another transaction
could still acquire the job row. The existing case and push retry,
lease expiry and recovery, scoped replay, rollback, and deadline checks
also passed. Native race checks passed. The base tree is rechecked against
the canonical merge before staging the final commit, and exact PR validation
and review are separate merge gates.

## Context and Orientation

The route calls `staff/application/jobs.go:requeueJob`. Delivery's
`notifications/infrastructure/postgres/staff/jobs.go` currently contains
the parent lock as well as the job reads. Rescue already owns the case job
write. Delivery owns the push job write. The current Staff binding already
exposes the case adapter on the same transaction.

## Architecture

Keep the order: current Staff access, scoped source discovery, case/region
share lock if case-linked, receipt check, the selected owner write, current
projection, receipt and audit. Retain nullable case behavior and error
precedence. Do not alter a replay's current read or use a stale job projection.

## Plan of Work

Capture the exact SQL and existing adapter mapping. Move the lock to the
Cases Staff adapter and give Staff operations only that forwarding method.

## Concrete Steps

Verify current owner and through-transaction lock order. Pin the query,
executor, scan and bound transaction. In the existing synthetic retry
fixture hold the case and observe the request waiting while the job row
remains available to another transaction. Preserve late-audit rollback.

## Validation and Acceptance

Use the same isolated Staff job retry and notification lease suites on
exact base and candidate. Preserve both outbox and push retry, live grants,
lease fencing, case/deadline scope, unchanged job fields, current replay and
failure rollback. Verify native architecture and race checks and ordinary
make pr-check at the exact commit using explicit PR_BASE after prior merges.

## Risks and Mitigations

The original case and region row locks still precede any job write and
span receipt/audit. A lost scope is denied before replay. No fresh attempt
may rewrite the job meaning, expiry or dispatch generation.

## Idempotence and Recovery

Keep request digests, replay identifiers and the SQL. Reverting this code
does not require restoring data or migrating receipts.

## Interfaces and Dependencies

Use the current Staff Cases binding and caller transaction. The owner
receives the existing scope flags and case ID and returns only a region ID.

## Artifacts and Notes

Local disposable PostGIS, API, Staff UI and Mailpit only. No external
notification provider or production behavior is exercised.
