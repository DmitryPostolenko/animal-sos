# Architecture and placement

## Backend

Use a modular Go/Gin monolith. The API and worker can run in separate processes.
[ADR 0014](../adr/0014-backend-context-boundaries.md) defines target business
contexts and table ownership; it does not claim that every current code path
already follows those boundaries.
[ADR 0006](../adr/0006-module-contracts.md) defines baseline capability ownership,
dependency rules and migration acceptance. The earlier
[module inventory](../adr/0005-backend-module-boundaries.md) describes
the starting implementation. Keep production commands limited to delegating
to internal/app. Keep the staff web entry point limited to mounting React.

Under `backend/internal/modules`, use an explicit contract when other
capabilities consume an operation. Keep domain, application, infrastructure
and transport packages owned by their module. All backend modules use
direct layer directories. Import guards replace the former second Go `internal` boundary; nested module layers
are rejected. See [ADR 0013](../adr/0013-module-first-query-ports.md).
Composition roots bind concrete dependencies. A transport receives only its operations. Keep HTTP and database types out of use cases. Keep
driver-specific results and scanning inside infrastructure. Use narrow
interfaces at the consuming operation. A query returns a typed read model.

Use a typed direct projection for a simple public read rather than requiring
a pass-through domain model. [ADR 0010](../adr/0010-simple-query-boundaries.md)
records the limited read-only leaf and its verified boundaries. Do not use
this shape for a protected or audited read, a mutation, or a read that must
share a transaction. Transport still cannot reach a database or Unit of Work,
and a cross-module read must use its owning contract.

The application owns the scope of the Unit of Work. Infrastructure supplies
transaction-bound implementations. See [ADR 0004](../adr/0004-case-module-boundaries.md)
for the assignment invariants. A second channel must reuse the award command.
Never commit a nested award.

Bind a command's ports inside the infrastructure callback passed to
`platform/unitofwork.Run`. Pass its context to synchronous collaborators on
the same pool. The outer call alone can commit. Return a denial marker
directly for writes that must survive a rejection, such as a consumed
verification attempt. Other failures abort the transaction. Never store the
transaction context in a job or pass it to a goroutine.

