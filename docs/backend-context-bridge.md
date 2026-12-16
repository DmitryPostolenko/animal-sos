# Backend context migration bridge

This is an incremental packaging bridge for [ADR 0014](adr/0014-backend-context-boundaries.md)
and [ExecPlan 081](plans/completed/081-backend-context-boundaries.md).
It retains the same Go module, API and worker entry points, shared
PostgreSQL/PostGIS, and the existing physical transactions. It does not
introduce internal HTTP, shared generic repositories or an extraction project.

## Current packages and their destination

| Target | Current source | First boundary / current limit |
| --- | --- | --- |
| Rescue | cases, messaging, media; case-specific response policy currently in notifications | SOS lifecycle, assignments, case access, chat and attachments with distinct domain lifecycles. Conversation and mobile Cases assembly are under Rescue. Cases, Messaging and Media still own their existing layers and SQL. |
| Participants | identity, responders | Credentials/session and enrollment/eligibility remain distinct. Supply facts through contracts and never infer permission to touch a case from an active account alone. |
| Moderation | moderation plus sanction policy currently coordinated at staff surfaces | Reports, decisions, notices, policy; the target owner still applies case, message, media or account changes. |
| Supporting capabilities | geo, staff (Workforce), notifications (Delivery), deletion (Erasure) | Geo supplies coverage; Workforce retains authorization, scope, MFA, receipt and audit; Delivery owns inbox/push; Erasure owns journal, workflow and tracked links. |
| Surfaces / future Support | staff HTTP, publicconfig; paid Support (M1) not implemented here | Staff is a surface, not the owner of SOS decisions. Publicconfig remains a read-only composition. Future Support must not affect SOS access or priority. |

