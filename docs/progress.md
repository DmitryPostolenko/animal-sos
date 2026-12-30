# Progress

Updated 30 December 2026.

## Current state

The [post-refactor audit](post-refactor-audit.md) describes the original
findings. [Plans 149–155](implementation-plan.md#post-refactor-corrections)
cover V1, A1–A7 and B1–B8 with local checks. The [M0 checklist](release/m0-checklist.md)
still requires field evidence. The [optimized Android rehearsal](test-evidence/optimized-android-journey.md)
followed one report through interrupted publication, photo approval, chat,
loss of eligibility, replacement and a concrete outcome. A cold start also
rotated an expired access session. Only the instrumented client used local
trust and test-library rules. Repeat on the approved field candidate.

[Recovery and deletion](plans/completed/155-recovery-and-deletion.md)
checks access on an isolated recovery target and exercises the API and worker
under the restricted runtime role. The optional [deletion site](runbooks/user-deletion.md)
was exercised on a private Docker network with synthetic text and mail.
It remains disabled by default. Hosted recovery, approved public text, a
monitored escalation channel and live HTTPS verification remain open.

[Staff coordination](plans/completed/154-coordination-consistency.md)
keeps review requests in the operator queue independently of delivery lag.
Staff history presents both visibility event names consistently. The API
and worker use the same configured response windows. Follow the
[upgrade procedure](runbooks/deployment.md) for historical handoffs.

[Stalled case follow-up](plans/completed/153-stalled-outreach.md)
adds private, fixed prompts and participant replies to the active incident.
Staff distinguish inbox posting from a reply. This requires compatible
mobile and staff clients and a staffed queue. No external delivery is involved.

[Operator continuity](plans/completed/152-operator-continuity.md)
adds regional review for restricted intake and an assignment hold with an
explicit recovery action. Voluntary release leaves an operator notice even
after a new claim. Restoring a region resumes newly identified missed waves
under current matching rules. Historical generic skips lack that evidence.

[Staff moderation](plans/completed/151-staff-moderation-context.md)
ties unsent changes to the current view and keeps uncertain results available
within the session. A scoped moderator can request just the reported message
during an open review or appeal. Each successful read requires a reason and
committed audit entry. The UI tests use a mock transport. The server checks
use a disposable local database.

[Mobile report recovery](plans/completed/150-mobile-report-recovery.md)
keeps the original observation through a busy retry. On a confirmed publication
conflict the owner can explicitly archive a local read-only copy. New empty drafts
take their observation time from the first report input. A returning photo
selection requires a fresh access check. The photo harness uses synthetic
adapters and covers interrupted selection only.

[ASOS-077](plans/completed/074-migration-integrity-and-delivery-health.md)
covers migration digests and scoped delivery health.
[Local recovery](release/candidate-rehearsal.md) used a synthetic candidate.
The backend now uses [direct module layers](backend-context-bridge.md).
[Android release optimization](plans/completed/148-android-release-optimization.md)
was exercised offline. A signed field candidate and physical acceptance remain open.

[ASOS-076](plans/completed/073-offline-draft-recovery.md) — During uncertain
restoration, report edits use an isolated guest slot. Pending mobile chat
sends stay protected on-device and require fresh authorization and an explicit
retry with the same command. Android host tests and Android/iOS compilation
passed. Photo recovery and native device acceptance remain separate.

[ASOS-075](plans/completed/072-staff-case-links.md) — Operator case links
restore case and queue filters through fresh scoped reads. The named region
filter retains the saved route without broadening its scope. Workflow tests
verify reload, Back/Forward, and access loss.

[ASOS-074](plans/completed/071-simple-query-boundaries.md) — Public configuration
projects the same typed response without a synthetic domain layer. The
[verified leaf boundary](adr/0010-simple-query-boundaries.md) keeps query and
transport wiring and excludes mutation and database dependencies. Local
regression and integration checks passed.

[ASOS-073](plans/completed/070-staff-case-contracts.md) — The [staff case contract](adr/0009-staff-case-contracts.md) now carries typed detail and history from PostgreSQL to the HTTP handlers. The staff UI consumes generated OpenAPI types. Ten responses from the local API matched their schemas, including a replay, denied access and a completed case before and after the deletion marker.

[ASOS-072](plans/completed/069-mobile-feature-clients.md) — The [mobile graph](adr/0008-mobile-feature-clients.md) binds independent feature clients, one session coordinator and explicit draft and cache adapters. Concurrent inbox and reporter requests reused one refresh and preserved the edit. Local Android and iOS tests covered Room reopen. Android also verified isolation between pilot namespaces.

[ASOS-071](plans/completed/068-restore-android-navigation.md) — Android restores the navigation path after Activity recreation. Back returns through nested screens. Restored private destinations require a matching account and fresh access. The API 28 emulator covered the guest path, including process loss. Controller tests covered protected routes.

[ASOS-070](plans/completed/067-local-pr-checks.md) — [Local PR checks](standards/testing.md#local-pull-request-checks) run in a disposable snapshot of committed HEAD or each pushed branch revision through the opt-in hook. The hosted workflow remains manual.

[ASOS-069](plans/completed/066-pilot-request-concurrency.md) — A suspended photo transfer now permits an independent authenticated case read. Upload completion has its own proxy, API and client deadlines. Inbox delivery claims one job when ready. See the [local test results](test-evidence/asos-069-request-concurrency.md).

[ASOS-068](plans/completed/065-verify-backend-boundaries.md) — The original checks covered 11 capabilities, 113 registered product routes and 149 application entry points exercised without a database. The seven architecture checks and local pilot workload passed. The [current map](backend-operation-map.md#contract-only-operations) lists four operations without a product route. They cover staff configuration and store support.

[ASOS-067](plans/completed/064-staff-use-cases.md) — [Staff](backend-operation-map.md#staff), moderation and deletion now use transaction-bound contracts. The last three legacy capability packages are gone. All 45 top-level Docker scenarios passed. ASOS-068 covers the final system-wide audit.

[ASOS-066](plans/completed/063-delivery-use-cases.md) — Device registration, inbox and delivery jobs use typed ports. The scheduler invokes retention operations owned by each module. Only staff, deletion and moderation remain in the legacy inventory.

[ASOS-065](plans/completed/062-messaging-media-use-cases.md) — [Messaging](backend-operation-map.md#messaging) and [media](backend-operation-map.md#media) now own their HTTP operations. Chat replay checks the current grant. Stream reads recheck access after storage I/O and stale worker leases cannot publish derivatives. Docker integration and race checks passed.

[ASOS-064](plans/completed/061-responder-geo-use-cases.md) — [Responders](backend-operation-map.md#responders), [geo](backend-operation-map.md#geo) and public configuration own ten routes. A failed decision notice rolls back approval. A projected point outside coverage is suppressed. Both cases passed on PostGIS.

[ASOS-063](plans/completed/060-identity-use-cases.md) — [Identity](backend-operation-map.md#identity) owns mobile sign-in, session rotation, profile, proof checks and retention. All consumers now use bound operations. The local race, contract and integration suites passed.

[ASOS-062](plans/completed/059-case-use-cases.md) — [Cases](backend-operation-map.md#cases) owns 19 routes and the shared appointment, lifecycle and revocation commands. Docker integration, race and the 50-client workload passed. Chat, inbox and device registration still await migration.

[ASOS-061](plans/completed/058-backend-platform.md) — Process settings, HTTP errors and the transaction runner are shared. Mobile and staff authentication use the runner. ASOS-062 starts the migration of case operations.

[ASOS-060](plans/completed/057-backend-tooling.md) — Docker lint, mock generation, SQL validation and optional Git hooks are documented in the [local tools guide](standards/testing.md#local-development-tools).

[ASOS-059](plans/completed/056-define-module-contracts.md) — The [dependency rules](adr/0006-module-contracts.md) and local architecture tests now track legacy imports and row results separately from the target structure.

[ASOS-058](plans/completed/055-backend-module-boundaries.md) — All five production Go commands delegate to runners. The [module guide](adr/0005-backend-module-boundaries.md) maps eleven capabilities to their decisions, transaction boundaries and tests. Staff readiness checks and load scenarios have their own files.

[ASOS-057](plans/completed/054-backend-composition.md) — API and worker assembly moved into `internal/app`. Each process now waits for its background jobs before closing the pool.

[ASOS-056](plans/completed/053-case-read-models.md) — Staff case queries now use the transaction and current region scope. Mobile reads use separate projections for each audience.

[ASOS-055](plans/completed/052-case-lifecycle.md) — The cases module owns lifecycle validation, milestone recording, terminal history and both writes of a merge.

[ASOS-054](plans/completed/051-case-release.md) — Release decisions now belong to cases. One PostgreSQL adapter reopens the case and writes the release event, notices and dispatch.

Use the [M0 acceptance matrix](test-evidence/m0-acceptance.md#acceptance-criteria)
for individual scenarios. The Android trial in Bulgaria has a narrower scope
than the full two-platform M0 gate.

[ASOS-053](test-evidence/asos-053-case-assignment.md) unified the case award
write for mobile and staff. [ADR 0004](adr/0004-case-module-boundaries.md)
records the four subsequent changes and their verification. Pilot acceptance is unchanged.

[ASOS-052](test-evidence/asos-052-contact-after-release.md) fixed a stale volunteer
tab after account switching. A replacement saw the reopened case after
registration. The reporter's previous contact grant did not transfer.

[ASOS-051](test-evidence/asos-051-live-contact.md) verified on two Android
emulators that removing a shared phone number updates the open volunteer
detail while preserving the active assignment.

[ASOS-050](test-evidence/asos-050-nearby-accessibility.md) made the category
and value part of each Nearby filter button. English and Bulgarian passed
the Android large-text checks. Physical screen reader checks remain open.

[ASOS-049](test-evidence/asos-049-android-nearby.md) verified that the Android
map and list agree when an animal filter narrows a group of coincident public
markers. Clearing the filter kept the viewport until the user cleared it too.

[ASOS-048](test-evidence/asos-048-pilot-readiness.md) adds reporter edits, assignment-specific phone sharing, public
marker selection and filters, photo recovery, local timestamps and candidate
selection for staff. Both local workload profiles met the latency targets.
Use the [Android field build instructions](runbooks/android-pilot.md) and
[deployment guidance](runbooks/deployment.md#capacity-and-retention) before
setting up the pilot host.

## Implementation history

Private repository: https://github.com/DmitryPostolenko/animal-sos
ASOS-001/002: environment and mobile foundation completed.
The local ASOS-003/004 map and persistent minimal draft work on Android and iOS.
ASOS-005 native messaging SDKs compile and remain unconfigured.
ASOS-006 billing SDKs compile; support remains disabled.
ASOS-007 provides the local API, worker, PostGIS, Mailpit and admin shell in Docker.
ASOS-008 defines the product API and access and conflict rules.
ASOS-009 adds local email sign-in and mobile sessions.
ASOS-010 adds staff MFA, regional grants and audit.
ASOS-011 adds reproducible checks. GitHub Actions runs only on manual dispatch.
ASOS-012 adds regional coverage, point validation and staff directory management.
ASOS-013 adds authenticated case publication, retry handling and a dispatch outbox.
ASOS-014 adds public case list and map queries, protected reads and versioned edits.
ASOS-015 connects the mobile draft, publication confirmation and case views.
ASOS-016 adds duplicate hints, follow preferences and private witness observations.
ASOS-017 adds responder applications, staff decisions and eligible case projections.
ASOS-018 adds atomic claim, release and current assignment grants.
ASOS-019 adds case progress, outcomes, review requests and scoped operator actions.
ASOS-020 adds private chat for participants and scoped, audited reads for staff.
ASOS-021 adds participant blocking, grant revocation and return to dispatch.
ASOS-022 adds outbox processing, lease recovery and the in-app inbox.
ASOS-023 adds encrypted device registration, push delivery and authorized links.
ASOS-024 adds candidate and response states, regional contacts and scoped operator queues.
ASOS-025 adds private upload, recovery and metadata-free immutable photo derivatives.
ASOS-026 adds authorized photo viewing and optional mobile uploads.
ASOS-027 adds reports, appeals, scoped moderation and safe private inbox replies.
ASOS-028 adds account deletion, retention and replay of deletion and revocation records.
ASOS-029 adds the three-step SOS form, help and contacts, larger-text controls,
foreground refresh and scoped offline previews.
ASOS-032 adds production configuration, encrypted backups and isolated recovery.
ASOS-033 adds reproducible pilot load and fault checks, bounds spatial
eligibility queries and records operating limits.
ASOS-034 records M0 local acceptance evidence and the open gates. The closed
pilot remains unapproved.
ASOS-037 adds volunteer onboarding after email sign-in and immediate ordinary
claims. [Local checks](test-evidence/asos-037-volunteer-onboarding.md) cover
specialist review, private access and an Android emulator claim.
ASOS-038 adds Android release HTTPS configuration and versioned policies.
[Local checks](test-evidence/asos-038-android-pilot-configuration.md) cover TLS,
authentication, policy renewal and case publication. The intended pilot
build needs the [release inputs](runbooks/android-pilot.md).

## Completed

- Reviewed the specification and mapped ASOS-001–036 to acceptance criteria.
- Built Android/iOS hosts, shared UI and an offline demo map.
- Manual coordinates work without GPS or a working map; confirmation is explicit.
- Room preserves coordinates, description, observation time and request ID after
  process restart on both platforms.
- The draft shows Not sent, requires review after restoration and supports deletion.
- Retention, account-boundary rules and save failures are covered by common tests.
- Android no_backup placement and the iOS backup-exclusion attribute are verified.
- Twenty-five common tests, native Room round trips, five Android UI scenarios
  and four iOS UI scenarios pass.
- Native Messaging SDKs compile on both platforms. Configuration checks and
  draft startup scenarios pass without provider keys.
- Play Billing builds and passes the explicit offline client probe. StoreKit local
  catalog, synthetic purchase and unfinished transaction pass in the final isolated
  probe and one repeat; the first run on the new simulator returned none.

- Started the ASOS-007 stack from an empty database. Verified migration replay,
  service readiness, dependency failures and recovery in Docker.
- Defined the versioned product API, privacy projections and retry behavior.
  Validated the OpenAPI and wire examples in Docker.
- Verified email code delivery, profile access and session revocation in Docker
  with Mailpit and PostgreSQL.
- Verified staff bootstrap, MFA, regional scope, revocation and audit in Docker.
  Chromium verified staff sign-in, session reload and logout.

- Verified the reproducible checks locally and on GitHub Actions, including
  real PostGIS/Mailpit integration and Android/iOS jobs. Secret, SQL generation
  and Android dependency lock negative controls fail as intended.

- Verified regional coverage, spatial bounds and contact workflows with real
  PostGIS, including staff permission and audit checks.
- Verified authenticated publication with retries, restricted locations and
  transaction rollback in Docker. Reporting defaults to read-only.

- Verified public-only spatial filters, bounded viewports, private projections
  and atomic versioned edits with PostGIS and Mailpit.

- Verified manual mobile publication, outside-coverage recovery and a
  process restart after a lost response on each platform.
- Verified public duplicate search, separate publication and atomic witness writes
  in Docker. Shared mobile tests verify the hint and retry flows on Android and iOS.
- Verified scoped staff decisions, service area proposals, eligibility and revocation
  with PostGIS and Mailpit. Android and iOS shared tests cover own profile and retry.
- Verified competing claims, release, compatible edits, contact consent and
  the rollback and revocation paths in Docker.
- Verified current lifecycle grants, reassignment, closing, reopening and duplicate
  merge in Docker. The Android and iOS tests cover timeline and action handling.

- Restored a synthetic PostGIS backup in Docker. Verified deletion and revocation
  replay with delivery disabled and measured 3 seconds of RPO and 16 seconds of RTO.

## Next steps

The local audit work ends with [Plan 156](plans/completed/156-optimized-android-journey.md).
For [ASOS-078](plans/active/075-release-candidate-rehearsal.md), verify the
approved signed Android build together with the exact service images,
configuration and migration ledger. The [earlier synthetic manifest](test-evidence/asos-078-local-candidate.json)
records migration 23. The local rehearsal now includes migrations through 26.
Create a [new candidate record](release/candidate-rehearsal.md) for field use.

ASOS-079 repeats the single-case journey on two physical phones with that
candidate and the approved pilot services. Check interrupted publication,
assignment, private photos, chat, access changes and the recorded outcome.

The [Android-first pilot decisions](release/pilot-decisions.md) record the
Bulgarian rollout. ASOS-037 implements registration and responder eligibility.
Prepare the
[pilot policies](release/policy-drafts/README.md) and choose from the
[no-new-spend options](release/closed-pilot-options.md) before remote staging.

The [M0 release checklist](release/m0-checklist.md) tracks owner inputs and
the remaining staging work. The [API 28 rehearsal](test-evidence/asos-043-android-api28-pilot.md)
and [stale notification check](test-evidence/asos-041-stale-eligibility-notice.md)
passed locally. Verify real notification taps, map attribution, GPS and
accessibility on the signed candidate, then repeat the load and restore checks
on the chosen host. ASOS-029 and ASOS-034 remain open for external evidence.

## Verification and limitations

[Foundation](test-evidence/p0-foundation.md), [map](test-evidence/p0-map.md),
[draft](test-evidence/p0-drafts.md), [push evidence](test-evidence/p0-push.md),
[billing evidence](test-evidence/p0-billing.md),
[local stack](test-evidence/asos-007-local-stack.md),
[API contract](test-evidence/asos-008-api-contract.md),
[mobile authentication](test-evidence/asos-009-mobile-auth.md),
[staff authentication](test-evidence/asos-010-staff-auth.md),
[CI](test-evidence/asos-011-ci.md), [regional coverage](test-evidence/asos-012-regional-coverage.md),
[case publication](test-evidence/asos-013-case-publication.md),
[case views and updates](test-evidence/asos-014-case-views.md),
[mobile publication](test-evidence/asos-015-mobile-publication.md),
[case follow-up](test-evidence/asos-016-case-follow-up.md),
[responder verification](test-evidence/asos-017-responder-verification.md),
[case assignment](test-evidence/asos-018-atomic-case-assignment.md),
[case outcomes](test-evidence/asos-019-case-outcomes.md),
[private chat](test-evidence/asos-020-private-case-chat.md),
[participant blocking](test-evidence/asos-021-pair-blocking.md),
[in-app inbox](test-evidence/asos-022-in-app-notifications.md),
[device push](test-evidence/asos-023-device-push.md),
[operator response](test-evidence/asos-024-no-response.md),
[private photo upload](test-evidence/asos-025-private-upload.md),
[authorized photo viewing](test-evidence/asos-026-media-access.md),
[reports and moderation](test-evidence/asos-027-moderation.md),
[account deletion and retention](test-evidence/asos-028-deletion.md),
[M0 mobile scenarios](test-evidence/m0-device-scenarios.md),
[restore drill](test-evidence/restore-drill.md),
[pilot workload and recovery](test-evidence/performance.md),
[M0 acceptance](test-evidence/m0-acceptance.md), [compatibility](compatibility.md).

Local maps use a fixture. Hosted MapTiler, physical GPS, FCM/APNs and
store sandbox acceptance remain unverified. P0 is not fully passed.
The local stack verifies in-app delivery, push retries with test adapters, and
private photo processing with local storage. Hosted R2 and signed-device push
remain open. The local restore drill used disposable volumes. Independent
hosted backup storage and recovery at representative data size remain open.
The Android emulator verified sign-in with draft attachment and sign-out.
The iOS simulator verified live auth transport and the hosted Keychain adapter.
Physical devices, iOS 16 runtime and release signing remain open. The foundation's unsigned device build predates map and Room integrations.
The visual reference assets/design/reference.jpg was not provided.
The product contract checks validate wire shapes. Authorization, races and
replay behavior require handler and database tests in the owning tasks.