For a protected operation bind the [identity contract](../../backend/internal/modules/identity/contract)
to the same transaction as the write. An earlier bearer check is insufficient.
Use the bound session or installation when a grant belongs to a device. The
[identity operations](../backend-operation-map.md#identity) own credentials,
rate reservations and the decision to retain a failed proof attempt. Deliver
email only after committing the reservation.

[Staff operations](../backend-operation-map.md#staff) check scope, step-up where
required, and replay before invoking the relevant module's transaction-bound contract.
Keep account, content and report permissions separate. Write the audit record
in the same transaction. Moderation owns the pending report decision and notice,
the pending appeal decision and any report reopening, and the template policy
and notice for a manual report reply. Staff owns current scope, replay, the
receipt and audit; manual replies do not require fresh step-up. Geo owns
service-region changes and regional contact verification. For those changes,
Staff retains authorization, scope, locking and replay before the write, and
records the audit in the same transaction.
Cases owns the visibility command and any linked release, handoff and
dispatch. It uses the pure Moderation decision policy and calls Geo for an
allowed public projection without returning the exact point to Staff for
this command. Staff still owns the locks, version, replay, receipt, audits
and the existing private read. Rescue.Media owns the media decision write.
Staff keeps the existing case and media locks, Moderation policy, replay,
receipt and audit. The Media writer uses the current transaction and does
not need object storage.
For a message sanction, Messaging changes the locked message. For a hidden
or removed state, Cases retires only that event's message job and Delivery
removes its inbox notice, in that order. Staff keeps the current scope,
step-up, case-before-message locks, policy check, replay, receipt and audit.
The three owners use the original Staff transaction. Restore does not
requeue the retired notice.
Identity owns the write of account status and suspension region. The Staff
transaction still applies the role lock and protected-account guard before
replay, handles Rescue coordination before suspension and records the receipt
and audit afterward. The existing revocation triggers share that transaction.
Rescue owns manual operator task resolution. Staff checks the task's stored
region and locks the task before replay. The Cases writer uses that same
transaction and does not lock or change the parent case. Case-triggered task
retirement and job requeue remain separate.
Under [ADR 0015](../adr/0015-operator-continuity.md), the [coordination migration](../../backend/db/migrations/0024_operator_continuity.sql)
maintains restricted intake and assignment holds on case transitions. An
assignment end retires its hold even if a replacement leaves the case
accepted. The responder release command adds the operator notice separately
from Staff and automatic revocations, regardless of the free-text reason.
Region activation calls Cases inside the Staff region transaction after Geo
has updated the region. The writer takes no case lock under the region lock.
It reuses the event and generation and refunds only the skipped attempt.
Jobs still leased, exhausted, delivered, observed or ambiguous are excluded.
Activation and edits to an enabled region's boundary or radius also retire
holds if current matching confirms the assignee has regained access.
Profile approval checks the same grant for the affected locked cases.
A geometry or radius edit alone does not replay a missed wave.
For a staff job retry, Staff uses the current scoped database source to
select the owner, not the displayed kind. Cases resets case-outbox jobs;
Delivery resets only push jobs. The existing case/region share locks,
retry filters, projection and Staff receipt and audit remain in one
transaction. Worker retry and lease logic is independent.
[Private outreach](../adr/0016-private-outreach.md) uses the current stalled
task and assignment. Staff checks scope and records the receipt and audit.
Delivery stores a fixed in-app notice in that transaction and owns the
participant reply. Both clients use the same current audience. No push
worker or external contact lookup participates in this workflow.

Cases records a cancellation or reopening request, staff event and completed
handoff in one transaction. Staff consumes the queued review independently.
Neither handoff kind belongs to the Delivery inbox worker. Scoped staff
history maps both `case_moderated` and `moderation_changed` to the latter
wire value and retains the original event sequence. The API and worker
share response thresholds. Staff can also filter unassigned or otherwise
ineligible cases by age.

Cases owns acknowledging its leased outbox job. Delivery passes the job
ID, token and outcome through the Cases contract using the existing
delivery transaction. The final fence rechecks expiry after inbox and
response effects; zero rows roll back those effects, without a retry
for the lost lease. Cases also acquires outbox leases with the existing
atomic pool statement. Delivery still chooses the inbox kinds, batch size,
attempt budget and lease duration; the serial worker does not refill a
slot consumed by an exhausted row. Cases records worker retry directly
on the same pool after a failed delivery transaction. Delivery still
computes the delay and joins errors. The retry write accepts only the
current unexpired lease; a stale lease leaves the row unchanged.
Cases records the response observation and inserts the deduplicated
deadline job in the same transaction as the inbox and acknowledgement.
Cases derives the state, due time and write order from the dispatch result. The observation
preserves its nullable due time; the no-response signal with a retained
candidate does not write it. The mixed operator signal and moderation
projection remain separate. Cases owns the single operator signal call.
The conditional inbox write has a separately guarded
[reciprocal agreement](../../backend/internal/architecture/testdata/operator-signal-reciprocity.md).
The operator signal keeps its worker
case fence and one statement: task RETURNING feeds the event, whose
RETURNING ID feeds the reporter inbox for no candidates or no response.
A duplicate task key emits nothing downstream; stalled emits a staff
event without inbox. The event uses the SQL statement clock. Inbox failure
rolls back the enclosing observation and retains the original lease. Cases also reads the fenced job in the same
delivery transaction: the combined case/region lock statement completes
before the exact job lock. Delivery treats a missing row or invalid fence
as a lost lease, not a technical failure.
The [Rescue write guard](../../backend/internal/architecture/rescue_writer_guard_test.go)
rejects new foreign static Go and generated SQL INSERT/UPDATE/DELETE sites
for the case outbox, operator tasks and response observations. An existing
exception is scoped to its file, function, direct usage, table, verb, full SQL
fingerprint and count. Retire the [registered entry](../../backend/internal/architecture/testdata/rescue-write-exceptions.md)
when the owning contract replaces the write; do not broaden it to let new
code pass.
[Erasure](../backend-operation-map.md#deletion)
requires a valid proof or a scoped staff command. Cases hides the case at
the erasure request time, keeping an earlier marker and capping its version.
If the locked case has not closed, Erasure then asks Cases to queue its review
and before changing media, inbox or case-outbox data. The task uses the
current region and dispatch generation. Rescue.Media marks the case's
attachments deleted without accessing object storage. Delivery then
removes only that case's inbox rows. The existing FK removes their outbound
push jobs without changing the device. Cases then retires pending, leased
and failed outbox jobs for that case. These writes use the original intake
transaction, including during serializable journal recovery. In account
intake, Rescue.Messaging first advances the history revision for cases\nwith messages authored by the departing account, after any case release\nor hide. Identity then marks the account, Delivery clears that recipient's
inbox regardless of case, then Workforce revokes only that account's
active staff grants in the same transaction. The existing FK removes
only the push jobs attached to that recipient's erased rows. Account
marking still revokes staff sessions; each changed grant keeps its
existing privacy journal trigger.
Staff receipt and audit still precede intake, and a fresh journal file follows
the database journal insert. A worker must recheck the deletion marker
before erasing a case and wait for pending objects before completion.

Use the [geo contract](../../backend/internal/modules/geo/contract) for
regional coverage, public projection and responder area checks. Bind it to
the current transaction when a write depends on the result. The
[verification command](../backend-operation-map.md#responders) receives the
locked profile after staff authorization. Recheck an approved area and
revoke incompatible case assignments before writing the review receipt.
Record the responder review inbox entry through the transaction-bound
Notifications contract, using the original review ID, applicant ID and review
time. The caller still commits the profile, releases, notice, receipt and audit
together.

Geo owns the scalar range and default rules for a region's public grid and
responder radius. Staff applies the pure Geo input normalization before
hashing its region command. Create defaults become part of the original
digest; patch omissions remain absent. Staff still owns access, replay and
audit. Geo persistence and database checks do not normalize these inputs.

Read environment settings in `platform/config` and construct pools in
[`platform/database`](../../backend/internal/platform/database). Health routes
receive a readiness callback. The [workload adapter](../../backend/internal/app/workload/postgres)
returns typed counters and discards partial reads. Only app composition may
import it: cross-capability workload SQL is process telemetry, not a module or
platform dependency. Keep recovery separate from serving. Pass only the relevant
settings into provider constructors. Send sanitized error codes through
`platform/http` and preserve the route's cache and authorization policy.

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
eligible, participant and former assignee read projections independently
typed in `modules/cases/application/model`. The [HTTP DTOs](../../backend/internal/modules/cases/transport/http/response_wire.go)
preserve the wire fields. See the
[operation map](../backend-operation-map.md#cases) for the corresponding use cases.
An earlier receipt never grants access. Construct the staff case reader inside
the transaction with current roles. Scope queries before paging and bind the
cursor to the actor, roles and target. Audit the read before commit.

Keep participant history and staff history under
[messaging](../backend-operation-map.md#messaging). The module accepts
separate typed read and write work units and an already-authorized Staff
reader. Only the [PostgreSQL assembly](../../backend/internal/modules/messaging/wiring/postgres)
binds the pool and transaction to those ports. The case lock, current
grant, dual replay keys, event, outbox entry and message share a transaction.
Bind a staff cursor to the operator, roles, region, case and read purpose.

Budget the response through every layer. For mobile JSON, allow 20 seconds
for the server write deadline from headers, 22 seconds for proxy response
headers and 30 seconds total on the client. Upload completion sets a 50-second
write deadline after input validation for a 45-second operation. The proxy
allows 58 seconds to headers and the client allows 65 seconds in total.
Protected streams allow 8 seconds of work and 30 seconds to write. The object
client limits transfers to 50 seconds and the grant still limits display.
Keep the administrative proxy on its own timeout policy.

Use [media operations](../backend-operation-map.md#media) for upload and
stream access. Copy a source to immutable storage between transactions.
Recheck ownership and the upload before attaching it. Recheck session,
assignment and current rendition after reading a protected stream. Keep
object I/O outside worker lease transactions. Losing the lease at completion
must roll back retention of both variants.

Keep process wiring in `internal/app` and shared HTTP and database startup
in `internal/platform`. Register messages, blocks, inbox and devices explicitly.
Give device token storage only to handlers and jobs that need it. A worker
must honor cancellation and finish before the database pool closes.

[Notification operations](../backend-operation-map.md#notifications) own
device registration, inbox projection and dispatch. Bind the current account
to inbox pagination. Check the active installation before sealing a token.
The serial inbox consumer claims a single lease immediately before processing
each event. Limit each sweep to 16 deliveries so stalled cases get a turn.
Commit inbox writes with the corresponding job acknowledgement. A push uses
a separate lease and a fresh target check before provider I/O. Only store
allowlisted outcome codes. Bind module cleanup functions to the retention
timer so the scheduler never handles database queries.

## Geodata and permissions

Use PostGIS geography(Point,4326), GiST, lon/lat in SQL and named lat/lon fields
in JSON. Decode standalone and nested point inputs with the [HTTP point
decoder](../../backend/internal/platform/http/point.go) and check geo bounds.
Keep case locations on their dedicated parser, which also checks confirmation.
Preserve point field order in replay digests. Keep ring shape checks in geo
and GeoJSON conversion inside the PostgreSQL adapter.

Route authenticated address search and reverse lookup through the
[geocoding command](../../backend/internal/modules/geo/application/command/geocoding.go).
Check the requested region before spending a shared account slot, bound the
provider call separately and recheck each valid suggestion against live
coverage. Manual validation needs neither a geocoder nor a slot.
MapTiler Cloud is an optional Geo infrastructure adapter; its fixed HTTPS
origin and contract mapping stay outside the command. The base deployment is
off and server proxy use requires [provider approval](../runbooks/provider-failure.md#optional-address-lookup).

Public bounding-box and radius searches, clustering and sorting use only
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

[ADR 0008](../adr/0008-mobile-feature-clients.md) defines mobile assembly.
Wire clients in FeatureClients and pass their interfaces to controllers in
AppGraph. Reuse ApiTransport and a single owner-bound session for feature
requests. Inject draft storage and both cache interfaces separately. Platform
factories own the shared Room database. SessionCoordinator observes identity
changes independently of navigation.

Keep the [navigation path](../adr/0007-mobile-navigation.md) separate from
the application services and the signed-in session. Use route keys and opaque
identifiers to reopen a screen. Resolve current access before showing private data.

The domain does not import Compose, Room, Ktor, map SDKs or billing.
UI displays immutable state and sends actions.
Presentation manages the lifecycle and loading, error, conflict and offline states.
Data performs I/O and converts DTOs and Room entities to domain models.

AnimalMap isolates MapLibre. Use separate interfaces for location, photos,
secure sessions, push, external navigation and billing.
Do not store tokens in Room. By default, do not save another person's exact
location or private media to disk. Exclude the user's own drafts from cloud backup.

[ADR 0011](../adr/0011-offline-draft-recovery.md) separates unverified guest
report editing from the saved account draft. For an ambiguous chat send, keep
the frozen command only in the protected store. Recover it only after matching
the current account and grant, and replay it only after an explicit retry
using the original request identities. No background send or cached authority.

## Admin and contract

Use a React/TypeScript/Vite SPA, same-origin API and staff cookies, MFA and CSRF
protection. The backend enforces region scope and reason/audit requirements.
The UI does not assign permissions. The public deletion page uses user authentication.

Update the [product OpenAPI](../../contracts/openapi.yaml) before changing the
corresponding handlers. It describes auth, projections, enums, errors, limits,
idempotency, versioning and pagination. See [access rules](../adr/0002-api-and-access.md)
and [retry rules](../adr/0003-idempotency-and-refresh.md).
[ADR 0009](../adr/0009-staff-case-contracts.md) defines the typed staff case
projections, generated staff UI types and limits of transport generation.

## Changes

Add migrations and constraints alongside use cases and tests.
Billing is independent of cases and eligibility and does not change rescue permissions.
Do not add Redis, Kafka, Kubernetes, Supabase or RevenueCat for convenience.
