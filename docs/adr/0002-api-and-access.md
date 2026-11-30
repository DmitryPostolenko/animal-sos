# ADR 0002: API projections and current access grants

Status: Accepted for the API contract.
Date: 2026-11-07.

## Context

The [product specification](../specification.md) defines object-level
permissions for public reporting, assignment, coordination and moderation.
Clients must handle delayed notifications, retries and reassignment without
receiving private details after their permissions change.

## Decision

[OpenAPI](../../contracts/openapi.yaml) defines product routes under
`/api/v1`. Public and private representations are closed DTOs with explicit
nested fields. Handlers build a projection from current authorization and do
not serialize persistence structs. An ID, cursor, organization membership,
prior assignment, verification badge or client-supplied role grants no access
on its own.

Mobile authorization uses an opaque bearer token and current account state.
Staff use a separate same-origin session with MFA, CSRF protection for POST,
PATCH and DELETE, and fresh MFA for critical actions. A valid pre-MFA session
cannot read staff data. The current role, object region and operational purpose
determine staff permissions. An admin role permits administrative functions
according to current policy. Private case data still requires the applicable
scope and purpose. Audit staff access and commands by actor, target, region,
action, purpose or reason, request ID and time. Audit records omit raw case
content, coordinates, phones, chats and media credentials.

## Case routes and projections

| Route or data | Guest or unrelated user | Reporter | Eligible responder before acceptance | Current assignee | Staff |
|---|---|---|---|---|---|
| `GET /cases`, `GET /cases/possible-duplicates` | `PublicCase` | Same | Same | Same | Same on public route |
| `GET /cases/{id}` | Listed active `PublicCase` | `ParticipantCase` within retention and policy | `PreAcceptCase` for an open case | `ParticipantCase` while assigned | Separate staff route |
| `GET /me/cases` | Sign-in required | Own reports in the reported scope | No result solely for eligibility | Own assignments in the accepted scope | Separate staff queue |
| `GET /responder/cases` | No responder access | Own report excluded from eligibility | Eligible scope shows currently eligible cases | Active scope shows own assignments | Separate staff queue |
| `GET /cases/{id}/events` | Safe history if publicly visible | Filtered private history | Safe history | Filtered history under the current grant | `GET /admin/cases/{id}/events` with scope and audit |
| `POST /cases`, `PATCH /cases/{id}` | Sign-in required for create | Create after accepting applicable rules. Edit permitted own fields on active cases. | Same as any signed-in reporter for their own case | No authority to edit the reporter's fields | Separate scoped actions |
| `POST /cases/{id}/claim` | Ineligible | Self-claim denied | Current eligibility and an open case required | Existing assignment does not grant a second claim | Scoped assign or explicit replacement |
| Release, progress, complete, cancel and reopen request | No mutation grant | Complete or cancel own open case. Request cancellation of an assigned case or review of a terminal outcome. | No mutation grant | Release, record progress or complete the current assignment | Scoped actions with audit, reason and step-up |
| Follow and supplementary observation | A signed-in viewer of an eligible case may follow safe updates or add an observation | Same, without any new grant | Same, without any new grant | Same, without any new grant | Separate moderation and merge |
| Messages | No access | Read permitted history within retention. Send while there is a current assignment. | No access | Read and send for the current assignment | Justified audited read via `POST /admin/cases/{id}/messages/access` |
| Contact | No access | Own optional phone | No access | Reporter phone only with explicit consent for this assignment | Purpose and fresh MFA via `POST /admin/cases/{id}/contact` |
| Photo metadata or bytes | No access | Own uploads subject to processing and moderation policy | Placeholder and explicit access to allowed ordinary or sensitive derivatives on the specific open case | Explicit access under current assignment policy, with approval for extreme or disputed content | Moderation metadata and separate purpose-bound audited stream |

For case detail, choose the reporter or assignee projection first, then the
eligible responder projection, then a terminal summary grant, then the public
view. Public, pre-acceptance, participant and staff are distinct schemas. The
public schema contains only ID, animal type, situation, active public status,
observation and update times, approximate point and district. The nested point
contains only latitude and longitude. The pre-acceptance schema adds structured
observations, urgency, version, public-point distance and allowed placeholders.
Exact location, private text, phones, media access credentials and chat remain
outside that projection. The staff queue minimizes fields. Staff detail and
history are individually checked and audited. Contact disclosure, chat and raw
media have separate purpose-bound access.

Public listing and duplicate hints expose listed active cases under public
moderation policy. Restricted cases require an applicable non-public grant.
Hidden cases have no public or pre-acceptance grant. Region policy can make a
sensitive wildlife point coarser or omit it. Bounding-box filters, radius
thresholds, duplicate hints, distance ordering, counts and clustering derive
from the public point. The matching use case uses the exact point privately to
evaluate a responder's fixed service area. That calculation is
separate from public geospatial queries. An approximate duplicate search center
keeps the draft's exact point out of the route URL. Coordinate omission does
not make a case disappear from the permitted non-spatial list.

An eligible responder has an active account, availability, a permitted region
and radius, and either ordinary enrollment for the server's allowlisted cases
or the required staff-approved capability. A block or self-claim excludes the
actor. Pausing availability stops new recommendations and claims while
preserving existing assignments. When an organization is represented, the
person receives the assignment and the grant. The organization has no
blanket access.

