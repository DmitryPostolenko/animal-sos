# ExecPlan 128: Keep workload metrics owned by the app without nested internal

Status: Completed

## Purpose / Big Picture

Drop the redundant internal directory under app without widening access to
the PostgreSQL workload checks. Only app composition may call this adapter.

## Non-Goals / Out of Scope

Do not change any module, query, metric, scan order, readiness probe, worker
role, transaction policy, schema, API or deployment.

## Progress

- [x] 2026-12-16: Locate the sole app adapter and its boundary checks on main.
- [x] 2026-12-16: Move both files unchanged and verify app-only ownership.
- [x] 2026-12-16: Compare baseline and candidate through the API and worker.

## Surprises & Discoveries

The current import restriction comes from Go's second internal directory.
A direct app-owned path needs an explicit repository import guard.

## Decision Log

- 2026-12-16: Use app/workload/postgres. The query combines operational
  counters from several capabilities; it is not a shared database API or a
  capability's business query.

## Outcomes & Retrospective

The app has no nested internal. The workload query and scan test are
byte-for-byte unchanged. Eight legacy module internals remain outside this plan.

## Context and Orientation

Baseline 71c3364 (PR #151), ADR 0014 and the architecture standards. The
worker emits workload metrics; both the API and worker emit pool metrics.

## Architecture

Only internal/app may import the adapter. Keep raw SQL and pgx scan details
there, returning typed counters. No platform or module imports the adapter.

## Plan of Work

Observe the worker in an isolated baseline environment. Add a guard over
backend Go imports and negative cases, then move both files with unchanged
content and update links.

## Concrete Steps

Run the architecture and app tests with their existing runner. Compare the
two Git blobs and the app wiring. Start the real Compose API and worker on a
fresh local PostGIS database and verify the readiness and metrics output.
Run make pr-check on the committed candidate.

## Validation and Acceptance

The baseline and the candidate have the same readiness and role-specific
metrics. Positively verify the new app import and reject consumers outside
app, misplaced adapters and exported driver results. Existing scan failure
test still returns no partial counters.

## Risks and Mitigations

Guard actual imports, including aliases and test sources, rather than a
directory naming convention. Do not copy the query for validation.

## Idempotence and Recovery

The path-only move is reversible without migrations or retained state.

## Interfaces and Dependencies

Keep the existing pgx pool, typed result, logging and probe configuration.

## Artifacts and Notes

Native app and architecture tests passed on macOS arm64, Go 1.27.3, both
normally and with the race detector. The boundary rejected the original
nested package before the move and rejected extra aliased imports from
a platform source file and a Rescue test in a separate snapshot.

The baseline and the candidate both started the local Compose API and
worker on fresh isolated PostGIS, reported healthy and ready, and logged
database pool metrics for both roles. Exactly the worker logged all nine
zero workload counters on empty state; the results match. The existing
scan test verifies the nine-field order and rejects partial reads.
No real provider, pilot, deployment or workload performance was tested.
The committed PR check and review are separate merge gates.
