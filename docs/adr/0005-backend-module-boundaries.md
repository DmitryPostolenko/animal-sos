# ADR 0005 — Module boundaries and process entry points

Accepted 2026-12-12 for ASOS-058. Extends [the case design](0004-case-module-boundaries.md).

[ADR 0006](0006-module-contracts.md) supersedes this placement convention.
The decision below describes the original migration. Links point to current code.

## Problem

Some commands owned certificate creation, database setup and CLI behavior.
Handlers also mixed request parsing with locks, authorization, SQL and response
writing. The assignment path already had a private domain and application
layer. The other capabilities lacked a consistent place for their decisions.

## Decision

Keep one Go module and one database. Group by business capability. API and
worker processes choose which capabilities to start. They share implementations
without calling one another over HTTP to run a local use case.

- Each production [command](../../backend/cmd) forwards process arguments
  and standard streams to one [runner](../../backend/internal/app). Runners
  construct dependencies, handle shutdown and return an exit status.
  [Platform](../../backend/internal/platform) owns technical facilities such
  as local TLS, pool configuration, health probes and the lock timeout.
- The outer capability package exposes the API used by other capabilities.
  A transport file decodes the request, captures credentials and preconditions,
  passes a context and input values, and renders the result. Authorization
  still runs against current data inside the operation. An absent bearer and
  a supplied invalid bearer must remain distinguishable on optional reads.
- A transaction coordinator opens or joins the transaction, acquires locks,
  checks access and binds the store to the transaction. It owns the receipt,
  audit, projection and commit. Keep database-only work inside the transaction.
  Preserve the deliberate commit of rejected proof attempts and refresh
  revocations. Roll back infrastructure failures.
- The private application package defines use cases and the operations they
  need. Use plain values for pure reads and narrow interfaces or functions
  when a use case needs I/O. The domain owns rules over values. Neither layer
  receives a web context, a database connection or a generated database row.
- Use generated sqlc queries where available. Keep handwritten SQL in
  the capability's private PostgreSQL adapter. Only the shared transaction
  setting lives in `platform/dbtx`. Go enforces the nested `internal` import
  boundary between capabilities.

## Where to change a decision

| Capability | Application operation | Decision or invariant |
|---|---|---|
| [Cases](../../backend/internal/modules/cases/internal/application) | Claim, appoint, release and progress | One primary responder. A replacement and a release have different effects |
| [Identity](../../backend/internal/modules/identity/internal/application/command/refresh.go) | Refresh a session | An identical retry may replay. A different use of a consumed credential revokes the family |
| [Responders](../../backend/internal/modules/responders/internal/application/command/changes.go) | Record onboarding intent | A change of intent cannot resume a suspended profile or replace its area |
| [Verification](../../backend/internal/modules/responders/internal/application/command/review.go) | Validate a review | Approval checks requested capabilities and the current or proposed area |
| [Geo](../../backend/internal/modules/geo/internal/application/query/geocode.go) | Search and reverse lookup | Filter invalid suggestions and check coverage before returning a result |
| [Public configuration](../../backend/internal/modules/publicconfig/internal/application/query/settings.go) | Read enabled regions | Without coverage, both reporting and media writes stay off |
| [Messaging](../../backend/internal/modules/messaging/internal/application/history.go) | Read a history window | Exclude the lookahead row and retain a cursor on an empty forward poll |
| [Moderation](../../backend/internal/modules/moderation/internal/application/reports.go) | Submit a report or appeal | Check authorization before looking up an earlier receipt |
| [Media](../../backend/internal/modules/media/internal/application/processing.go) | Produce image variants | Validate size and output. Recheck current access before marking the job ready |
| [Notifications](../../backend/internal/modules/notifications/internal/application/delivery.go) | Deliver to a current target | Skip failed token lookup and expired deliveries. Bound worker retries |
| [Deletion](../../backend/internal/modules/deletion/internal/application/cleanup.go) | Advance a leased cleanup job | Finish erasure and wait for pending object cleanup before completion |

## Example change

For a new approval rule, start with a failing test in
[the staff application](../../backend/internal/modules/staff/internal/application).
Express the transition in the [review policy](../../backend/internal/modules/staff/internal/domain).
Keep the staff session, fresh step-up, region locks, replay and audit in the
[staff coordinator](../../backend/internal/modules/staff/internal/application/responders.go). Update the
[PostGIS scenario](../../backend/internal/integration/responder_verification_test.go)
when a state transition or access rule changes.

## Consequences and checks

At this stage, some coordinators still scanned driver rows and shared a
package with the handlers. The [module rules](../../backend/internal/architecture/modules_test.go)
now check separate packages and the transport dependency graph.
A package import check alone cannot verify lock order, transaction atomicity,
or which fields are safe to return. Run the [Docker integration scenarios](../../scripts/ci-integration.sh)
for changes involving persistence or permissions.

The [load driver](../../backend/tests/load) keeps its database fixtures, HTTP
client, measurements and workload outside its entry file. The staff web
[entry point](../../admin/src/main.tsx) mounts the application. The
[operations panel](../../admin/src/operations/ReadinessPanel.tsx) owns polling
and cancellation, and its HTTP adapter checks the response before display.
