# Architecture and placement

## Backend

Use a modular Go/Gin monolith. The API and worker can run in separate processes.
[ADR 0005](../adr/0005-backend-module-boundaries.md) maps each implemented
capability to its decisions and transaction owner. Keep process entry points
in cmd limited to calling internal/app. Shared infrastructure lives in
internal/platform. Keep the staff web entry point limited to mounting React.

A handler parses the request and calls the use case. The use case enforces
current permissions, business rules and transaction boundaries. Persistence uses
pgx/sqlc. HTTP DTOs and database rows do not automatically become domain APIs.
Use explicit constructors for dependency injection. Avoid generic repository
and framework layers.

Keep Gin and HTTP requests out of database files. Pass credentials, context
and preconditions into coordinators. They call generated queries and private
PostgreSQL adapters. Define decisions in internal/domain and workflows in
internal/application within each capability.

Group new code by capability. See [ADR 0004](../adr/0004-case-module-boundaries.md)
for the assignment path. Keep the domain independent of I/O, define narrow
ports at the application consumer and implement persistence in the module's
PostgreSQL adapter. A second channel must reuse the award command boundary.
Pass the caller's transaction explicitly. Never commit a nested award.

One pgx.Tx covers the case, assignment, event and outbox. Worker leases and
retries are separate from external calls. External delivery is at least once.
History does not replace current state or turn the app into an event-sourced system.

The development stack builds the API and worker in Docker. A one-shot migration
applies the schema before both processes start. `/healthz` reports liveness.
`/readyz` checks PostGIS and the region, identity, staff, case, responder, assignment, lifecycle, message, block and inbox schema. API readiness also checks the
worker over the Compose network. The admin shell serves static assets and proxies readiness and the staff API
under its own origin. The local API uses Mailpit for mobile and staff email
codes and reads independent auth keys from a Compose volume mounted read-only.

For releases, keep user-supplied reasons independent of operational effects.
Use the typed revocation cause from the initiating module. Blocks and loss of
eligibility require different notices. Visibility moderation queues its own
handoff after the visibility change. A replacement or terminal closure must
never go through the release path.

Keep the lifecycle vocabulary in the case domain. A current assignee can
retry a recorded milestone before comparing the version. Staff must supply
the current version even for repeated milestones. Check staff scope and MFA
before calling the lifecycle coordinator and keep both merge locks until commit.

Resolve the current grant before selecting a mobile projection. Keep public,
eligible, participant and former assignee responses in `cases/internal/query`.
An earlier receipt never grants access. Construct the staff case reader inside
the transaction with current roles. Scope queries before paging and bind the
cursor to the actor, roles and target. Audit the read before commit.

Keep process wiring in `internal/app` and shared HTTP and database startup
in `internal/platform`. Register messages, blocks, inbox and devices explicitly.
Give device token storage only to handlers and jobs that need it. A worker
must honor cancellation and finish before the database pool closes.

## Geodata and permissions

Use PostGIS geography(Point,4326), GiST, lon/lat in SQL and named lat/lon fields
in JSON. Public bounding-box and radius searches, clustering and sorting use only
the public projection. Exact points, private text, participant contacts, chat and media are
served according to current access rights. Directory contacts are separate
records that staff approve for public display. Their verification state is derived
from the stored timestamps, and removed or DEMO entries stay out of public reads.

Region coverage uses the stored polygon, including its boundary and excluding
hole interiors. Publication must resolve enabled coverage in the same database
transaction as case creation. Public-pin projection uses a fixed grid per
region. Case creation stores the projection independently of the exact point.
The configured meter value is nominal in Web Mercator. Omit the pin for sensitive
cases and where the grid point would lie outside enabled coverage. Release, block and deletion stop new
private grants. Idempotency replay rechecks access.

## Mobile

mobile/composeApp contains the shared UI and platform source sets. Domain and
data layers are added as their tasks require. mobile/androidApp is the Android
shell; mobile/iosApp is the UIKit host. ADR-0001 records the Android-KMP library topology.

Dependency direction:

- UI → presentation → domain/core;
- data adapters → domain/core;
- bootstrap wires implementations together;
- platform source sets implement common interfaces.

The domain does not import Compose, Room, Ktor, map SDKs or billing.
UI displays immutable state and sends actions.
Presentation manages the lifecycle and loading, error, conflict and offline states.
Data performs I/O and converts DTOs and Room entities to domain models.

AnimalMap isolates MapLibre. Use separate interfaces for location, photos,
secure sessions, push, external navigation and billing.
Do not store tokens in Room. By default, do not save another person's exact
location or private media to disk. Exclude the user's own drafts from cloud backup.

## Admin and contract

Use a React/TypeScript/Vite SPA, same-origin API and staff cookies, MFA and CSRF
protection. The backend enforces region scope and reason/audit requirements.
The UI does not assign permissions. The public deletion page uses user authentication.

Update the [product OpenAPI](../../contracts/openapi.yaml) before changing the
corresponding handlers. It describes auth, projections, enums, errors, limits,
idempotency, versioning and pagination. See [access rules](../adr/0002-api-and-access.md)
and [retry rules](../adr/0003-idempotency-and-refresh.md).

## Changes

Add migrations and constraints alongside use cases and tests.
Billing is independent of cases and eligibility and does not change rescue permissions.
Do not add Redis, Kafka, Kubernetes, Supabase or RevenueCat for convenience.