Ordinary onboarding binds one server-validated area to the account. The
specialist application and later center or radius edits create proposals.
A pending specialist application preserves any effective ordinary area.
Approval binds the exact proposal ID under lock. Replacing the proposal
invalidates that ID. An area change, capability change or suspension releases
any incompatible assignment, reopens the case, advances version and dispatch
generation, revokes grants and records the event and operator outbox in one
transaction.

A reporter's location edit must stay in the current enabled case region.
If the new point falls outside the current assignee's effective scope, reject
the edit with `CASE_REASSIGNMENT_REQUIRED` before storing or notifying anyone.
Scoped staff release the assignment first. The reporter can retry with the
latest version. A compatible edit writes the location, version, event and
any notification atomically.

On release, replacement, a pair block, closure or account deactivation, old
assignment grants to location, chat, photos and contact end. A pair block
atomically releases the assignment, returns the case to open, advances
dispatch generation and notifies the operator. Unblocking does not restore
the assignment. A new assignee sees only the authorized current conversation. Every send
carries the assignment ID from the participant view. Check that ID and block
policy under the write lock and bind messages and cursors to the grant. A
replacement never receives the prior assignment's pending messages or phone
consent. Participant views expose the reporter ID for relationship actions.
A former assignee who was assigned at closure can read a separate
`ClosedCaseSummary` and the safe terminal event for up to seven days, subject
to current policy. Release alone does not grant that summary. The reporter
keeps authorized access during retention. Following a duplicate or adding a
witness observation creates no new access to private fields. A staff merge
checks the version and scope of both cases, preserves both histories and
keeps the chats separate.

## Complaint replies

The in-app inbox shows the complaint owner an approved localization key and
the report ID for a safe response or final decision. Recheck ownership and
report access when listing it. The inbox excludes the target, internal staff
reason, moderation details and private evidence. An appeal is a separate
owner-authorized command against the current final decision.

## Photo grants

Only the reporter can reserve an upload slot for their active case, complete
the same owned upload session and delete their own media under current case
policy. The server checks declared and actual size, a maximum of three photos
and 30 MiB per case, and a maximum of 10 MiB per JPEG or PNG source. Completion
binds the exact input bytes for processing. The worker normalizes orientation,
strips metadata, creates immutable derivatives and checks current deletion and
block state before finalizing. After completion, authorized retries can read
the current media state even after the upload expires. Quarantine PUT access does not authorize
reading or attaching objects. Reusing that URL cannot replace verified input
or its derivative.

A photo stays behind a placeholder until explicitly opened through
`POST /media/{id}/access`. The server rechecks eligibility or participation,
ownership where applicable, rendition, processing, moderation and warning
acknowledgment. The reporter may access their own processed photo except
blocked or prohibited content. Eligible pre-acceptance users can open only
allowed ordinary or sensitive derivatives. Extreme or disputed media for the
current assignee requires explicit moderation approval. The reporter's
sensitivity input is advisory. Strong unknown risk or suspected cruelty may
enter restricted review independently of the core case.

Authorized ordinary and sensitive reads may return a private signed GET valid
for at most 60 seconds. A link already issued can remain valid until expiration.
Bytes already received are outside server revocation. Extreme mobile content
uses a backend stream with a short-lived grant bound to the session, object,
rendition and warning acknowledgment. Resolve the grant held by the server
for that authenticated session and media on each stream request. Staff media always uses the authorized
backend stream. Staff explicitly request processed or original content with a
reason and current scope. Original access is warned. Staff streams bind the
single-use grant to the purpose, object, session and rendition and audit the
actual read. Each stream request rechecks current access and moderation before
serving bytes. No photo URLs, object keys or credentials go into case
projections, inbox notifications, audit or logs.

## HTTP behavior

Missing or invalid authentication returns `401` for protected routes. An
optional-authentication route still returns `401` for an invalid presented
credential. A known forbidden operation can return `403`. A private object
that the caller cannot discover returns the same `404` as a missing one.
Authentication and object authorization precede disclosure of version or state
conflicts. A known case may return a documented `409` conflict. Versioned
commands use a quoted positive integer in `If-Match`, with `428` for absence
and `409 VERSION_CONFLICT` for a stale revision. The claim race has a separate
`CASE_ALREADY_ASSIGNED` conflict without winner data. Follow relations,
message creation and upload completion use their own durable identity or
idempotency rules. See [ADR 0003](0003-idempotency-and-refresh.md) for retries,
concurrency and session rotation.

Send `Cache-Control: private, no-store` on private or projection-dependent
responses. Do not store another participant's exact location or private media
on disk by default. Clear sensitive state on logout and revocation. Message
polling rechecks current authorization and uses case- and grant-bound opaque
cursors ordered by `sent_at, id`. Public pagination binds its cursor to
canonical filters and sorting. Private cursors also bind to actor and view.
Cursors contain no sensitive fields. List defaults are 30 with a maximum of 100.
Public spatial requests over the configured area or 500 permitted points
return `ZOOM_IN_REQUIRED` before pagination.

Validate input DTOs with closed field allowlists and reject unknown enum values.
Clients treat an unfamiliar response enum as an unknown UI state and avoid
offering a transition based on it. The server evaluates all actions under
current rules. Schema and fixture checks cover the wire shapes. Later handler,
database, concurrency and device tests establish enforcement, race behavior,
retention, cache clearing and signed or streamed access.
