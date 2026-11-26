# ASOS-033 — Load, failures and operational limits

Status: Completed. Depends on ASOS-032 and the local ASOS-029 flows. Physical
ASOS-029 verification remains a pilot gate.

## Purpose / Big Picture

Measure the pilot backend workload on a disposable Docker stack, check that
normal authorization and dispatch invariants hold under concurrent use, and
show bounded degradation and recovery when local dependencies fail.

## Non-Goals / Out of Scope

No public load targets, real credentials, traffic, accounts, notifications,
deployment, paid resources or store changes. Hosted provider acceptance, real
device polling and production VPS capacity need separate evidence.

## Progress

- [x] 2026-11-26: Confirmed the specification, isolation requirements and base.
- [x] 2026-11-26: Added and measured the pilot polling profile and intensive read stress profile.
- [x] 2026-11-26: Passed all eight local failure, recovery and feature-flag phases.
- [x] 2026-11-26: Recorded load evidence, operating actions and remaining pilot gates.

## Surprises & Discoveries

The local mobile scenarios and production topology already exist. Hosted
capacity and real provider faults still require separate evidence. The first
full-size local workload exposed SQL statement cancellations and HTTP 503s,
including on claim flows. The result led to query-plan investigation before
drawing a capacity conclusion. PostgreSQL expanded a single-case eligibility
check into roughly 500,000 rows. The case/actor and fenced event parameters now
bound those lookups. Migration 0022 keeps the notification eligibility checks
correlated to the current row. Existing permission predicates and transaction
boundaries are preserved.

## Decision Log

- 2026-11-26: Reuse the versioned PostGIS schema and actual backend HTTP routes.
  Keep load, failure actions and fixtures opt-in and isolated from developer data.
- 2026-11-26: Use local adapters and controlled dependency stops. Run performance
  measurement without parallel Docker drills. Document read and write thresholds,
  resource limits and provider-specific scope.
- 2026-11-26: Keep the stress profile as separate evidence. The default profile
  uses the current foreground polling cadences with the same write peak and
  identical latency targets.

## Outcomes & Retrospective

The default profile completed 300 writes, 170 reads and 300 outbox jobs within
the targets. A separate 20-client claim race produced one active assignment and
verified access revocation. The intensive read mix exceeded the two write p95
targets on the local host. Eight failure phases passed, including worker lease
recovery without a duplicate inbox entry. Hosted capacity, live dependencies
and physical-device acceptance remain open.

## Context and Orientation

Specification §16.3–6 and §17, with AC-03, AC-05, AC-07, AC-14/15 and AC-32/35
governing expected failure and integrity outcomes. ASOS-032 provides Docker
deployment configuration, worker readiness and privacy-safe metrics.

## Architecture

Keep fixture and probe code out of the serving binaries. Run against the
ordinary API/worker, PostGIS and local adapters in uniquely named Docker
projects. Treat all data as disposable and report only aggregates.

## Plan of Work

1. Seed and assert the prescribed dataset and run a paced HTTP workload with
   separate read and write latency and internal processing lag measurements.
2. Assert single active assignments, no public exposure of exact/private
   fields and continued access to core read surfaces during degraded operation.
3. Exercise local SMTP, database and worker failures and relevant budget flags.
4. Record resource use, outcomes, actions for operators and remaining gates.

## Concrete Steps

Run the local performance and failure commands from the repository root.
Validate that the Docker projects are isolated and remove only their own
resources. Inspect the resulting aggregate evidence and run relevant tests and
lint before review.

## Validation and Acceptance

Start with 10,000 cases, 1,000 open and 500 responder profiles. Exercise 50
synthetic clients and a 10-write-per-second peak. Compare read p95 with 700 ms,
create and claim p95 with 1 s and internal lag p95 with 10 s. Check concurrent
claim correctness, public projections, disabled providers, recovery of pending
work and truthful readiness during dependency failures. Record sample mix,
duration, CPU, memory, traffic and any target not met.

## Risks and Mitigations

Docker Desktop and the pilot VPS have different hardware and networking.
Report measured resources and benchmark limits. Keep authentication material
in disposable fixtures and exclude precise locations and raw responses from
reports. Fault switches affect only resources created by this run.

## Idempotence and Recovery

Use fresh disposable volumes and project names on repeat. Reuse existing
idempotency keys on ambiguous response checks and preserve worker leases where
ownership has not expired. Limit waits and clean up after success or failure.

## Interfaces and Dependencies

Existing Go, PostgreSQL/PostGIS, Docker Compose and development provider
adapters. No changes to the provider accounts or release settings.

## Artifacts and Notes

Run `make test-pilot-load` and `make test-pilot-failures`. The load harness is
in `backend/tests/load/` and migration 0022 updates the notification views.
See [performance evidence](../../test-evidence/performance.md),
[service incidents](../../runbooks/provider-failure.md) and
[credential rotation](../../runbooks/key-rotation.md).
