# Backend context migration bridge

This is an incremental packaging bridge for [ADR 0014](adr/0014-backend-context-boundaries.md)
and [ExecPlan 081](plans/completed/081-backend-context-boundaries.md).
It retains the same Go module, API and worker entry points, shared
PostgreSQL/PostGIS, and the existing physical transactions. It does not
introduce internal HTTP, shared generic repositories or an extraction project.

## Current packages and their destination

| Target | Current source | First boundary / current limit |
| --- | --- | --- |
| Rescue | cases, messaging, media; case-specific response policy transitioning from notifications | SOS lifecycle, assignments, case access, chat and attachments with distinct domain lifecycles. Rescue assembles conversations, mobile Cases and mobile Media. Cases, Messaging and Media still own their existing layers and SQL. |
| Participants | identity, responders | Responder-profile assembly is now under Participants; credentials/session and enrollment/eligibility remain distinct. Supply facts through contracts and never infer permission to touch a case from an active account alone. |
| Moderation | moderation plus sanction policy currently coordinated at staff surfaces | Reports, decisions, notices, policy; the target owner still applies case, message, media or account changes. |
| Supporting capabilities | geo, staff (Workforce), notifications (Delivery), deletion (Erasure) | Geo supplies coverage; Workforce retains authorization, scope, MFA, receipt and audit; Delivery owns inbox/push; Erasure owns journal, workflow and tracked links. |
| Surfaces / future Support | staff HTTP, publicconfig; paid Support (M1) not implemented here | Staff is a surface, not the owner of SOS decisions. Publicconfig remains a read-only composition. Future Support must not affect SOS access or priority. |

The [checked production import inventory](../backend/internal/architecture/testdata/context-dependencies.md)
covers each direct package edge from app composition or between capabilities.
At exact #142 it found 110 distinct edges: 99 contracts and 11 app-assembly
imports. After Rescue's conversation and Cases bridges (#143 and #144) it found
114 and 115. The current bridge finds 128: 110 contracts, 14 app-assembly
imports, three concrete Rescue assembly imports and one Participants assembly
import. The first Rescue slice added three composition edges: app to Rescue PostgreSQL wiring, and Rescue wiring to the
Cases and Messaging entry points. Its fourth edge is the Participants
contract used as an input. The next assembly adds only the existing Geo
coverage contract into Rescue wiring. The Participants slice adds its app
entry, its existing Responders constructor plus four existing typed ports.
Moving Messaging to direct layers redirects the app and Rescue construction
edges to its PostgreSQL assembly without increasing the edge count. Moving
Moderation redirects the app edge and Moderation's Identity binder to its
PostgreSQL assembly; it adds no edge from Staff or Delivery to an adapter.
The direct Responders layout binds the existing Participants assembly to
Responders PostgreSQL wiring. Its command-private fingerprint package uses
the existing Geo point contract, adding one package edge without a new
capability dependency. Identity's app edge now points to its PostgreSQL
wiring, leaving the edge count and typed Staff and Erasure bindings intact.
Notifications similarly points the app at PostgreSQL wiring. Its Rescue
and Moderation transaction and worker handoffs use the same contracts.
Erasure's app edge also points to its PostgreSQL wiring. The driver-free
route entry adds a package edge to the existing Identity proof contract,
not a new capability dependency. Media keeps its app edge for object
storage and adds three edges: app to its PostgreSQL wiring and Rescue
assembly to that wiring and the existing Media object contract. Staff's
app edge points to its PostgreSQL wiring. Its HTTP response mappings add
one edge to the existing Responder view contract, not a new dependency
between capability implementations. Cases now points app and Rescue
composition at its PostgreSQL wiring. Its command-private fingerprint codec
adds an edge to the same Geo point contract. Neither change adds a foreign
concrete dependency in a business layer.

