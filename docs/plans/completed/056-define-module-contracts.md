# ASOS-059 — Architecture and module contracts

Status: Completed

## Purpose / Big Picture

Make the migration from mixed capability packages to explicit module boundaries measurable. Specify which dependencies and behavior tests are required for completion.

## Non-Goals / Out of Scope

Preserve product behavior, access policy, wire contracts, database schema and
mobile clients. No hosted jobs, external keys or delivery to real providers.

## Progress

- [x] 2026-12-12 — Check the starting revision, constraints and verification scope.
- [x] 2026-12-12 — Define the package rules, measure the current exceptions and enforce the limits locally.
- [x] 2026-12-12 — Validate the result and record evidence.

## Surprises & Discoveries

The current file check permits a Gin method to share a receiver with database methods in a second file.

## Decision Log

2026-12-12 — Check dependencies at package level and restrict old code separately. New modules have no allowance for database types in their transport or business layers.

## Outcomes & Retrospective

The Go parser measured 50 files importing Gin and 100 importing database dependencies at the old package roots. The private PostgreSQL adapters expose 140 direct pgx row results. Docker backend-lint and test-backend passed, including the helper dependency and aliased driver examples. These are migration gates. No production capability has moved in this plan.

## Context and Orientation

Depends on ASOS-058. See [architecture](../../standards/architecture.md)
and [testing](../../standards/testing.md). The current guard is backend/internal/architecture. ADR 0006 will define the target and the backlog will track migration stages.

## Architecture

Keep command and query handlers independent of HTTP and PostgreSQL. Compose explicit contracts and adapters at the module edge.

## Plan of Work

Trace publication, chat and review. Define responsibilities. Add a local baseline and positive and negative examples to the architecture suite. Document the distinction between migration checks and final acceptance.

## Concrete Steps

From the repository root, use Docker for backend tools and run
`make backend-lint` and `make test-backend`, followed by `git diff --check` and a check of changed document links.

## Validation and Acceptance

The suite detects a second-file dependency, a private import from another module, a forbidden application import and a row leaking from a repository. Existing exceptions are visible. A change in an existing exception count requires updating the inventory.

## Risks and Mitigations

Import counts cannot establish business coverage. Require independent scenario tests and existing integration suites for final acceptance.

## Idempotence and Recovery

Repeat checks in disposable containers. Revert this change as a unit. No data conversion is required.

## Interfaces and Dependencies

Keep the existing Go module, PostgreSQL/PostGIS and the local Docker toolchain.

## Artifacts and Notes

Use synthetic data only. Keep generated evidence and local credentials out of version control.
