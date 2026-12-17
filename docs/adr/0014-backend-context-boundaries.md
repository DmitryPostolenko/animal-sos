# ADR 0014 — Backend context boundaries

Baseline: 3e5295a (#104). This is a target, **not** evidence that the implementation follows it. It changes packaging and the assignment of responsibilities, not product behavior, wire contracts or deployment. This ADR supersedes the target grouping in the [specification §11.2](../specification.md#112-module-boundaries) and [ADR 0006](0006-module-contracts.md). It does not remove the currently enforced package rules from ADR 0006 or [ADR 0013](0013-module-first-query-ports.md). One Go module, one PostgreSQL/PostGIS database, same API and worker entry points. Calls within an entry point use narrow Go interfaces, not internal HTTP.

## Business boundaries

- **Rescue**: what happens to one SOS? Owns cases, pair blocks, matches, assignments, communication rights, case conversations and attachments, response policy, case-specific outbox and operator tasks. Case, assignment, thread, media upload/grant and coordination task have distinct lifecycles; do not load them into a single aggregate. Cases, messaging and media remain individually testable sub-capabilities.
- **Participants**: who can participate and under which conditions? Identity and responder enrollment are separate sub-capabilities. Owns sessions, accounts, participation, effective vs proposed coverage and skills, verification and availability. Supplies current facts, not per-case authorization. Ordinary assistance does not require specialist approval. Pausing affects new claims, not continued access to a compatible assignment.
- **Moderation**: why intervene? Owns reports, decisions, appeals, notices and sanction policy. A report decision has no implicit case, content or account effect. For a separate sanction, the target owner performs its own transition.
- **Supporting capabilities**: Geo owns coverage, verified contacts and geocoding quotas; Workforce owns privileged access, scope, MFA, audit and privileged receipts; Delivery owns inbox, devices and push jobs; Erasure owns the durable journal and cleanup workflow, not all personal data.
- **Surfaces**: staff routes remain operator entry points, publicconfig a read-only composition. The remaining staff behavior goes to the owner of the action, not to an omniscient admin module. When implemented, support (M1) is separate and may not affect SOS priority or access. No new feature in this change.

Within each current binary, introduce a composition root per context only as
a vertical slice needs it. For example, a future
`internal/modules/rescue` can expose `contract` and keep application and
domain packages for its cases, conversations and attachments separate.
Adapters implement the calling use case's interfaces; applications and
domain packages do not import concrete sibling implementations. Amend the existing package guard when a slice first introduces a new layout. No bulk
package move, generic repository or runtime transport is required for this ADR.
The [context migration bridge](../backend-context-bridge.md) now checks actual
Go import edges and binds conversation, mobile Cases and mobile Media assembly under Rescue and
mobile responder-profile construction under Participants. It records the
proven claim/review gates and remaining shared data coupling without
changing database topology.

As of 2026-12-16, [Rescue Messaging](../../backend/internal/modules/messaging)
uses the direct layers from ADR 0013. The portable root receives its existing
application work units, and the PostgreSQL entry point binds the production
stores and caller-owned transactions. Only Rescue wiring constructs the
conversation assembly. Staff and Erasure receive their original typed
operations, not access to the adapter. [Moderation](../../backend/internal/modules/moderation)
also uses direct layers. Its root composes the existing Reports work unit;
PostgreSQL wiring binds the stores, Staff review and the worker's sealed
delivered marker. The [joint projection](../moderation-projection-boundary.md)
still executes the original statement. [Responders](../../backend/internal/modules/responders)
composes the existing read and write work units without a database driver.
Participants calls its PostgreSQL wiring for mobile registration and
Staff still passes its transaction to verification. The command-private
v1 fingerprint codec keeps the original stored digest format.
[Identity](../../backend/internal/modules/identity) likewise composes its
mobile operations without a database driver. PostgreSQL wiring preserves
the existing access checks and Staff and Erasure proof transactions. The
original encrypted replay format is preserved separately from HTTP.
[Notifications](../../backend/internal/modules/notifications) also uses
direct layers. The Inbox and device root composes typed operations;
PostgreSQL wiring preserves the existing worker, transaction-bound
Delivery contracts and contribution seal. That move does not change the
Rescue, Delivery or Moderation ownership of any scheduled operation.
[Deletion](../../backend/internal/modules/deletion) uses direct layers
for Erasure. The existing proof and confirmation ports compose its HTTP
surface; the PostgreSQL wiring preserves the same journal, queue,
transaction bindings and sealed contributions. The private v1 checkpoint
format preserves existing recovery artifacts.

As of 2026-12-17, [Rescue Media](../../backend/internal/modules/media)
uses direct layers. Rescue wires the optional mobile routes, while the
app retains object storage selection and the separate worker entry point.
Only PostgreSQL wiring binds the mobile work units, worker queues and
caller-owned Staff and Erasure transactions to the database adapter.
The original tracking statement and private access rules are unchanged.

[Staff](../../backend/internal/modules/staff) also has direct layers. Its
HTTP assembly receives typed work units and keeps operations in their
existing caller-owned transaction. [PostgreSQL wiring](../../backend/internal/modules/staff/wiring/postgres)
binds sessions, audit, owner contracts, bootstrap, pruning and Erasure's
grant retirement. Workforce still owns privileged access and receipts;
Staff routes remain surfaces for decisions owned by other capabilities.
The original request fingerprints and authenticated cursor formats survive
that packaging change.

[Rescue Cases](../../backend/internal/modules/cases) has the final direct
layout. Its portable route root accepts the existing search, scoped read
and mutation ports. [PostgreSQL wiring](../../backend/internal/modules/cases/wiring/postgres)
preserves the caller's Staff, conversation and Erasure transactions and
Cases worker bindings. The API projections, stored command fingerprints,
cursor formats and reciprocal SQL registrations retain their original bytes.
Mobile claim work uses a transaction-bound
[Participants profile lock](../../backend/internal/modules/participants/wiring/postgres/responder_profiles.go),
not a direct profile query in Rescue. Rescue does not receive profile data;
it still makes the case-specific award under the existing matching and locks.

The [award and shortlist registration](../backend-context-bridge.md#registered-award-and-shortlist-reads)
keeps the current Rescue decision separate from Staff discovery. It preserves
both joint reads in PostgreSQL and does not replace live grants with an
advisory projection.

[Suspension coordination](../backend-context-bridge.md#rescues-case-coordination-when-staff-suspends-an-account)
joins the existing Staff transaction. Rescue locks the cases and owns
release/handoff. Workforce authorizes every affected case and records the
receipt and audit. Participants.Identity owns the subsequent status write.

In [report review](../backend-context-bridge.md#report-review-locks-the-current-rescue-case-region),
Rescue owns the live case-region row lock on the existing Staff transaction,
after Moderation locks the report. Staff retains scope, replay, receipt and
audit; Moderation still owns the report decision and notice.

All checked modules now use direct layers; this does not remove shared
database coupling.

The current `cases`, `messaging` and `media` capabilities become Rescue
sub-capabilities. `identity` and `responders` become Participants.
`notifications` supplies Delivery and the Rescue-owned response policy
and case outbox. `staff` supplies Workforce and operator adapters, with
task lifecycle in Rescue and sanction decisions in Moderation.
`deletion` supplies Erasure; Geo remains independent and publicconfig
remains a read surface.

## Proposed single writer per physical table (not current writer inventory)

The [checked table inventory](../../backend/internal/architecture/testdata/context-ownership.md) is the source of truth for the mapping.

**Exceptions to register and retire, not permissions for new writes:** [`responder_case_matches`](../../backend/db/migrations/0023_volunteer_onboarding.sql) joins account/profile, geography, precise case position and both block directions. A stale projection may shortlist candidates, never authorize. The claim path must recheck current eligibility under the existing ordering. Keep strict transactions for pair block plus release and handoff, credential/skill changes plus incompatible releases, staff actions plus audit and receipt. Preserve triggers and CTEs for task retirement, grant invalidation, direct inbox production, device revocation and deletion/restore while owner methods replace direct writes. Outbox jobs reference case events. Lease/ack through Rescue even if a delivery worker executes the job. Staff-issued media grants belong to Rescue.Media; Workforce supplies scoped authority. Moderation notices stay with the decision and are not transport jobs.

The [inventory guard](../../backend/internal/architecture/context_ownership_test.go)
checks the canonical `CREATE TABLE public.<name> (` declarations in committed
migration files. It does not inspect a live database, handle arbitrary DDL,
or certify who currently writes. A future rename or drop must update the
validation alongside the migration.

The separate [Rescue writer guard](../../backend/internal/architecture/rescue_writer_guard_test.go)
checks production Go INSERT/UPDATE/DELETE sites for `outbox_jobs`,
`operator_tasks` and `case_response_observations`, including generated
sqlc methods and writable CTEs. Cases, Messaging and Media are the same
Rescue owner. Each existing foreign site has an exact, retireable entry in
the [write exception ledger](../../backend/internal/architecture/testdata/rescue-write-exceptions.md).
It does not guard any other table or database-native effect. For the fixed
case-erasure batch, Cases contributes only its exact outbox (slot 2) and
observation (slot 4) deletes. Trusted infrastructure validates the sealed
contributions; Erasure retains the original batch and transaction. The separate
account-erasure batch uses Cases’ sender-scoped outbox DELETE at slot 3.
The bounded Rescue writer ledger currently has no foreign Go sites. See the
[case-erasure boundary evidence](../erasure-observation-batch.md).
The separate [TrackMedia mixed operation](../erasure-track-media-boundary.md)
combines Erasure-owned link selection/INSERT and the sealed Rescue.Media
registry UPDATE in the original statement and transaction. Its narrow joint
registration does not modify the Rescue guard or claim separate databases.
The [moderation notice projection](../moderation-projection-boundary.md)
retains one joint statement between Moderation and Delivery. Moderation
supplies the sealed marker UPDATE; Delivery retains pending selection,
inbox INSERT and polling on the original pool. Separate databases and
recipient access are unchanged.

## Order and gates

1. Document current route and job to owner to mutation to rollback/assertion; keep the three-column operation map parser compatible. Register shared reads, foreign writes, FK/trigger effects, grant and journal exceptions with owner, retirement condition and test. Negative fixtures must reject an unregistered operation, disallowed implementation import and foreign writes including writable CTEs.
2. Freeze current behavior before moving code. For each slice, characterize the affected path before moving it: a failed audit/receipt after a successful notice write; replay after scope change; double claim and the block/message race; replacement with a failing outbox insert; visibility and re-grant; journal recovery. Extend existing [report](../../backend/internal/integration/reports_test.go), [assignment](../../backend/internal/integration/case_lifecycle_test.go) and [sanction](../../backend/internal/integration/moderation_actions_test.go) tests where coverage is missing. Failures roll back as today; explicit durable denials are not generic successes.
3. Move only decide_report first. Current authority, scope, elevated authentication and replay remain outside the report transition, in that order as required today. One owner applies a pending-only decision and one notice. Receipt and audit remain in the same physical transaction. No sanctions, appeal changes, renames or API changes.
4. Appeals and manual replies separately; then profile/assignment, visibility, distinct sanctions, case outbox/task lifecycle, delivery, erasure/restore. Each change removes an explicitly listed exception and retains a no-data-migration rollback.
5. Per-owner direct layers only as needed: contract, domain, application, transport, infrastructure and wiring. Only composition imports implementations. A local workflow composes owner operations in the same transaction. No generic data service, driver types in business contracts or nested module internal directories. Enforce isolation with import and SQL ownership checks, not naming. The initial inventory test does not enforce SQL ownership; the three-table Rescue guard is the first enforcement cohort. Extract only when every affected cross-owner transaction, FK, trigger, projection, timeout, deduplication and recovery guarantee has a replacement. A stateless push transport is a better first trial than moving authorization out of process.
