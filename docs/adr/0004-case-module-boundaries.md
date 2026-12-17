# ADR 0004 — Case module boundaries

Accepted 2026-12-12 for ASOS-053. The package layout below describes that
revision. [ADR 0006](0006-module-contracts.md), [ADR 0013](0013-module-first-query-ports.md)
and [ADR 0014](0014-backend-context-boundaries.md) supersede that placement. The
[case operation map](../backend-operation-map.md#cases) identifies the
current commands and queries. The assignment invariants still apply.

## Problem

A responder claim and a staff appointment wrote the same assignment, case
revision, event and outbox notice in two packages. A new field or notification
rule could reach just one path. At the same time, treating staff as a responder
would check eligibility for the wrong account and lose the operator's identity.

## Decision

Organize by business capability first. Keep one Go module, one PostgreSQL
database and separate API and worker entry points. Use explicit constructors.
The original revision kept these responsibilities local. The following table
is historical; current Cases layers are direct.

| Package | Responsibility | Allowed dependencies |
|---|---|---|
| `cases` | Mobile request handling, staff entry points, lock and replay coordination, read authorization | Inner packages and existing authentication, HTTP and SQL adapters |
| `cases/internal/domain` | Version limits, assignment and release rules, milestone and outcome vocabulary | Pure Go values and errors |
| `cases/internal/application` | Claim and Appoint commands, eligibility order and required store operations | Context and domain |
| `cases/internal/postgres` | Read eligibility and the active grant. Persist awards, releases, transitions, events and notices | Application, domain, pgx and sqlc |
| `cases/internal/query` | Map authorized rows to public, eligible, participant or closed responses | sqlc rows, pgx types and geo values |
| `admin/internal/postgres` | Staff queue, locks, detail, history and candidates scoped to the current transaction | pgx and standard library |

At that revision, Go's nested `internal` kept the implementation private
to cases, and Staff called `cases.AppointResponder`. The application owns the three-method
`Assignments` interface. The PostgreSQL adapter requires a pgx transaction.
Domain and application code cannot open a transaction or send a notification.

## Write and read paths

1. The channel authenticates the actor, validates the request and resolves a
   matching receipt before applying a new command. Preserve the wire digest
   and [replay contract](0003-idempotency-and-refresh.md).
2. On a fresh award, lock the account and profile before the interaction
   pair and case. For a mobile claim, check visibility and eligibility before
   exposing an assignment conflict. For staff, require session, step-up and
   scope. Check explicit replacement and version before qualifying the candidate.
3. `Assignments.Award` ends a previous grant only for replacement. It emits
   the release event and notice without reopening the case, writes the new
   grant, advances the case once and records the award event and notice.
   The actor is the operator on staff writes. The responder receives access.
4. The outer transaction owns the receipt, staff audit and current projection.
   A failed write must abort all changes. Only the staff channel may turn a
   pre-write eligibility denial into an audited refusal.
5. A retry reads the currently authorized projection. A past receipt cannot
   resurrect a private grant. Query projections remain separate from write
   decisions and use the existing database.

## Process boundaries

Each command selects one entry point in [app](../../backend/internal/app).
API wiring calls the case, message, block, inbox and device registrations.
The device handler receives the token codec directly. The other handlers
share authenticated reads and cursor handling where they need them.

The worker owns the deletion journal commands and builds its list of background
tasks before listening. Delivery can be disabled independently of pruning.
Only the media worker runs the image processor. [Platform](../../backend/internal/platform)
starts jobs after binding the socket, cancels them on exit and waits for them
before the application closes its database pool. Only the API probes the worker.

## Consequences

The inner rules run without Gin or PostGIS. Docker integration tests cover
locking, unique constraints, audit, replay and outbox rollback. Check dependency
direction with `make backend-lint`. Extend the allowlist deliberately when a
new pure dependency is needed. Keep adapters outside domain and application.

The first implementation covered the award path. The outer coordinators still use pgx
and sqlc for locking and receipts. Release, block, suspension and closure have distinct effects
on dispatch and access. Share the writes and keep these decisions explicit. Avoid a shared repository for unrelated aggregates or an
in-process message bus for synchronous commands.

## Migration order

| Boundary | Responsibility | Required evidence |
|---|---|---|
| [Case release and revocation](../plans/completed/051-case-release.md) | Separate reopen, handoff, suspension and terminal closure decisions from persistence | Revoke access, increment dispatch once where applicable, roll back on handoff failure |
| [Lifecycle transitions and staff actions](../plans/completed/052-case-lifecycle.md) | Own milestones and outcomes in cases, leave role-specific cancellation and MFA in their channels | Same version conflicts, outcome history, scoped audit and merge rollback |
| [Case queries and audience projections](../plans/completed/053-case-read-models.md) | Separate staff SQL and public and participant projections from HTTP | Check private filters and fresh authorization on replay |
| [Backend routing and startup](../plans/completed/054-backend-composition.md) | Give messaging, device and inbox routes their own registrations, assemble API and workers at their entry points | Unchanged routes, readiness, worker shutdown and disabled-provider behavior |

[ADR 0005](0005-backend-module-boundaries.md) extends these boundaries to
the other capabilities and describes the executable architecture checks.