At #142, the concentrated bindings in [configureAPI](../backend/internal/app/api.go)
and [configureWorker](../backend/internal/app/worker.go) are legal,
but they still expose internal coordination choices at top-level application
assembly. For example, responders are bound to Identity, Geo, Cases
revocation and Delivery notice creation, and Staff binds both owners and
entry-point decisions on the same transaction. Merely observing contract
imports is not evidence that their SQL crosses no boundaries. In particular,
the candidate-set/inbox statement is still shared. The [stalled sweep](#stalled-sweep-ownership)
has since moved to Cases, while Delivery retains its timer and outer transaction.

## First composed slice: Rescue conversation

[Rescue PostgreSQL wiring](../backend/internal/modules/rescue/wiring/postgres/conversations.go)
constructs the [Messaging PostgreSQL assembly](../backend/internal/modules/messaging/wiring/postgres)
with Cases' existing LockForMessage. The app passes the same pool,
active-account contract binder, feature flag and mobile/Staff keys in the
same startup step. Only the driver assembly binds reads, sends, Staff
history, message moderation and erasure to PostgreSQL. The [portable root](../backend/internal/modules/messaging/module.go)
composes its direct layers over existing typed ports. Its [HTTP test](../backend/internal/modules/messaging/module_test.go)
uses no database. Cursor serialization stays in the codec with
[bidirectional compatibility checks](../backend/internal/modules/messaging/infrastructure/cursor/cursor_test.go).
The Staff scope, private read authorization and audit are unchanged.

The real send path takes the same account, Case and sender locks, rechecks
the current assignment/grant, and persists message, event, outbox job and
idempotency receipt in its original transaction. Proof covers the exact
Case lock via pg_blocking_pids, one commit plus same-key replay, late outbox
failure rollback, current participant grants and failed Staff audit withholding
private text. [Messaging's bound Store](../backend/internal/modules/messaging/infrastructure/postgres/store.go)
and the [Case lock](../backend/db/queries/case_assignments.sql) are unchanged.
The direct Rescue layout is checked; other business layers cannot import
its concrete wiring. Rollback is a code revert with no state migration.

## Second composed slice: mobile Cases registration

[Rescue mobile Cases wiring](../backend/internal/modules/rescue/wiring/postgres/mobile_cases.go)
takes the [Cases PostgreSQL constructor](../backend/internal/modules/cases/wiring/postgres/module.go)
and its one route-group registration.
The app hands it the same pool, Identity account and Geo coverage binders,
reporting flag, policy versions and key at the original startup position.
It does not give Rescue a concrete Geo, Identity or Responders implementation.
Cases still selects eligibility from the current database and owns the
transaction, claim, history and outbox; Staff still binds its own existing
scope and duties.

The real claim gate covers 20 eligible contenders and one award, ineligible
and blocked actors, a live suspension and held Case lock, correct retry and
release. A late outbox failure must restore the target's case, outbox,
event, assignment and receipt tuples, leave a same-reporter control case
unchanged, and let the same request key succeed once. The composition has
one registration and no data change; revert its wiring if parity fails.

## Third composed slice: Participants responder profiles

[Participants PostgreSQL wiring](../backend/internal/modules/participants/wiring/postgres/responder_profiles.go)
constructs one existing Responders module. The app injects the unchanged
transaction binders: Identity account, Geo area, Rescue case eligibility
revocation and Delivery review notice. Participants owns local assembly
without importing those concrete adapters, moving account storage, or
adding a new policy. It returns the existing module and that same module's
mobile registration method; no driver-bearing result or new facade.

App construction remains before Conversations and Staff; the mobile mount
remains between Geo and Moderation. Staff still uses the existing
volunteers.Bind value and Responders applicant reads, unchanged. The
compiled API proves profile creation and proposal replacement, current
effective vs proposed coverage, scoped/MFA review and replay, selective
release and handoff, and a late audit fault that rolls back every
participating profile/case/outbox tuple and receipt. Removing the
composition delegation requires no state change.

## Private attachments: Rescue mobile Media

[Rescue mobile Media wiring](../backend/internal/modules/rescue/wiring/postgres/mobile_media.go)
registers the same five private routes only when storage exists. The API
supplies the same Identity binder, pool, storage, key and reporting switch.
[Media's root](../backend/internal/modules/media/module.go) accepts typed work
units. A [separate worker](../backend/internal/modules/media/worker.go)
receives queue work, cleanup and retention ports. Its processing and object
I/O remain outside the database work units. The app still binds Staff
decisions and Erasure to the caller's transaction through [Media PostgreSQL
wiring](../backend/internal/modules/media/wiring/postgres). The [joint
TrackMedia statement](erasure-track-media-boundary.md) is unchanged.

### Participants profile lock for a Rescue claim

The [mobile claim work](../backend/internal/modules/cases/infrastructure/postgres/case_lock.go)
passes its existing transaction to the [Participants owner binder](../backend/internal/modules/participants/wiring/postgres/responder_profiles.go).
Responders uses the same profile row lock as its own profile changes and
does not return the row to Rescue. Missing profiles still go through the
ordinary claim decision. The account, profile, pair, and case/region lock
ordering stays the same. Rescue rechecks the shared matching view for the
actual case before awarding it; this does not make the shortlist authoritative
or remove shared-database matching.

### Registered award and shortlist reads

Both operations still use the live PostgreSQL matching view, but they
answer different questions:

| Binding | Authorities and evidence |
| --- | --- |
| [Rescue award lookup](../backend/internal/modules/cases/infrastructure/postgres/assignment.go) | The original `MayClaimCase` query is the current case-specific eligibility check for both mobile claim and Staff appointment. It is called on the locked transaction and does not alone grant the assignment. Rescue still owns the status, version, active grant, and atomic award. |
| [Scoped Staff shortlist](../backend/internal/modules/cases/infrastructure/postgres/staff/case_reader.go) | Advice for choosing a responder, not authorization for a later write. The same query reads the matching view and Participants display name under the existing Staff region scope. The result, cursor, version check and audit are unchanged. A case version can be unchanged after a volunteer is paused or suspended; Staff must recheck on award. |

The bounded [registration](../backend/internal/architecture/assignment_matching_registration_test.go)
pins these two statements and their existing executors and uses. It does not
replace the shared view or register every matching consumer. Current chat,
media and inbox grants are not discovery projections and must continue using
live eligibility. Availability blocks new assignments, not access to an
otherwise-compatible existing assignment. Delivery still uses one snapshot
for its candidate-set materialization and inbox write. Do not substitute a
stale shortlist for any of these decisions. Scope and deletion also keep
the Staff shortlist itself out of a public or shared cache.

### Rescue's case coordination when Staff suspends an account

[Rescue](../backend/internal/modules/cases/application/command/suspension.go)
supplies the same ordered and locked open case summaries, then performs the
original release or handoff for the authorized case IDs. Staff still checks
scope and the version of every case before any coordination. A missing
assignment takes the same handoff branch; all branches use the existing
transaction and clock. Only after Rescue succeeds does Participants.Identity
change account status; its session revocation, the Staff receipt and audit,
case events, and tasks still commit or roll back together. No stale
projection may stand in for these locks or immediate effects.

### Report review locks the current Rescue case region

Staff first locks the report through Moderation, using the original joined
scope read. For a case-linked report, [Rescue](../backend/internal/modules/cases/infrastructure/postgres/staff/case_actions.go)
then takes the same scoped case row lock on the **same Staff transaction**.
The case can move regions between the two reads. Staff must therefore check
the current scope before replay, and retain the report and case locks through
receipt and audit. Moderation still owns the decision and notice, and
the original joined result and page reads remain intentionally shared.

### Media owns the Staff grant target

[Media](../backend/internal/modules/media/infrastructure/postgres/staff_grant_target.go)
selects and locks the current scoped object using the original joint SQL on
the caller's Staff transaction. Staff still owns its scope, step-up checks,
grant token, audit and the final target reread after object I/O. The same
case, media and upload locks, rendition selection and expiry bounds apply.
This is not a storage split or a cacheable authorization decision.

### Media and Messaging own the locks for Staff content moderation

Staff still finds and locks the scoped Rescue case first. The same bound
[Media](../backend/internal/modules/media/infrastructure/postgres/moderation.go)
and [Messaging](../backend/internal/modules/messaging/infrastructure/postgres/staff_moderation.go)
ports now lock their own content rows in the calling Staff transaction, and
apply only policy-approved effects after replay. Staff still owns scope,
step-up, receipt and audit, and the original delivery retirement sequence
remains. Joined content discovery and queue reads are unchanged.

### Identity owns the moderation account lock

The [Identity adapter](../backend/internal/modules/identity/infrastructure/postgres/staff_status.go)
now acquires the existing account row lock and returns its summary on the
existing Staff transaction. Staff still checks current scope, the last-admin
guard and replay in the original order; Rescue coordinates cases before any
approved Identity status change, and Staff still records the receipt and audit.
The joined regional scope projection and read-only Moderation queries remain.

### Staff retry uses Rescue's parent case and region lock

Delivery still discovers and projects the scoped job, and owns push writes.
Before writing or replaying either job source, Staff calls the existing
transaction-bound Cases adapter to lock the current parent case and region.
The [original scoped query](../backend/internal/modules/cases/infrastructure/postgres/staff/retry_case.go)
remains a separate share lock before the job, with the same scope and
missing-row result. Rescue still owns case job writes; the job projection,
lease authorities, receipt and audit stay where they were. A caseless job
does not take a case lock. This does not split the joint job projections.

## Remaining coupling before any storage split

| Boundary | Concrete evidence | Requirement before stronger isolation |
| --- | --- | --- |
| Rescue claim ↔ Participants/Geo | [Eligibility/matching view](../backend/db/migrations/0023_volunteer_onboarding.sql), [assignment query](../backend/db/queries/case_assignments.sql), [award command](../backend/internal/modules/cases/application/command/assignment.go). Active accounts, approved capability/coverage, precise geometry and pair blocks enter the shared decision. | Prove authoritative eligibility at award time and preserve single winner, release and recheck ordering. A delayed shortlist may not authorize a claim. |
| Rescue chat/block ↔ Participants/Workforce | [Message grant/history SQL](../backend/db/queries/case_messages.sql), [block workflow](../backend/internal/modules/cases/application/command/blocks.go), [privacy history view](../backend/db/migrations/0021_deletion_retention.sql). Block, assignment release, account deletion, and Staff authorization/audit can hide existing text or invalidate cursors. | Preserve fenced reads and message-send/deny atomicity. Do not cross the boundary with raw private content or replace immediate invalidation with an unreviewed projection. |
| Rescue/Moderation ↔ Delivery | [Job projections and triggers](../backend/db/migrations/0015_operator_tasks.sql), [operator signal lock/reciprocity evidence](operator-signal-handoff.md), [joint moderation projection](moderation-projection-boundary.md). Case/job/event locks and leases, scoped inbox writes, moderation snapshot and marker remain transactional. | Carry original timing, lease fences, statement snapshot/conflict and recipient semantics. Preserve or replace FK/cascade and audience checks explicitly; no network hop inserted under a lock. |
| Rescue.Media ↔ Erasure/Participants | [Media grant and object triggers](../backend/db/migrations/0016_media.sql), [joint TrackMedia](erasure-track-media-boundary.md), [deletion journal triggers](../backend/db/migrations/0021_deletion_retention.sql). Account and Case changes fence objects/grants; tracking and registry scheduling share one statement. | Specify immutable object/lease identity, stale writer fencing and rollback. Preserve serializable journal recovery plus scope and retention; verify real snapshot restore before changing topology. |
| Workforce ↔ other owners | [Startup assembly](../backend/internal/app/api.go), [scope/replay/last-admin policy](../backend/internal/modules/staff/application/moderation_account.go), [report rollback witnesses](../backend/internal/integration/reports_test.go). Authorization, target transition and receipt/audit share outcomes. | Do not move permission/receipt into the target business owner. Preserve audit rollback, durable denials, current-scope replay and last-admin ordering. |

This list is a targeted migration queue, not an exhaustive SQL or trigger
inventory. The separate Rescue writer guard's zero foreign Go sites covers
only outbox_jobs, operator_tasks and case_response_observations for its
recognized operations. It does not establish isolation for other tables,
database effects, or deployment.
This bridge has no SQL and adds no writer roots; an eventual physical move
must migrate the writer census in the same narrowly scoped PR. The registered TrackMedia and Moderation
statements still intentionally execute jointly.

## Fourth slice: Rescue response deadline

Delivery still gates applicability, due time and an existing signal in its
[event worker](../backend/internal/modules/notifications/application/job/outbox.go).
It calls a single typed operation on the existing Cases binding inside
`Queue.Work`. The [Rescue command](../backend/internal/modules/cases/application/command/response_deadline.go)
rechecks the original candidate view, then leaves the observation untouched
for `no_response` or writes `no_candidates` with the original generation
and exact deadline. It records the same operator signal before Delivery's
acknowledgement. Only the candidate query can report the scoped missing-read
outcome; observation and signal errors still propagate. The query, reciprocal
operator signal statement, acknowledgement, dispatch, stalled sweep, worker
wiring and transaction are unchanged. This adds no import edge or writer
site. The bounded call-path census covers the Cases and notifications
packages; it does not imply global read ownership or storage independence.

[Real OperatorResponse evidence](../backend/internal/integration/operator_response_test.go)
checks both outcomes, unchanged observations, replay and competing workers.
A dedicated [late acknowledgement witness](../backend/internal/integration/response_observation_test.go)
sees the response observation, task, event and reporter inbox in the original
transaction before failing the acknowledgement. It proves that the original
lease, observation row version and effects roll back and that the same token
commits them once afterward.

## Fifth slice: Rescue records empty dispatch

Delivery keeps [the original candidate statement](../backend/db/queries/notification_jobs.sql):
one materialized candidate set supplies the inbox insertion and the returned
existence fact. An existing inbox conflict does not turn a present candidate
into an empty result. Only a false result calls Rescue through the existing
Cases transaction binding. The [Rescue command](../backend/internal/modules/cases/application/command/empty_dispatch.go)
writes the current-generation observation with no due time, then signals at
the original case event timestamp. A technical error still stops the worker
before acknowledgement. The sole selector, positive observation and deadline
scheduling, current/evaluated gates, acknowledgement, rollback, and shared
signal SQL did not move. Neither did the deadline command or stalled sweep.

[Real acknowledgement-failure evidence](../backend/internal/integration/empty_dispatch_test.go)
checks both dispatch outcomes. A targeted trigger sees the empty dispatch's
physical nil-due observation, task at the source time, event and reporter
inbox before failing DONE. The original lease and all effects roll back;
retry, stale token and a restored completed dispatch preserve one result.
The independently processed eligible case's observation, responder inbox
and scheduled job remain unchanged.

## Sixth slice: Rescue records a dispatch with candidates

Delivery still runs the same indivisible candidate-set/inbox statement, and
its existence flag still selects the positive command even when the inbox
already contains that notice. [The Cases command](../backend/internal/modules/cases/application/command/candidate_dispatch.go)
receives only the fenced case/event/generation, source time, urgency and two
configured timing values. It picks the existing urgent or standard window,
records the waiting observation with that exact due, then schedules the job
at the same due in the existing transaction. Delivery no longer receives
the low-level observe or schedule methods in its bound interface. The
original configuration, stalled rule, empty outcome, response-deadline
evaluation, SQL, locks, replay and acknowledgement are unchanged.

[Real scheduling evidence](../backend/internal/integration/response_schedule_test.go)
proves rollback after the candidate inbox, waiting observation and exact
deadline child are visible but before acknowledgement. A separate fresh
dispatch reaches both actual conflicts (candidate inbox and deadline key),
preserving those rows and committing the waiting observation with its
original due. [OperatorResponse](../backend/internal/integration/operator_response_test.go)
covers urgent/standard durations, stale work and the unchanged empty path.

## Stalled sweep ownership

[ExecPlan 125](plans/completed/125-stalled-sweep-characterization.md)
characterizes the [stalled sweep](stalled-sweep-boundary.md), including real
PostgreSQL threshold bands, scope, bounded order, independent held row locks,
and rollback of the whole sweep. The Cases command now owns the original
selection and ordered signals. Delivery keeps the timeout, cadence and outer
Work transaction after inbox processing. The reciprocal signal is unchanged.
The sweep is not another leased job and this boundary does not imply
independent storage.
