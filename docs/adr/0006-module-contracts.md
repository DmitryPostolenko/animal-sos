# ADR 0006 — Capability ownership and dependency rules

Accepted 2026-12-12. Supersedes the outer package convention in
[ADR 0005](0005-backend-module-boundaries.md) for all backend capabilities.
[ADR 0010](0010-simple-query-boundaries.md) clarifies the limited read-only leaf shape.
[ADR 0014](0014-backend-context-boundaries.md) defines the coarser target
contexts and target table ownership. This ADR still describes the baseline
capability layout and transaction rules until each slice is migrated.

## Problem

The original HTTP receivers held a pool and delegated business operations
to other methods on the same receiver. Case publication mixed transaction
handling, policy checks, replay and creation. Messaging computed page
boundaries while cases persisted messages. Moving code between files
could not enforce module ownership.

## Decision

[ADR 0013](0013-module-first-query-ports.md) amends physical package
placement for Geo and public configuration. [ADR 0014](0014-backend-context-boundaries.md)
extends that layout to Rescue Messaging and Moderation. The named contract and transaction
rules below remain in force for both layouts.

Maintain one Go module, one database and explicit composition. Each capability
under `backend/internal/modules/<name>` has a small composition root. Go's
nested `internal` restricts access in the legacy layout below; migrated
capabilities instead enforce ownership through import tests. Use command and
query subpackages when they separate distinct responsibilities. Smaller applications can keep related
operations and their ports in one private application package.

| Package | Owns | Imports within the monolith |
|---|---|---|
| Module root | Constructors, registration and binding concrete adapters | Its own implementation, contracts and platform |
| `contract` | Public operations, shared validation and plain values used by other modules | No implementation packages |
| `internal/domain` | State, value objects, transitions and policy errors | No other layer, I/O or framework |
| `internal/application/command` | Write use cases, transaction scope, ordering, replay and consumer-defined ports | Own domain, application and explicit contracts |
| `internal/application/query` | Read use cases, authorization, projections and pagination | Same dependencies as commands |
| `internal/infrastructure/postgres` | SQL, generated queries, row scanning, mapping, locks and transaction implementation | Own application and domain, contracts, platform and generated database code |
| Other private infrastructure | Provider clients, queues, files and clocks | Own application and domain, contracts and technical dependencies |
| `internal/transport/http` | Decode inputs, call an operation, map results and errors to HTTP | Application, contracts and HTTP helpers |

A handler receives the small set of operations its routes need. No handler
holds a pool, a SQL client or the complete module. Composition roots bind pools and transactions.
Adapters own query types, close result sets and return typed results and errors.
Keep HTTP status, headers and wire DTOs in transport. Keep driver rows out of
contracts, including reads. A read may project from SQL directly to an
application result without reconstructing an aggregate.

Use [value](../../backend/internal/value) for shared identifiers. Keep that
package free of drivers, I/O and business decisions. Convert identifiers to
database types in adapters. Exchange plain projections and operations through
module contracts. The [operation map](../backend-operation-map.md) links the
migrated routes to their application tests.

## Transaction and module ownership

Use a Unit of Work for atomic changes. A command specifies the work to
perform. Infrastructure supplies stores bound to that transaction. A nested
operation participates without committing. Preserve lock order, scoped
authorization, optimistic versions, receipt digests, audits and outbox writes.
A failed proof can consume an attempt and a rejected refresh can revoke a
family. Express these committed denials separately from a rollback. An
unsuccessful commit must never produce a success response.

| Owner | Responsibilities |
|---|---|
| Cases | Publication, spatially safe reads, assignment, lifecycle, follow-up and blocks |
| Identity | Credentials, sessions, policy acceptance and reauthentication |
| Responders | Enrollment, coverage selection, capabilities and verification decisions |
| Geo and public configuration | Region and contact rules, validated points, coverage and feature availability |
| Messaging | Participant and staff history, sending, grants, replay and visibility |
| Media | Uploads, variants, access, revocation and cleanup |
| Notifications | Devices, inbox, dispatch, retries, outbox and provider delivery |
| Staff | Staff authentication, MFA, scope, operator tasks and audit |
| Moderation | Reports, appeals, decisions and restrictions |
| Deletion | Proof orchestration, erasure, object cleanup and recovery |

Staff is an access channel for operations owned by other capabilities. For
example, a verification command changes responder state, asks cases to
revoke incompatible assignments and records the staff audit and notices in
one transaction. Public contracts expose the necessary operations. Access
to another module's tables through an unrelated repository is not a contract.

## Migration and acceptance

At `03ea5f8`, the old capability roots had 50 files importing Gin and
100 importing database dependencies. Their adapters exported 140 driver
row results. These counts overlapped and excluded the process metrics query.
The migrations removed the old packages. The [dependency tests](../../backend/internal/architecture/modules_test.go)
now check the whole production tree without a migration allowance.
[Adapter tests](../../backend/internal/architecture/adapters_test.go) cover
the workload metrics query as well as module repositories.

The [operation checks](../../backend/internal/app/operations_test.go)
compare the [map](../backend-operation-map.md) with application functions,
test names, test coverage and retention registration. The [router test](../../backend/internal/app/startup_test.go)
checks actual API registration. See the [local commands](../standards/testing.md#backend-dependency-checks).

Require all of the following before declaring the migration complete.

1. All handlers depend on application operations. Trace the transport import
   graph and inspect constructors for hidden database dependencies.
2. Application packages build without Gin, pgx or sqlc. Domain code only
   depends on pure values and rules. Check all production files.
3. Repositories return typed results. No public row, cursor or driver-specific
   result leaves the adapter. Verify scan errors and empty results.
4. Map each HTTP operation, worker and administrative action to its owner.
   Exercise each business scenario without PostgreSQL through real use cases
   and fake ports. Cover success, denial, error and replay where applicable.
5. Verify cross-module calls through contracts. Test rollback of business state,
   audit, event and outbox together. Preserve grant revocation and recovery.
6. Run negative architecture tests locally and remove the legacy inventory
   when empty. Reject layer violations and require a complete operation map.
7. Pass the existing Docker integration scenarios, contract and generated-code
   checks, race detector and pilot workload. Keep hosted acceptance separate.

The [implementation plan](../implementation-plan.md#asos-059--architecture-and-module-contracts)
records the migration order and links to the verification results.
