# ExecPlan 121: Assemble responder profiles under Participants

Status: Completed

## Purpose / Big Picture

Move one existing responder-profile composition into direct Participants
wiring. Preserve the one module shared by mobile registration and Staff
review, without a facade, new service, or new route.

## Non-Goals / Out of Scope

No eligibility SQL, account data, authorization, Staff scope, transaction,
schema, deployment, provider, signed pilot or database separation change.

## Progress

- [x] 2026-12-16: Verify exact #144 through the compiled local API.
- [x] 2026-12-16: Delegate only existing responder construction to Participants.
- [x] 2026-12-16: Verify native/race and identical actual API fixtures on the candidate.

## Surprises & Discoveries

The existing module supplies a Staff-transaction binder and mobile handler
registration at separate startup points. Returning a pgx-bearing binder
as a result would violate the existing layer guard. Preserve the concrete
existing module and its driver-free registration method value; the
existing Staff Bind stays unchanged at the call site.

## Decision Log

- 2026-12-16: Use the existing bound methods, not a new facade. Keep Rescue,
  Geo and Delivery implementations outside Participants and inject their
  existing transaction-bound contracts.

## Outcomes & Retrospective

The same Responders module now comes from direct Participants wiring and
supplies the same Staff Bind and mobile registration in their original
startup positions. Both compiled APIs passed five real suites, including
mobile creation/proposed vs effective coverage, scoped verification and
replay, incompatible assignment/grant release and late audit rollback.
Profile, case, assignment, event and outbox xmin remained unchanged after
the failure. The remaining local architecture gate does not open driver
results or permit concrete foreign implementations.

## Context and Orientation

[Context bridge](../../backend-context-bridge.md) specifies the Participants
candidate. Exact base #144 is 1f5945a545ab82bad5df2d186a9f1943bbf46b98.

## Architecture

Participants wiring constructs one existing Responders module. The app
passes the same pool, key and concrete binding functions. Staff continues
to own scope, elevated checks, receipt and audit in its original transaction.

## Plan of Work

Run the existing mobile/Staff scenarios on the exact baseline, enhance the
late rollback proof, then bind the same module and rerun exact binary tests.

## Concrete Steps

1. Verify application, proposals, effective area, Staff decisions, replay and
   incompatible assignment handoff on #144.
2. Delegate one constructor, and preserve both bound methods at their old
   app positions.
3. Check an exact import/constructor delta and binary parity.

## Validation and Acceptance

Actual local synthetic PostGIS API suites, native/race, archived read-only
runtime byte comparison and exact committed make pr-check.

## Risks and Mitigations

The integration witness tests both surfaces together. No foreign concrete
root may join the new Participants assembly or bypass Staff review.

## Idempotence and Recovery

Existing receipts, late rollback and authorization on replay remain.
Code-only revert; no migration, replay-state repair or provider work.

## Interfaces and Dependencies

Existing profile module and typed binding methods only.

## Artifacts and Notes

Exact #144 and final candidate actual read-only Linux arm64 API/worker
passed TestResponderVerificationIntegration, TestVolunteerOnboardingIntegration,
TestCaseAssignmentIntegration, TestCaseAssignmentPolicyIntegration and
TestCaseMessagesIntegration against disposable PostGIS and Mailpit. Native
Go 1.27.3/macOS arm64 passed 67 packages, focused race passed six. The import
baseline records 121 edges (+6 deliberate), with the original concrete
Staff Bind untouched. Only assembly and real witnesses changed. Archived
binary comparison and exact committed make pr-check are local delivery
gates, not provider, signed pilot, hosted or deploy evidence.
