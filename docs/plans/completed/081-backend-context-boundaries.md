# ExecPlan 081: Define backend context boundaries

Status: Completed

## Purpose / Big Picture

Define the coarse backend contexts, authoritative data owners and separation
constraints before moving implementation. The monolith retains its current
entrypoints, one Go module and one PostgreSQL/PostGIS deployment.

## Non-Goals / Out of Scope

No production Go changes, schema changes, API changes, deployments, pilot work
or new queues. No execution of the next refactor slice in this PR.

## Progress

- [x] 2026-12-15: Verify current main and isolate the branch.
- [x] 2026-12-15: Publish the target context map and record current exceptions.
- [x] 2026-12-15: Add a checked baseline for all 54 table declarations.
- [x] 2026-12-15: Verify native architecture/app tests, vet and whitespace.

## Surprises & Discoveries

The product spec's original named capability list is not a deployable service
map. Current cross-context SQL and single-transaction requirements survive any
change in names or package locations.

## Decision Log

- 2026-12-15: Keep release and behavior unchanged; start with evidence-backed
  boundaries and an inventory guard before moving writes or packages.

## Outcomes & Retrospective

Specification §11.2–11.3 and ADR 0014 record the target contexts. The only
Go change is an architecture test; existing runtime behavior and pilot gates
are unchanged. Container delivery evidence is recorded in the PR.

## Context and Orientation

See the product specification, especially sections 8.5, 11.2 and 13.4, and ADR
0006 and 0013 for today's package and transaction rules.

## Architecture

A context owns its decisions and writes. Use narrow typed Go calls for
cross-context requests, and preserve existing transaction participation.
Design separation explicitly without requiring separate infrastructure.

## Plan of Work

Record the target contexts, current physical capabilities, data inventory,
critical transactions and extraction blockers. Link the updated specification
and existing ADRs. Check the inventory against committed migration definitions.

## Concrete Steps

1. Agree the target map against current source and product scenarios.
2. Add the ADR, link it from the specification and standards, and add an
   architecture test for the ownership inventory.
3. Run local checks and complete this plan before PR review.

## Validation and Acceptance

Run `git diff --check` and the backend architecture and app tests. Exercise
missing, duplicate and orphaned owner entries in the architecture test as
appropriate. The diff must not change a production package or migration.

## Risks and Mitigations

An allowance for an existing read or shared transaction is not permission to
add a new one. The registry is evidence of a declared owner, not proof that
current SQL already follows it.

## Idempotence and Recovery

A rollback removes only the documentation and guard. No data changes or
runtime rollback steps.

## Interfaces and Dependencies

The test and lint Compose services mount migration declarations and the
checked inventory read-only; the application services are unchanged.
No new runtime interfaces in this PR. Preserve the current operation map,
external contracts, owner-specific rules and local PostGIS paths.

## Artifacts and Notes

Baseline: main at `3e5295a3cd53bad23752d7daa3409b58781303cf`.
Native Go 1.27.3 on macOS with `GOPROXY=off`: architecture and app tests
passed with `-count=1`, targeted vet passed, and `git diff --check` passed.
No production or pilot evidence was generated.