The [checked production import inventory](../backend/internal/architecture/testdata/context-dependencies.md)
covers each direct package edge from app composition or between capabilities.
At exact #142 it found 110 distinct edges: 99 contracts and 11 app-assembly
imports. After the first Rescue bridge (#143) it found 114. The current bridge finds
115: 101 contracts, 12 app-assembly imports and two concrete Rescue assembly
imports. The three new composition
edges are explicit: app to Rescue PostgreSQL wiring, and Rescue wiring to the
Cases and Messaging entry points. The fourth new edge is the Participants
contract used as an input. The next assembly adds only the existing Geo
coverage contract into Rescue wiring. No new foreign implementation imports.

At #142, the concentrated bindings in [configureAPI](../backend/internal/app/api.go)
and [configureWorker](../backend/internal/app/worker.go) are legal,
but they still expose internal coordination choices at top-level application
assembly. For example, responders are bound to Identity, Geo, Cases
revocation and Delivery notice creation, and Staff binds both owners and
entry-point decisions on the same transaction. Merely observing contract
imports is not evidence that their SQL crosses no boundaries. In particular,
the Rescue response-deadline and stalled/no-candidates decisions still live
in Delivery's [response job code](../backend/internal/modules/notifications/internal/application/job/response.go);
that is a known target ownership gap despite compliant Go imports.

## First composed slice: Rescue conversation

[Rescue PostgreSQL wiring](../backend/internal/modules/rescue/wiring/postgres/conversations.go)
constructs the existing Messaging module and injects Cases' existing
LockForMessage. The app passes the old pool, active-account contract binder,
feature flag and mobile/Staff keys in the same startup step. No forwarding
application service or new public business contract is added. The old
Messaging object still registers its routes and supplies the Staff history
reader. The Staff scope, private read authorization and audit are unchanged.

The real send path takes the same account, Case and sender locks, rechecks
the current assignment/grant, and persists message, event, outbox job and
idempotency receipt in its original transaction. Proof covers the exact
Case lock via pg_blocking_pids, one commit plus same-key replay, late outbox
failure rollback, current participant grants and failed Staff audit withholding
private text. [Messaging's bound Store](../backend/internal/modules/messaging/internal/infrastructure/postgres/store.go)
and the [Case lock](../backend/db/queries/case_assignments.sql) are unchanged.
The direct Rescue layout is checked; other business layers cannot import
its concrete wiring. Rollback is a code revert with no state migration.

## Second composed slice: mobile Cases registration

[Rescue mobile Cases wiring](../backend/internal/modules/rescue/wiring/postgres/mobile_cases.go)
takes the existing Cases constructor and its one route-group registration.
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

## Remaining coupling before any storage split

| Boundary | Concrete evidence | Requirement before stronger isolation |
| --- | --- | --- |
| Rescue claim ↔ Participants/Geo | [Eligibility/matching view](../backend/db/migrations/0023_volunteer_onboarding.sql), [assignment query](../backend/db/queries/case_assignments.sql), [award command](../backend/internal/modules/cases/internal/application/command/assignment.go). Active accounts, approved capability/coverage, precise geometry and pair blocks enter the shared decision. | Prove authoritative eligibility at award time and preserve single winner, release and recheck ordering. A delayed shortlist may not authorize a claim. |
| Rescue chat/block ↔ Participants/Workforce | [Message grant/history SQL](../backend/db/queries/case_messages.sql), [block workflow](../backend/internal/modules/cases/internal/application/command/blocks.go), [privacy history view](../backend/db/migrations/0021_deletion_retention.sql). Block, assignment release, account deletion, and Staff authorization/audit can hide existing text or invalidate cursors. | Preserve fenced reads and message-send/deny atomicity. Do not cross the boundary with raw private content or replace immediate invalidation with an unreviewed projection. |
| Rescue/Moderation ↔ Delivery | [Job projections and triggers](../backend/db/migrations/0015_operator_tasks.sql), [operator signal lock/reciprocity evidence](operator-signal-handoff.md), [joint moderation projection](moderation-projection-boundary.md). Case/job/event locks and leases, scoped inbox writes, moderation snapshot and marker remain transactional. | Carry original timing, lease fences, statement snapshot/conflict and recipient semantics. Preserve or replace FK/cascade and audience checks explicitly; no network hop inserted under a lock. |
| Rescue.Media ↔ Erasure/Participants | [Media grant and object triggers](../backend/db/migrations/0016_media.sql), [joint TrackMedia](erasure-track-media-boundary.md), [deletion journal triggers](../backend/db/migrations/0021_deletion_retention.sql). Account and Case changes fence objects/grants; tracking and registry scheduling share one statement. | Specify immutable object/lease identity, stale writer fencing and rollback. Preserve serializable journal recovery plus scope and retention; verify real snapshot restore before changing topology. |
| Workforce ↔ other owners | [Startup assembly](../backend/internal/app/api.go), [scope/replay/last-admin policy](../backend/internal/modules/staff/internal/application/moderation_account.go), [report rollback witnesses](../backend/internal/integration/reports_test.go). Authorization, target transition and receipt/audit share outcomes. | Do not move permission/receipt into the target business owner. Preserve audit rollback, durable denials, current-scope replay and last-admin ordering. |

This list is a targeted migration queue, not an exhaustive SQL or trigger
inventory. The separate Rescue writer guard's zero foreign Go sites covers
only outbox_jobs, operator_tasks and case_response_observations for its
recognized operations. It does not establish isolation for other tables,
database effects, or deployment.
This bridge has no SQL and adds no writer roots; an eventual physical move
must migrate the writer census in the same narrowly scoped PR. The registered TrackMedia and Moderation
statements still intentionally execute jointly.

## Next bounded slice, not part of ExecPlan 120

Consider the Participants mobile responder-profile construction from
[configureAPI](../backend/internal/app/api.go), not a move of accounts or
eligibility SQL. The existing Responders module already accepts explicit
account, Geo area, Rescue revocation and Delivery notice binders. Keep
Geo, Rescue and Delivery implementations outside Participants, inject their
existing narrow adapters at startup, and preserve the same transaction
and Staff review binding. If separating constructor and Staff registration
would force a new generic facade, document the blocker instead.

Test exact current profile creation, proposed vs effective coverage,
review ordering, verify/revoke replay, incompatible assignment handoff,
and the existing late-journal/audit/outbox rollback appropriate to the
selected boundary. Use real synthetic
[onboarding](../backend/internal/integration/volunteer_onboarding_test.go)
and [assignment policy](../backend/internal/integration/assignment_policy_test.go)
with the actual compiled API. A safe import-ledger delta and a code-only
revert are required. Rescue's remaining Delivery response policy and each
shared data edge still require distinct evidence and review. Separate
databases require a separate accepted design; no extraction is claimed here.
