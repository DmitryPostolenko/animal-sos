# Execution Plans for Animal SOS

An ExecPlan is a resumable plan for one change. It describes the observable result,
files, contract, checks and constraints for a developer without the chat history.
The specification remains the product source of truth; this file governs the process.

## When a plan is required

An ExecPlan is required for a vertical flow, database schema, API or access rules,
a state machine, mobile or native wiring, integrations, payments, data deletion,
infrastructure or a significant architecture change. For a typo or mechanical
change, a defined scope and an appropriate check are enough.

docs/implementation-plan.md is the shared ASOS backlog. It does not replace the
selected task's ExecPlan. Write a short plan before starting implementation.

## Location and lifecycle

- Active: docs/plans/active/NNN-short-name.md.
- Completed: docs/plans/completed/NNN-short-name.md.
- Status: Active | Completed | Blocked | Superseded.
- Move a completed plan after implementation and proof of its acceptance criteria.
- An open mandatory check means the task is incomplete. Do not turn a documented blocker into a pass.
- If an independent part is complete, report it separately from what remains.
- A superseded plan links to its replacement and preserves its history.
- One PR implements one ExecPlan. Do not execute other plans along the way.

## Sources and decisions

Keep user instructions, the specification, standards, the selected ExecPlan and
executable artifacts consistent. If they conflict, record the decision and update
the affected source in the same change. Distinguish planned files from existing files.

Defaults [D] may be used. Record a significant stack or behavior change in an ADR.
Release gates [G] require actual input or evidence. Refer to INV/FR/AC in plans
without copying the entire specification.

## Required sections

Every ExecPlan contains the following headings, even if a section is brief:

1. Purpose / Big Picture
2. Non-Goals / Out of Scope
3. Progress
4. Surprises & Discoveries
5. Decision Log
6. Outcomes & Retrospective
7. Context and Orientation
8. Architecture
9. Plan of Work
10. Concrete Steps
11. Validation and Acceptance
12. Risks and Mitigations
13. Idempotence and Recovery
14. Interfaces and Dependencies
15. Artifacts and Notes

## Content requirements

Progress is a checklist with dates for material checkpoints. The Decision Log
records the decision, rationale and date. Outcomes separate completed work from
remaining work. Use repository-relative file paths and explicitly mark planned paths.

A milestone describes behavior and how to reproduce it. Include:

- ASOS dependencies and external access requirements;
- routes, DTOs, migrations and access rules;
- negative scenarios and concurrent operations where relevant;
- unit, integration, device and operational evidence appropriate to the change;
- explicit non-goals and limits of any temporary dev adapter.

For SOS transitions, describe allowed roles, expected version, idempotency,
assignment, access revocation, and event/outbox atomicity. For payments, describe
how purchase evidence is verified and how rescue stays independent.

## Commands and evidence

Commands must exist in the current tree. Before choosing a toolchain, describe
the required check in prose; do not present an invented Makefile or Gradle target
as verified. For documentation, git diff --check is currently available.
Add product commands with executable configuration and update docs/standards/testing.md.

Record the environment, head and working tree state, command, result and limits.
On failure, include a short excerpt, cause, relation to the change and next step.
Do not include credentials, user data, signed URLs or large logs.

## Git and integration

Create the feature branch from current main or a branch specified by the user.
Preserve unrelated changes. Use conventional commit subjects and PR titles
without tool names. Direct pushes to main are prohibited in the normal workflow;
the one-time English history cleanup authorized by the owner on 2026-11-06 is
documented in ExecPlan 005.

When using exec-plan-to-merge, preserve its bounded review, self-review at the
current head and required delayed checks. A CI file does not prove a successful
run. A build does not replace device or store acceptance.

## Definition of Done

The promised behavior is observable, the contract and data agree, checks have
run, negative scenarios are covered according to risk, and evidence and progress
are current. Clearly identify remaining release gates. Moving a plan to
completed does not authorize production deployment, store submission or real
notifications.

The documentation bootstrap did not fully implement ASOS-001. The environment
audit was completed separately in ExecPlan 002; see docs/progress.md for the
current stage.
