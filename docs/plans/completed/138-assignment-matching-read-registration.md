# ExecPlan 138: Register the two assignment matching reads

Status: Completed

## Purpose / Big Picture

Keep the scoped Staff candidate shortlist separate from the live Rescue
decision that authorizes an award. Register both existing PostgreSQL reads so
their roles and call sites cannot drift unnoticed.

## Non-Goals / Out of Scope

No new policy, alternate matcher, cache, query-plan rewrite, new endpoint,
projection or schema change, driver boundary, database split or new ownership
for other view consumers. No pilot or deployment.

## Progress

- [x] 2026-12-17: Trace the existing readers and select the scoped exception.
- [x] 2026-12-17: Register the original statements and exact adapter binding.
- [x] 2026-12-17: Match baseline and candidate local results; verify the native race checks.

## Surprises & Discoveries

The import inventory and existing write/projection guards do not register
these two reads. The Staff query also joins Participants profile display names.
The match view's availability column gates new work; current grants may
remain valid after a responder pauses, so these are not interchangeable.

## Decision Log

- 2026-12-17: Keep the Staff shortlist as one joint query in its existing
  Cases adapter and on its current staff transaction. Name the private SQL
  literal instead of changing generators or row handling.
- 2026-12-17: Keep the currently locked Rescue award query separate from
  discovery without introducing a second SQL matcher or claiming storage isolation.

## Outcomes & Retrospective

The registration failed for the old inline shortlist and passed after naming
its original 600 SQL bytes. It also detects changed ordering and extra
references. The generated award SQL, same transaction and argument order,
same scoped row mapping, and same SQL and schema files are preserved.

The five local PostGIS suites for onboarding, assignment, assignment policy,
messages and pair block passed on exact #161 and the candidate source. Both
runs had the same 40 named tests and subtests without skips. The existing
Staff scope, pagination, audited handoff and stale-candidate denial, and
mobile committed eligibility changes and single winning award were exercised.
Focused native architecture and race checks passed. The exact commit check
and review are separate merge gates.

## Context and Orientation

The two paths are `backend/internal/modules/cases/infrastructure/postgres/staff/case_reader.go`
(`Candidates`) and `backend/internal/modules/cases/infrastructure/postgres/assignment.go`
(`Eligible`, using `MayClaimCase`). Both read `responder_case_matches` defined by
`backend/db/migrations/0023_volunteer_onboarding.sql`. Staff retains scope,
version, cursors and audit. Rescue owns the case decision, reads the current
facts under the original locks and writes the winning assignment.

## Architecture

The registered shortlist is advisory for award, not public or cacheable. It
returns an ID and display name in the original scoped query and transaction.
The registered award lookup returns a boolean for the locked case and
responder. Continue treating notification delivery, media and current grants
as separate live consumers, not replacements for either read.

## Plan of Work

Name the raw shortlist statement without changing any byte passed to pgx.
Register the lookup bodies, consumer location and transaction-bearing binders.
Clarify the dependency bridge and ADR only for these paths.

## Concrete Steps

Add the focused guard first and observe the missing shortlist registration.
Extract the unchanged literal in the same adapter. Prove the guard, preserve
scope and row mapping and re-use the existing compiled API scenarios.

## Validation and Acceptance

Compare exact base and candidate with the same synthetic PostGIS onboarding
and assignment suites, including the existing Staff stale shortlist scenario
and mobile eligibility/concurrent claim scenarios. Run the targeted native
and race checks, format and diff checks and ordinary make pr-check on the
exact commit. No contract, schema or generated code changes.

## Risks and Mitigations

Do not conflate availability with continued entitlement or Staff read scope.
Do not change parameter order, lock order, pgx iteration, empty-list shape,
receipt or audit semantics. The bounded guard does not prove global SQL
ownership or independent stores.

## Idempotence and Recovery

The change moves one literal and adds documentation/tests; no data or receipts
are rewritten. Revert this one commit to restore the inline declaration.

## Interfaces and Dependencies

Existing Staff Candidates and Rescue Assignments interfaces are unchanged.
Only the same query string is named privately; its five positional arguments
and existing result/error handling remain unchanged.

## Artifacts and Notes

No device, real account, hosted process or pilot validation is implied.
