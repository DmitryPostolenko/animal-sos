# ExecPlan 141: Bind the report case region lock to Rescue

Status: Completed

## Purpose / Big Picture

Rescue owns the current case-region row lock used by report review. Staff
still makes the scoped authorization decision and records the receipt and
audit; Moderation still owns the report row, decision and notice.

## Non-Goals / Out of Scope

No change to case blocking, report intake, adjudication, appeals, manual
reply, notification delivery, joined scope reads, query semantics, generated
SQL, schema, public API, deployment or pilot. Do not add a second transaction
or substitute a previously read region for the existing lock.

## Progress

- [x] 2026-12-17: Trace the report-row lock, case-region recheck and retry on #164.
- [x] 2026-12-17: Prove the original lock and transfer it without changing transaction order.
- [x] 2026-12-17: Compare paired local behavior and run the focused native race checks.

## Surprises & Discoveries

Moderation already performs the decision and notice, but its Staff adapter
also executes a separate Rescue case row lock. The preceding joined read
locks only the report. If the case region moves between those statements,
the later case lock must recheck it before replay.

## Decision Log

- 2026-12-17: Give only the standalone case-region lock to Rescue. Reuse
  the current Staff-to-Cases binding, the original scoped query and its
  original transaction. Keep the joined report projections in place.

## Outcomes & Retrospective

The ownership guard failed on the old revision and now passes with a
Rescue-owned copy of the same 106 raw SQL bytes. The binding guard checks
the selector, parameter and scan order, and Staff's existing transaction
binder. The Staff unit test confirms report lock, case-region lock, and
receipt lookup in that order, and no receipt lookup on an audited denial.

Both the base and candidate built API/Admin and passed the same 54 named
tests and subtests without skips on local synthetic PostgreSQL/PostGIS:
report review, moderation actions, pair blocking and case messages. A real
in-flight region change held the case while the same-key decision waited;
the review then denied the receipt after the move without altering the
existing decision, notice, receipt or success audit. Existing audit rollback,
appeals, manual replies, and block/claim/message races also passed. Native
and real race checks are green. Exact commit validation and review are
separate merge gates.

## Context and Orientation

The call path is Staff's `application/reports.go:lockReport` and Moderation's
`infrastructure/postgres/staff/reports.go`. Rescue's existing scoped Case
Access adapter and Staff's current work transaction are the new binding.
Pair-block's owner, transaction and immediate effects are unchanged.

## Architecture

Staff locks the report through Moderation first, using the original scoped
joined read. When a case ID is present, it asks Rescue for the current region
using the same transaction and allowed Staff regions. Keep the later
scope denial, step-up, replay, decision, receipt and audit order unchanged.

## Plan of Work

Move the exact case row lock and scanning logic into the Cases adapter. Keep
only a narrow review-facing forwarding method on the Staff work interface.
Prove the scope recheck while a synthetic region change holds the case row
and run the same existing decision and blocker suites before/after.

## Concrete Steps

Add the ownership witness and observe the original failure. Move the
statement unchanged; pin owner and scope/argument ordering. Check no-case and
failure semantics, old replay, late rollback and current grant behavior.

## Validation and Acceptance

Compare the compiled API and PostGIS report and moderation actions and
pair-block and message suites. Verify the ordinary region-change race,
existing replay and rollback; run focused native race, diff and make pr-check
on the exact commit. No migration, generated file, public contract or product
transition may change.

## Risks and Mitigations

The report lock must precede the case-region lock. An unauthorized region
must still surface as the same audited not-found before replay, with no
decision or receipt changes. Keep the exact query, arguments, scanner and
error mapping, including a missing row.

## Idempotence and Recovery

Existing request digests and report receipts are not rewritten. Same-key
replay keeps checking the current region; revert the one code-only slice
without data changes.

## Interfaces and Dependencies

Use the existing bound Cases adapter. Staff passes the case identifier and
its existing scope flags/ranges, gets back only the current region, and
continues to own authorization and audit. No cross-module concrete imports.

## Artifacts and Notes

Only disposable synthetic PostGIS, API, Admin, and Mailpit are used. No
deployment, provider or device is validated.
