# ExecPlan 137: Bind the mobile claim profile lock to Participants

Status: Completed

## Purpose / Big Picture

Give Participants ownership of its profile-row lock when Rescue awards a mobile
SOS claim. Rescue still verifies eligibility and awards the case; the database
transaction and original user-facing outcomes do not change.

## Non-Goals / Out of Scope

No migration, generated SQL, matching-view rewrite, storage split, new public
port, lock-order change, Staff behavior, chat/block rewrite, cache, pilot or
deployment. Do not move the qualified shortlist or other matching consumers.

## Progress

- [x] 2026-12-17: Trace the claim and existing direct profile access on #160.
- [x] 2026-12-17: Move the row-lock adapter and verify owner and transaction guards.
- [x] 2026-12-17: Match base and candidate live routes; record the native race checks.

## Surprises & Discoveries

Cases already verifies current matching under a lock, while Staff already locks
candidate profiles through Participants. Only the mobile path calls the
generated profile-row query directly from the wrong owner. The existing
assignment suite covers a claim waiting for a committed suspension, and the
block suite covers racing claims and message sends.

## Decision Log

- 2026-12-17: Bind the owner callback to the same transaction, without passing
  profile data or deciding eligibility at the callback. A missing row is not a
  lock error and still goes through the existing claim decision.
- 2026-12-17: Keep the exact shared SQL and qualify the remaining cross-owner
  read in the architecture bridge. A shortlist is not grant authority.

## Outcomes & Retrospective

The original guard failed because Cases also called the Participants profile
query. It now passes with one Responders-owned call site. Native architecture,
application and adapter tests passed, including the caller transaction, no-row
and database-error checks, and a real Go race-detector run.

On clean #160 and the candidate source, the same five local PostGIS suites
passed: assignment, assignment policy, private messages, pair block and
responder verification. The two runs had identical 58 named test/subtest
passes, with no skips. The same missing-profile assertion ran in both fixtures.
The waiting claim observed the committed profile change, twenty contenders
produced one winner, and claim/send/block ordering, retries, rollback, and
Staff's current-eligibility behavior were unchanged. SQL, generated bindings,
routes, contracts and clients have no diff. Gates on the exact commit and
review remain separate before merge.

## Context and Orientation

The relevant paths are `backend/internal/modules/cases/application/command/assignment_change.go`,
`backend/internal/modules/cases/infrastructure/postgres/case_lock.go`,
`backend/internal/modules/responders/infrastructure/postgres/profile.go`,
`backend/internal/modules/participants/wiring/postgres/responder_profiles.go`,
`backend/internal/modules/rescue/wiring/postgres/mobile_cases.go` and
`backend/internal/app/api.go`. The current matching view is defined in migration
0023; the current assignment query reads it after the established locks.

## Architecture

The API supplies the Participants binder to Rescue's existing PostgreSQL
composition. The Cases assignment adapter binds the callback on its existing
transaction; the owner callback delegates to Responders' existing profile
lock. Only the mobile assignment work needs this dependency. No other operation
receives profile authority.

## Plan of Work

Remove the Cases-owned generated profile-query call. Bind the narrow callback
from the existing Participants assembly. Preserve the existing order of the
authentication/account lock, responder row, pair, and case/region locks.

## Concrete Steps

Prove the generated lock query has only its owning production reference, then
move the contact. Pin the composition to the correct owner, cover same-transaction
binding and missing-row/error behavior, and exercise the actual mobile and
staff entry points against isolated PostGIS.

## Validation and Acceptance

Compare targeted native and live suites against #160. Verify existing committed
suspension, single-winner claim, denied and missing profiles, retries, atomic
Staff review, and block/chat revocation, without adding duplicate fixtures.
Source guard, focused native race suite, diff check and make pr-check must pass.
No published contract, generated SQL, transaction semantics, or route changes.

## Risks and Mitigations

A second transaction could release the lock early or deadlock; bind on the
same transaction and check the original composition. Do not propagate row data
to Rescue or swallow real database errors. A failed or absent wiring dependency
must not create a claim bypass.

## Idempotence and Recovery

No data changes. Revert this wiring as one commit if needed. The original
request digest, replay ordering, events, notices and rollback remain intact.

## Interfaces and Dependencies

At PostgreSQL wiring, the owner callback takes a context, the existing caller
transaction, and a responder ID; it returns only an error.
It does not grant an award, run a cache or start another transaction.

## Artifacts and Notes

Only temporary synthetic Docker fixtures and native Go checks are in scope.
