# Animal SOS — MVP implementation breakdown and delivery order

Date: 2026-11-25.
Status: MVP breakdown. ASOS-001/002 and the local ASOS-003/004 map and draft flows are verified; ASOS-005 SDK compilation and unconfigured launches are verified; ASOS-006 SDK checks and concrete store blockers are documented; ASOS-007 runs in Docker, the ASOS-008 contract, ASOS-009 mobile identity and ASOS-010 staff access are verified in Docker. ASOS-011 checks pass locally and on GitHub Actions. ASOS-012 regional coverage and contacts and ASOS-013 case publication pass in Docker. ASOS-014 case views and updates pass in Docker. ASOS-015 connects the debug mobile app to publication and case views. ASOS-016 adds case follow-up and passes the Docker and shared mobile checks. ASOS-017 adds manual responder verification and eligible case views. ASOS-018 adds atomic case claim and release. ASOS-019 adds case progress, outcomes and operator coordination. ASOS-020 adds private case chat and audited staff reads. ASOS-021 adds participant blocking with atomic release and safe replay. ASOS-022 adds outbox processing, lease recovery and the in-app inbox. ASOS-023 adds device bindings, push and authorized links. ASOS-024 adds reporter response states and scoped operator task and delivery queues. ASOS-025 adds private upload, bounded processing and immutable derivatives. ASOS-026 adds authorized photo viewing and the mobile photo workflow. ASOS-027 adds scoped moderation, appeals and safe inbox replies. ASOS-028 adds account deletion, retention and journal replay. ASOS-029 adds the mobile completion flows and local verification. Physical-device checks remain open. Hosted R2, configured push, MapTiler and native GPS checks remain open. Check status is in docs/progress.md and docs/test-evidence/.
Requirements source: [Specification](specification.md), version 1.0.
All paths below are planned unless explicitly stated otherwise. A path in this plan does not imply that the file or feature already exists.

## 1. Starting point and current preparation

The project started with the product specification. There was no local Git repository, source code, AGENTS.md, ADR, CI or working run command. The visual reference from §14.3 was not attached. The directory contents and the full specification were reviewed at that point; builds, devices, SDKs, credentials and integrations were not checked.

The private GitHub repository, documentation bootstrap and ASOS-001 environment inventory are complete. See [docs/progress.md](progress.md) for current status.

The stack follows the specification: KMP + Compose Multiplatform, Ktor, Room KMP; MapLibre/MapTiler; Go/Gin; PostgreSQL/PostGIS, pgx/sqlc; a Go worker with a PostgreSQL outbox; private R2; FCM/APNs; React/TypeScript/Vite; Docker Compose/Caddy. Use one modular monolith and one database, with separate API and worker processes if needed.

Keep one canonical specification at docs/specification.md. Update references when its location changes.

## 2. Delivery scope

- **M0, closed operational pilot:** the full SOS lifecycle, responders, coordination, notifications, photos, moderation, admin, data deletion and verified restore. Payments are off.
- **M1, public release with one-time support:** M0 plus real StoreKit/Play sandbox checks, the ledger and transaction completion, and additional store and release gates.
- **M1-G, monthly support:** a separate product decision and approval. Outside the mandatory M0/M1 path; flag OFF.

Fixed constraints: SOS and coordination are free; payments do not change permissions or priority; no earmarked fundraising; at most one active primary responder per case; the server controls access and transitions; exact data and photos stay private; no GPS, photo or address is required for a valid SOS; dispatch and rescue are not guaranteed; completion records a concrete outcome.

## 3. Delivery sequence

| Stage | Tasks | Observable result |
|---|---|---|
| P0 | ASOS-001–006 | The app runs on Android and iOS with a map, manual pin and persistent draft. Native integrations are checked or concrete blockers are documented. |
| P1 | ASOS-007–011 | Local monorepo, API contract, auth, staff MFA, migrations and CI |
| P2 | ASOS-012–016 | Draft → sign-in → one real case in the database → safe map, list and case detail; duplicates and additional observations |
| P3 | ASOS-017–021 | Responder verification → atomic claim → private communication → outcome; release and blocks |
| P4 | ASOS-022–024 | In-app notifications and push, retries, no-response flow and operator queue |
| P5 | ASOS-025–027 | Private photos, processing, reports and working moderation |
| P6 | ASOS-028–029 | Data deletion, complete mobile flows, accessibility and device verification |
| P7 | ASOS-030–031 | One-time support and purchase recovery |
| P8 | ASOS-032–035 | Operational verification and two separate acceptance gates: M0 and M1 |
| Separate | ASOS-036 | Subscription, only after separate approval |

**First working milestone:** ASOS-001–004 — on Android and iOS, choose a location manually, fill out a minimal SOS draft, close the app, reopen it and see the saved data. Test GPS and map failures separately. This is a local draft; the SOS is unpublished.

**First flow with the backend:** ASOS-012–015 — a guest saves a draft, signs in by email through local Mailpit, publishes a case without a photo and sees its detail screen. A retry after a lost response returns the same case ID.

**First full coordination lifecycle:** P3 + P4 — a verified responder receives a case they can access, only one responder wins a concurrent claim, participants communicate and an outcome is recorded. Demonstrate no-candidate and no-response scenarios separately. Pilot approval requires the other M0 requirements as well.

### Dependencies that must be addressed early

1. Create public and private DTOs, field-level access and safe spatial search before public case listing.
2. ASOS-013/018/019 require event and outbox tables and writes in one transaction. P4 processes and delivers already persisted events.
3. P1 includes audit, region scope and staff role checks. Add admin screens with the corresponding feature.
4. P3 includes blocking between two users and access revocation. P5 adds the full reports queue and media moderation.
5. Establish i18n, basic UI tokens, error handling and lifecycle behavior from the first mobile screen. P6 completes and verifies them.
6. Account for private data deletion in every migration. P6 implements full cleanup; P8 proves restore with the deletion journal.
7. P7 does not block the closed M0 pilot. Start payment checks with a small spike in P0 to expose limitations early.
8. One task owner changes contracts and migrations. Tasks run sequentially by default, respecting dependencies; this plan does not launch parallel agents.

## 4. P0 tasks — start here

### ASOS-001 — Prepare the project and inventory the environment

- Requirements: §2.3, §11, §18; AC-35. Dependencies: none.
- Result: minimal working agreements and an inventory of the available environment, without product implementation.
- Files: AGENTS.md, README.md, .gitignore, docs/progress.md, docs/compatibility.md, docs/test-evidence/p0-environment.md.
- Check actual macOS/Xcode/SDK/JDK/Gradle/Go/Node/Docker versions, simulators, emulators and available devices. An installed SDK does not prove a working build. A separately authorized bootstrap creates local Git and the private remote; do not create them again. Production and store publication are out of scope.
- Done when: check results are recorded and unknowns distinguished from absent items. AGENTS.md links to the specification and Definition of Done. ASOS-002 is next.
- External input: mark Apple team, Firebase, MapTiler and store console availability as checked, not checked or unavailable. Keep secrets out of documents.

### ASOS-002 — Compatible KMP foundation on both platforms

- Requirements: §2.3, §14.1, P0; AC-35. Depends on: ASOS-001.
- Files: mobile/settings.gradle.kts, mobile/build.gradle.kts, mobile/gradle/libs.versions.toml, mobile/gradlew, mobile/gradlew.bat, mobile/gradle/wrapper/gradle-wrapper.properties, mobile/composeApp/build.gradle.kts, mobile/composeApp/src/commonMain/kotlin/animalsos/App.kt, mobile/iosApp/iosApp.xcodeproj/project.pbxproj, docs/compatibility.md.
- Contract: shared UI and state with thin platform adapters. Verify the Kotlin/Compose/AGP/Gradle/JDK/Xcode foundation matrix. Record Ktor, Room, KSP and MapLibre as candidates until their separate integration checks pass. Use stable pinned versions without latest. Temporary dev identifiers do not count as approved store IDs.
- Verification: identify and record real Gradle and Xcode targets after project generation. Run Android build/launch, iOS simulator build/launch and, if possible, device build/launch. Record the difference between simulator, device build and a physical device run.
- Done when: one shared screen launches on both platforms; record the environment, commands and limitations. Do not mark an untested platform as passing.

### ASOS-003 — Map, manual point selection and provider failure

- Requirements: INV-07, FR-REPORT-01/02, §7; AC-02/03. Depends on: ASOS-002.
- Files: mobile/composeApp/src/commonMain/kotlin/animalsos/map/AnimalMap.kt, mobile/composeApp/src/commonMain/kotlin/animalsos/location/LocationProvider.kt, mobile/composeApp/src/commonMain/kotlin/animalsos/report/LocationPicker.kt; corresponding adapters in androidMain/iosMain; docs/test-evidence/p0-map.md.
- Contract: keep SDK types behind AnimalMap, use named lat/lon fields and require the user to confirm the selected point. Keep the MapTiler client key separate from server credentials.
- Verification: map and attribution, gestures, manual pin, GPS denial, tile errors or unavailability, and valid coordinate entry without a map on Android and iOS.
- Done when: coordinates can be selected and confirmed without GPS; map failure leaves a working manual path and a clear error.
- Real integration blocker: MapTiler dev key and an authorized environment. A local fixture checks UI but does not satisfy the provider gate. If incompatible, write an ADR for a native MapLibre adapter before broad UI implementation.

### ASOS-004 — Persistent Room draft

- Requirements: §4.2, §9.4, §14.2; AC-01/02/03 in part. Depends on: ASOS-002, ASOS-003.
- Files: mobile/composeApp/src/commonMain/kotlin/animalsos/drafts/Draft.kt, DraftRepository.kt, DraftDatabase.kt, DraftDao.kt in the same directory; platform database builders; mobile/composeApp/schemas/; platform backup configuration.
- Data: client_request_id, form fields, point confirmation, observed_at, local state and last activity time. No session tokens in Room. Clean up on logout, manual deletion and TTL expiry. Exclude private drafts from cloud backup.
- Verification: process kill and restart, offline mode, screen changes, reopening, account or point changes and stale observations; DAO and UI state tests.
- Done when: fields and client_request_id persist; an unfinished submission does not appear published. Full AC-01 proof follows ASOS-015.

### ASOS-005 — Native push proof

- Requirements: §6, §14.1, P0; AC-16/17/35 in part. Depends on: ASOS-002.
- Files: mobile/composeApp/src/commonMain/kotlin/animalsos/push/PushRegistration.kt, platform push adapters, mobile/docs/platform-adapters.md, docs/test-evidence/p0-push.md.
- Contract: permission, token acquisition and refresh, safe payload, navigation handling. Backend registration and delivery are ASOS-023.
- Verification: Android and iOS, foreground, background, cold start and denied permission. Real FCM/APNs proof requires project configuration, signing and test devices.
- Done when: real native integration is verified or the exact blocker and untested scenarios are recorded. A dev adapter does not prove push delivery.
- External pushes to real devices require separate owner approval under §18.1.

### ASOS-006 — StoreKit/Play Billing proof

- Requirements: §10, P0; AC-29/30/32/35 in part. Depends on: ASOS-002.
- Files: mobile/composeApp/src/commonMain/kotlin/animalsos/support/SupportBilling.kt, platform billing adapters, docs/test-evidence/p0-billing.md.
- Contract: catalog, pending/cancelled/verified/failed, recovery of unfinished transactions; production flags OFF. Rescue modules must not depend on purchases.
- Verification: local StoreKit testing configuration separate from App Store sandbox; Play test track and license tester separate from a unit-test fake. Record the real access, products and devices required for each.
- Done when: minimal integration is proven or a blocker is recorded. Final ledger, finish and consume are in P7. Missing billing credentials do not block M0.
- Out of scope: real charges, app publication, paid accounts or enabling monthly support.

**P0 gate:** verify the map and Room on both platforms before broad UI implementation. For each native push and billing scenario, record evidence or a concrete blocker. Independent backend and contract work continues when blocked, but P0 and the corresponding release gate are not fully passed.

## 5. P1 tasks — foundation

### ASOS-007 — Local backend, database, worker and admin shell

- Requirements: §11, §16. Depends on: ASOS-001.
- Files: backend/go.mod, backend/cmd/api/main.go, backend/cmd/worker/main.go, backend/internal/platform/, backend/db/migrations/0001_extensions_regions.sql, backend/sqlc.yaml, infra/compose.dev.yaml, .env.example, Makefile, admin/package.json, admin/src/main.tsx.
- Data: PostGIS and the base service_regions schema; dev seed data is DEMO only. API, worker, configuration, health/readiness, Mailpit and explicitly named dev adapters. The admin shell has no private data yet.
- Verification: local start and stop, health, PostGIS access, migration of an empty database and failure on missing required production configuration.
- Done when: the dev environment starts reproducibly and the first real make targets have been checked. Pin image and package versions.

### ASOS-008 — OpenAPI, access rules and conflicts

- Requirements: INV-08/10, §3, §12–13; AC-06/21/22/26/34/36. Depends on: ASOS-007.
- Files: contracts/openapi.yaml, contracts/examples/, docs/adr/0002-api-and-access.md, docs/adr/0003-idempotency-and-refresh.md.
- Contract: schemas and routes from Appendix A, public/preaccept/participant/staff projections, field visibility, If-Match, idempotency, error codes, cursors, enum fallback and staff session/CSRF/MFA.
- Verification: `make contract-check` validates the OpenAPI and positive and negative wire examples in Docker. The public schema rejects private fields.
- Done when: each endpoint and DTO is documented before its handler; replay after access revocation and refresh retries are defined. This does not require implementing all endpoints at once.

### ASOS-009 — Email authentication and mobile session

- Requirements: §9.1, §14.1; AC-01/26. Depends on: ASOS-002, ASOS-004, ASOS-008.
- Files: backend/internal/modules/identity/, backend/db/migrations/0002_identity.sql, backend/db/queries/identity.sql, mobile/composeApp/src/commonMain/kotlin/animalsos/auth/, SecureSessionStore platform adapters.
- Contract: challenge/verify/refresh/logout, logout-all, GET/PATCH me; HMAC OTP, rate limits, rotating opaque tokens, reuse detection and safe retry; Terms/Privacy versions.
- Verification: expiry, attempts and resend, neutral response, refresh replay and races, account suspension and preservation of a draft through login. No secrets in logs.
- Done when: a real local code from Mailpit creates a session; tokens are stored only in secure platform storage and users cannot grant themselves roles or verification.

### ASOS-010 — Staff MFA, regional permissions and audit

- Requirements: §3, §9.1–2, §15; AC-26/34. Depends on: ASOS-009.
- Files: backend/cmd/admin-bootstrap/main.go, backend/internal/modules/staff/, backend/internal/modules/staff/application/session.go, backend/db/migrations/0003_staff_audit.sql, admin/src/auth/, admin/src/audit/.
- Contract: admin auth and MFA routes from Appendix A; HttpOnly Secure SameSite cookies, CSRF, step-up, role assignment and regional scope. The public API does not assign initial permissions.
- Verification: bootstrap with the owner of the specified email address, MFA enrollment and verification, logout, CSRF, access from another region, revoked role and safe audit.
- Done when: the staff shell works through a protected session without a permanent bootstrap bypass. A real initial admin email is required before creating a staff account outside tests.

### ASOS-011 — Reproducible checks and CI

- Requirements: §16.6, §17. Depends on: ASOS-002, ASOS-008.
- Files: .github/workflows/ci.yml, Makefile, backend/tests/{integration,contract}/, admin test configuration, mobile test configuration.
- Checks: Go unit and integration tests with real PostGIS, OpenAPI, migrations, sqlc drift, lint and formatting, dependency and secret scanning, common tests and Android build, admin typecheck/build/tests; iOS on a macOS runner when available.
- Done when: the commands actually run locally. A CI file does not count as a successful CI run. Explicitly record an unavailable iOS runner.
- Verified: [ASOS-011 evidence](test-evidence/asos-011-ci.md); all five hosted jobs passed, including the standard arm64 iOS runner. Formatting covers Go/admin; Android lint and the precise existing Firebase baseline are recorded separately.

## 6. P2 tasks — published SOS

### ASOS-012 — Regions, geodata and reference contacts

- Requirements: §1.4, §7, §15; FR-REPORT-02, AC-02/03/22. Depends on: ASOS-010, ASOS-011.
- Files: backend/internal/modules/geo/, backend/db/migrations/0004_regional_contacts.sql, backend/db/queries/geo.sql, admin/src/regions/, admin/src/contacts/.
- Contract: config, regions, regional contacts, geo validation/search/reverse and staff directory operations; PostGIS geography, named lat/lon fields, public-point policy and pilot area limits.
- Verification: swapped lon/lat, polygon and radius boundaries, unknown region, disabled area, geocoder timeout and expired contacts.
- Done when: a location can be validated without a geocoder. Uncovered points return OUTSIDE_SERVICE_AREA. Publication enforces coverage. ASOS-015 connects it to mobile draft retention. DEMO contacts stay out of the public directory. See [regional evidence](test-evidence/asos-012-regional-coverage.md).

### ASOS-013 — Core case, idempotency and transactional outbox

- Requirements: INV-05/07/08, FR-REPORT-01–05, §12–13; AC-04/05/06. Depends on: ASOS-012.
- Files: backend/internal/modules/cases/application/command/publish.go, backend/db/migrations/0005_cases_idempotency_outbox.sql, backend/db/queries/cases.sql, backend/internal/integration/case_creation_test.go.
- Data: cases, case_locations, case_private_details, case_events, idempotency_records, outbox_jobs. UNIQUE(author_id, client_request_id); case, event and outbox share one pgx.Tx.
- Contract: POST cases without photo IDs; return 201 after commit. Reusing an HTTP key with a different body is a conflict. Reusing client_request_id with a changed original command is an explicitly defined conflict, never a silent update.
- Verification: timeout after commit, concurrent retry, expired HTTP idempotency with an old draft ID, rollback, no photo and invalid time.
- Done when: one case and one logical publication event are created. The core transaction leaves media and delivery to later steps. See [publication evidence](test-evidence/asos-013-case-publication.md).

### ASOS-014 — Safe case listing, map and updates

- Requirements: INV-10, §3, §7, §13; AC-21/22/36. Depends on: ASOS-013.
- Files: backend/internal/modules/cases/application/{query/public,query/detail,command/patch}.go, backend/db/queries/{case_search,case_views,case_update}.sql, backend/internal/integration/case_views_test.go.
- Contract: cases/me-cases/detail/events/PATCH. Public bounding-box and radius searches and sorting use the public point. Pilot clustering uses that projection in the client. Private responses use no-store. Updates are versioned.
- Verification: access matrix, IDOR, bounding-box probing, limit/zoom_in_required, pagination ties, stale version and private idempotency replay after access revocation.
- Done when: public responses exclude names, free text, photos, exact point and exact distance. A reporter moving the point adds an event and a version. See [case view evidence](test-evidence/asos-014-case-views.md).

### ASOS-015 — End-to-end mobile publishing

- Requirements: US-01/03, §4.8, §14; AC-01–06/21/22. Depends on: ASOS-014.
- Files: mobile/composeApp/src/commonMain/kotlin/animalsos/{report,cases,drafts}/, Room schema v2 and shared and native tests.
- Contract: draft → sign-in → core create → confirmed case detail, map/list and my cases. Use consistent client_request_id, submitting/retry_needed and safe caching.
- Verification: full Android and iOS flow without GPS or a photo, unavailable map, lost response, process kill/restart and outside-region location. Retry creates no duplicate.
- Done when: the first backend milestone from §3 is reproducible with the local API and database. See [mobile publication evidence](test-evidence/asos-015-mobile-publication.md). Dispatch delivery has a separate milestone.

### ASOS-016 — Duplicates, following and additional observations

- Requirements: US-02, §3.2, §12; AC-24/21/22. Depends on: ASOS-015.
- Files: backend/internal/modules/cases/application/query/duplicates.go, backend/db/migrations/0007_follows_observations.sql, mobile/composeApp/src/commonMain/kotlin/animalsos/cases/CaseFollowUpScreen.kt.
- Contract: possible-duplicates/follow/observations. Suggestions for users rely only on the public projection. private_note does not extend permissions.
- Verification: publish a separate report for a different incident. Following does not expose another person's chat, coordinates or media. Check unfollow and idempotent retry.
- Done when: the heuristic does not merge cases automatically. Staff merge and terminal history are completed in ASOS-019.

## 7. P3 tasks — responders and coordination

### ASOS-017 — Responder profile and manual verification

- Requirements: US-04, §3, §6; AC-08/26. Depends on: ASOS-014.
- Files: backend/internal/modules/responders/, backend/db/migrations/0008_responder_verification.sql, admin/src/responders/, mobile/composeApp/src/commonMain/kotlin/animalsos/responder/.
- Contract: application/profile/responder-cases and staff review. Verification is separate from capabilities, organization and availability. No background tracking.
- Verification: no self-verification; reviewers are region-scoped; wildlife requires relevant capabilities; pausing does not revoke an existing assignment.
- Done when: a responder application receives a scoped staff decision and the approved and available responder sees the pre-acceptance projection. See [verification evidence](test-evidence/asos-017-responder-verification.md).

### ASOS-018 — Concurrent claim and release

- Requirements: INV-08/09, US-05, §13.4; AC-07–10/21. Depends on: ASOS-017, ASOS-013.
- Files: backend/internal/modules/cases/application/command/assignment_change.go, backend/db/migrations/0009_case_assignments.sql, backend/internal/integration/assignment_test.go, mobile case actions.
- Contract: recheck eligibility in a transaction that keeps it consistent with the claim; enforce one active assignment; persist case, event and outbox together. Release revokes access and increments dispatch_generation.
- Verification: 20 real competing transactions, self-claim, ineligible or blocked responder, role change during the race, timeout/retry and private replay after release.
- Done when: one claim succeeds and the rest conflict without private data. Assignment history persists. The UI shows the server result. See [case assignment evidence](test-evidence/asos-018-atomic-case-assignment.md).

### ASOS-019 — Transitions, outcomes and operator coordination

- Requirements: INV-05/06/11, §5; AC-11/12/36. Depends on: ASOS-018, ASOS-016.
- Files: backend/internal/modules/cases/application/command/lifecycle.go, backend/db/migrations/0010_case_outcomes.sql, backend/internal/modules/staff/application/case_actions.go, admin/src/cases/, mobile/composeApp/src/commonMain/kotlin/animalsos/cases/CaseTimeline.kt.
- Contract: progress/complete/cancel/reopen-request/events; staff assign/release/reopen/merge. Expected version, reason, outcome_note and audit are mandatory where applicable.
- Verification: allowed transition matrix, repeated progress, closure releases the assignment, handover does not imply the animal was rescued, and the reporter cannot overwrite the responder's outcome.
- Done when: the complete open → accepted → in_progress → completed flow works, with reasons for release/cancellation and a limited post-closure summary. Merge keeps case histories independent. See [case outcomes evidence](test-evidence/asos-019-case-outcomes.md).

### ASOS-020 — Private text chat

- Requirements: §3, §13, §14.2; AC-21/25. Depends on: ASOS-019.
- Files: backend/internal/modules/messaging/, message schema migration, mobile/composeApp/src/commonMain/kotlin/animalsos/messaging/.
- Contract: GET/POST messages, client_message_id, cursor(sent_at,id), foreground polling, plain text and no chat body in outbox.
- Verification: retry after timeout, equal timestamps, reassignment, closure or backgrounding, forbidden access and staff reading only for a justified task with audit.
- Done when: a repeated command creates only one message. A former responder cannot read or send messages. A local message draft is not sent after access is revoked.

### ASOS-021 — Blocking between two users and revoking access

- Requirements: §8.5, §9.2; AC-23/21. Depends on: ASOS-020.
- Files: backend/internal/modules/cases/application/command/blocks.go, block assignment schema migration, backend/tests/integration/block_assignment_test.go, mobile block action.
- Contract: POST/DELETE blocks. Remove the active assignment atomically, return the case to open and persist the operator event and new dispatch generation.
- Verification: block/claim/message races, delayed delivery of a blocked message, idempotency and old media or session permissions.
- Done when: direct communication stops and the SOS remains available for alternative help. Unblocking does not restore the old assignment by itself.

## 8. P4 tasks — delivery and no response

### ASOS-022 — Worker, in-app inbox and retries

- Requirements: §6.3; AC-15/17. Depends on: ASOS-019, ASOS-011.
- Files: backend/internal/modules/notifications/, backend/internal/platform/retention/, backend/db/migrations/0013_in_app_notifications.sql, mobile/composeApp/src/commonMain/kotlin/animalsos/notifications/.
- Contract: leases, SKIP LOCKED, backoff/jitter, deduplication and dead-letter handling. Persist notifications independently of push. GET notifications/read.
- Verification: kill after lease acquisition and after the side effect, lease expiry, duplicate job, stale dispatch generation, and cancellation or closure before processing.
- Done when: inbox entries are neither lost nor duplicated. External calls run outside the database lock. Document at-least-once semantics.

### ASOS-023 — Device registry, FCM/APNs and deep links

- Requirements: §6.2–3, §14; AC-16/17/35. Depends on: ASOS-005, ASOS-022, ASOS-021.
- Files: backend/internal/modules/notifications/application/command/device.go, backend/internal/modules/notifications/application/job/push.go, backend/db/migrations/0014_device_push.sql, mobile platform push adapters and deep-link router.
- Contract: POST/DELETE devices, token refresh and unbinding on logout, safe payload, TTL by event type and eligibility check before sending.
- Verification: foreground, background and cold start on both platforms, late push, revoked token, denied permission and inaccessible or deleted case detail.
- Done when: the deep link fetches current data. Provider acceptance is not shown as reading the notification or dispatch. Send real notifications only in an authorized test environment.

### ASOS-024 — No-response flow and staff queues

- Requirements: US-06, §6, §15; AC-13/14. Depends on: ASOS-023, ASOS-017.
- Files: backend/internal/modules/notifications/application/job/response.go, backend/db/migrations/0015_operator_tasks.sql, admin/src/operations/, response_state and regional contacts on the case screen.
- Contract: no-candidates and no-response are separate from case status; configurable 15/60-minute thresholds; contacts, stale jobs and manual requeue.
- Verification: fake clock plus real database for deadlines, already claimed case, no qualified candidates, pause, expired contact and job retry.
- Done when: the operator sees the problem and the reporter gets a truthful status and reference information. Radius and capabilities do not expand automatically.

## 9. P5 tasks — photos and moderation

### ASOS-025 — Private upload and verified derivative

- Requirements: §8.1–3, §12; AC-18–20. Depends on: ASOS-022, ASOS-010.
- Files: backend/internal/modules/media/, backend/db/migrations/0016_media.sql, backend/internal/integration/media_upload_test.go, backend/Dockerfile and infra/compose.dev.yaml.
- Start with a small libvips build spike using fixtures, then implement upload session → private quarantine → idempotent completion → immutable final object. Enforce format, byte, pixel and resource limits. Strip EXIF after correcting orientation.
- Verification: corrupted file, invalid magic bytes, limit violations, quarantine overwrite after completion, another user's upload and account or case deletion during processing.
- Done when: media failure does not change the core SOS, the verified final object cannot be replaced and the raw object expires by TTL. R2 proof is separate from a local S3-compatible or fake adapter.

### ASOS-026 — Authorized access and mobile media viewer

- Requirements: INV-10, §3, §8.4; AC-21/34. Depends on: ASOS-025, ASOS-018, ASOS-021.
- Files: backend/db/migrations/0017_media_access.sql, backend/internal/modules/media/application/command/open.go, backend/internal/modules/staff/application/media.go, admin/src/cases/CasePhotos.tsx, mobile/composeApp/src/commonMain/kotlin/animalsos/media/, Android and iOS photo adapters.
- Contract: media access/delete, short GET up to 60 seconds, authenticated stream for extreme content or staff access, explicit reveal, HEIC → JPEG/PNG before upload and no public original or cache.
- Verification: preaccept eligibility, revoked assignment, another region, hidden/deleted media, expired URL, cache clearing and photo permissions on Android and iOS.
- Done when: the public map never shows photos. Restricted content stays behind an opaque placeholder. Account for the remaining TTL of any URL already issued.

### ASOS-027 — Reports, moderator decisions and queue UI

- Requirements: §8.5, §15; AC-23/24/34. Depends on: ASOS-026, ASOS-020, ASOS-021.
- Files: backend/db/migrations/0018_reports.sql, backend/db/migrations/0019_moderation.sql, backend/internal/modules/moderation/, backend/internal/modules/staff/application/moderation_*.go, admin/src/moderation/, and shared mobile moderation screens.
- Contract: reports on a case, media, message or user; staff hide/restrict/remove/warn/suspend; reason and audit, safe response to the reporting user and a way to appeal an incorrect decision.
- Verification: one report does not close a case, out-of-region access, CSRF/step-up and correct coordination after account suspension.
- Done when: an operator can address a violation while keeping help available. Audit decisions and access to raw content.

## 10. P6 tasks — mobile M0 readiness

### ASOS-028 — Account deletion and retention

- Requirements: §9.3–4, §14.2; AC-27/28 in part. Depends on: ASOS-027, ASOS-024.
- Files: backend/internal/modules/deletion/, backend/internal/modules/identity/application/command/proofs.go, backend/db/migrations/0020_deletion_auth.sql, backend/db/migrations/0021_deletion_retention.sql, the shared mobile account-deletion flow, admin/src/deletion/, admin/src/public/, and docs/runbooks/user-deletion.md.
- Contract: deletion requires fresh authentication. The public web request page uses its own user authentication. Revoke sessions and tokens immediately, remove the assignment and create a safe task for the operator. Implement cleanup and a separate deletion and revocation journal for restore.
- Verification: active case reported or claimed by the user, retries, late media worker, outbound jobs, event payload, logging, TTL and ledger exceptions.
- Done when: deletion does not require closing a case or contacting support. The job and deadlines are observable. Full restore evidence is ASOS-032.

### ASOS-029 — Complete mobile flows and accessibility

- Requirements: §4.8, §14; AC-01–28 for their scenarios, AC-32 with payments OFF, AC-33/35/36. Depends on: ASOS-028, ASOS-015, ASOS-016.
- Files: shared navigation/design/resources, common and platform UI tests, docs/test-evidence/m0-device-scenarios.md.
- Result: all M0 screens, en resources and bg for the proposed pilot. Loading, empty, error, offline, conflict and access-revoked states; font scaling, VoiceOver/TalkBack, lifecycle polling, stale cache and privacy/terms links.
- Verification: actual Android and iOS scenarios, permissions, accessibility, restart and network failures. Do not claim translation or policy text approval.
- Done when: the M0 screens in §14.4 work with the API, payments are absent when OFF, and the final checklist maps ACs to evidence beyond screenshots.

## 11. P7 tasks — one-time support

### ASOS-030 — Server purchase verification and ledger

- Requirements: INV-01–04, §10.3; AC-30/31. Depends on: ASOS-006, ASOS-009, ASOS-008.
- Files: backend/internal/support/, backend/db/migrations/0017_support.sql, backend/tests/integration/support_ledger_test.go.
- Contract: support config/transactions, store proof, evidence_status, UNIQUE(store, transaction_ref). Client amount and success do not count as evidence.
- Verification: forged or replayed proof, store unavailability, duplicate callbacks, invalid environment or product ID, and a negative test showing no impact on rescue.
- Done when: verified entries are separate from client_reported. Purchase processing does not depend on optional analytics.

### ASOS-031 — Checkout, recovery and sandbox acceptance

- Requirements: §10; AC-29–32/35. Depends on: ASOS-030, ASOS-015.
- Files: mobile/composeApp/src/commonMain/kotlin/animalsos/support/, native billing adapters, docs/test-evidence/store-sandbox.md.
- Contract: localized store price, consumable tiers, pending/cancelled/failed/success, recovery of unfinished transactions on startup. Finish or consume only after correct processing.
- Verification: Android and iOS sandbox, restart after store success and before backend response or finish, network loss, repeated callbacks, unavailable catalog and monthly support OFF.
- Done when: repeat one-time purchases work without duplicate ledger entries or false success. Sandbox does not count as store approval. M0 remains available with all payments off.

## 12. P8 tasks — operations and acceptance gates

### ASOS-032 — Environment, backup and real restore drill

- Requirements: §16; AC-28/35. Depends on: ASOS-028, ASOS-024, ASOS-011.
- Files: infra/compose.prod.yaml, infra/compose.recovery.yaml, infra/Caddyfile, infra/scripts/{backup,restore,migrate}/, scripts/restore-drill.sh, docs/runbooks/, docs/test-evidence/restore-drill.md.
- Result: TLS, configuration and secrets, readiness and resource limits, safe logs and metrics, an encrypted independent backup, an R2 object strategy and a deletion and revocation journal outside the old snapshot being restored.
- Verification: restore a real test backup into an isolated environment, apply the journal, keep outbound email and push off until verification, and measure RPO/RTO.
- Done when: deleted data and revoked permissions do not reappear. Confirm RPO ≤24 h and RTO ≤4 h in the test environment or explicitly record the deviation. Production deployment requires separate authorization.

### ASOS-033 — Load, failures and operational limits

- Requirements: §16.3–6, §17. Depends on: ASOS-032, ASOS-029.
- Files: backend/tests/load/, backend/db/migrations/0022_bound_notification_eligibility.sql, scripts/pilot-load.sh, scripts/pilot-failures.sh, docs/test-evidence/performance.md, docs/runbooks/provider-failure.md, docs/runbooks/key-rotation.md.
- Verification: profile with 10k/1k cases, 500 responders, 50 active clients and 10 write RPS; reads p95 <700 ms, create/claim <1 s, internal lag p95 <10 s. Check the actual environment, polling, external provider failures, budget flags and database/worker recovery.
- Done when: measurements and limits are reproducible and privacy and claim correctness hold under load. Do not guarantee cost in advance.

### ASOS-034 — Closed pilot M0 acceptance

- Requirements: §19.1; all M0 ACs, including AC-35. Depends on: ASOS-033.
- Files: docs/release/m0-checklist.md, docs/progress.md, docs/test-evidence/m0-acceptance.md.
- Verification: real responder network and operator, boundaries, hours and contacts, working email/FCM/R2/MapTiler, device E2E, moderation/deletion/restore and no DEMO or bypass in the build.
- Done when: each gate has evidence and an owner. An open gate leaves the pilot unapproved. Payments may remain OFF.
- Out of scope: invitations, real SOS reports or notifications, publication and production deployment without a separate owner request.

### ASOS-035 — M1 acceptance and publication package

- Requirements: §19.2; AC-29–32 plus M0. Depends on: ASOS-034, ASOS-031.
- Files: docs/release/m1-checklist.md, docs/release/store-metadata.md, docs/release/privacy-inventory.md.
- Verification: sandbox evidence, policy/UGC/Terms and data disclosures, public deletion page, identifiers/assets/rights, current target SDK/Xcode requirements, review roles, monthly flag and owner approval.
- Done when: a reviewable release package exists. Unverified store, legal and device checks remain open. Submission and publication require separate authorization and are not automatic outcomes of this plan.

### ASOS-036 — Conditional monthly support

- Requirements: M1-G, §10.4. Depends on: ASOS-035 and a separate owner decision.
- Files: separate product ADR, extensions to contracts/openapi.yaml and support adapters and ledger, docs/test-evidence/subscriptions.md.
- Before implementation: agree on the value proposition, store terms and lifecycle. Then cover restore, auto-renew/cancel/grace/hold/expire/refund, verified server events and prevention of duplicate subscriptions.
- Done when: the separate gate passes on both platforms. Until then monthly support stays OFF. The task does not add to the mandatory M0/M1 scope.

### ASOS-037 — Volunteer onboarding and ordinary claims

- Requirements: §3.2, §4.5, §6.1, AC-07–10 and AC-26. Depends on ASOS-009,
  ASOS-017, ASOS-018 and ASOS-024.
- Result: an active account can complete a basic volunteer profile after
  email verification and take an ordinary case without specialist review.
  A region-scoped specialist application continues to require staff approval.
- Verify with the onboarding API, PostGIS/Mailpit integration and Android
  emulator using synthetic data. [Execution plan](plans/completed/034-volunteer-onboarding.md)

### ASOS-038 — Android pilot HTTPS and policies

- Depends on ASOS-009, ASOS-028, ASOS-034 and ASOS-037.
- Result: release assembly requires one HTTPS origin and packaged revisions
  for Terms, Privacy and Community Rules. Existing sessions can record current
  policy acceptance while retaining their draft.
- Verify the signed local artifact, TLS trust, current revision guards,
  publication and the development build. [Execution plan](plans/completed/035-android-pilot-configuration.md)

### ASOS-039 — Private pilot ingress and policy export

- Depends on ASOS-038 and the Android readiness evidence in ASOS-034.
- Result: separate Docker loopback targets for private HTTPS termination,
  with tester and operator routes. Export all four policy editions and
  verify that their agreed revisions match the API.
- Verify with the local Compose rehearsal, synthetic versions and Android
  sign-in and publication. [Execution plan](plans/completed/036-private-pilot-ingress.md)

### ASOS-040 — Android pilot case journey

- Depends on ASOS-037 ordinary volunteer onboarding and ASOS-039 private ingress.
- Result: a local Android check from publication to a recorded outcome, with
  two-way chat and protected access limited to the current participants.
- Verify committed write retries with the opt-in HTTPS fault fixture.
  [Execution plan](plans/completed/037-android-pilot-case-journey.md)

### ASOS-041 — Current status for stale eligibility notifications

- Depends on ASOS-022, ASOS-023 and the ASOS-040 local Android journey.
- Covers AC-16. Resolve an old eligibility notification to the current safe
  status for an eligible recipient, without opening a claim or private case.
- Verify the Docker API and Android notification intent.
  [Execution plan](plans/completed/038-stale-eligibility-notice.md)

### ASOS-042 — Android pilot foreground location

- Depends on ASOS-003, ASOS-015 and the Android release configuration in ASOS-038.
- Covers the local Android path for AC-02. Request one fix after an explicit
  action, require confirmation and retain the manual path when GPS is unavailable.
- Persist GPS source and accuracy with the draft and verify the release on an
  emulator. [Execution plan](plans/completed/039-android-pilot-location.md)

### ASOS-043 — Android 9 pilot runtime

- Depends on ASOS-038, ASOS-039, ASOS-040 and ASOS-042.
- Install the pilot artifact targeted to a live API 28 ARM64 emulator and
  verify native permissions, release trust and the local HTTPS case journey.
- Record the runtime evidence and keep Play and physical-device acceptance open.
  [Execution plan](plans/completed/040-android-api28-pilot.md)

### ASOS-044 — Android pilot private photos

- Depends on ASOS-025, ASOS-026, ASOS-038 and ASOS-040.
- Select a synthetic photo through the Android picker, attach it over local
  HTTPS, and verify restricted viewing and loss of access after release.
- Record Android and Docker coverage separately from hosted storage and physical
  devices. [Execution plan](plans/completed/041-android-pilot-photos.md)

### ASOS-045 — Staff photo moderation on Android

- Depends on ASOS-026, ASOS-027 and ASOS-044.
- Verify that the operator dashboard can allow and block a restricted photo
  during an active Android volunteer assignment.
  [Execution plan](plans/completed/042-android-photo-moderation.md)

### ASOS-046 — Block a photo in an open Android viewer

- Depends on ASOS-045. Observe an assigned volunteer's open photo while staff
  block it in the dashboard. Measure when the image disappears and check the
  remaining assignment controls without navigating or refreshing.
  [Execution plan](plans/completed/043-open-photo-moderation.md)

### ASOS-047 — Restricted photos offline and after returning from Home

- Depends on ASOS-045 and ASOS-046. Check offline display through grant expiry,
  restored assignment access and the first captured frames on return after moderation.
  [Execution plan](plans/completed/044-android-photo-lifecycle.md)

### ASOS-048 — Pilot readiness review fixes

- Depends on ASOS-012–028, ASOS-032/033 and ASOS-038–047.
- Support updates to published reports, map filters and overlapping markers,
  localized timestamps, photo recovery, staff assignment selection and bounded
  background work. Test shared ingress budgets and measure the pilot workload.
  [Execution plan](plans/completed/045-pilot-readiness.md) · [Evidence](test-evidence/asos-048-pilot-readiness.md)

### ASOS-049 — Public map selection and filters on Android

- Depends on ASOS-014 and ASOS-048.
- Verify AC-22 when public points overlap and the user combines viewport and
  animal filters. [Execution plan](plans/completed/046-android-nearby-filters.md) · [Evidence](test-evidence/asos-049-android-nearby.md)

### ASOS-050 — Accessible Nearby filter values

- Depends on ASOS-048, ASOS-049 and the local portion of ASOS-029.
- Check AC-33 at 200% font size. Include the category in each filter action and
  verify selection and reset in English and Bulgarian.
  [Execution plan](plans/completed/047-nearby-filter-accessibility.md) · [Evidence](test-evidence/asos-050-nearby-accessibility.md)

### ASOS-051 — Contact withdrawal on a live Android assignment

- Depends on ASOS-015, ASOS-018 and ASOS-048.
- Check AC-21 on two clients while the volunteer keeps the case open.
  [Execution plan](plans/completed/048-android-live-contact.md) · [Evidence](test-evidence/asos-051-live-contact.md)

### ASOS-052 — Consent after an Android volunteer replacement

- Depends on ASOS-018, ASOS-048 and ASOS-051.
- Verify AC-10 for reporter contact access. Load the saved profile before
  showing eligible cases when switching accounts on the volunteer tab.
  [Execution plan](plans/completed/049-android-contact-after-release.md) · [Evidence](test-evidence/asos-052-contact-after-release.md)

### ASOS-053 — Case assignment boundaries

- Depends on ASOS-018 and ASOS-019. Preserve AC-07–10/21 and INV-08/09.
- Share the award write across mobile and staff while keeping authorization,
  replacement, audit and replay semantics. Enforce the inner import boundary.
- [Execution plan](plans/completed/050-case-assignment-boundaries.md) · [Decision and migration order](adr/0004-case-module-boundaries.md) · [Evidence](test-evidence/asos-053-case-assignment.md)

### ASOS-054 — Case release and revocation

- Depends on ASOS-053. Keep responder release and operational revocation in the case module. Preserve private access checks and regional handoff.
- [Plan and verification](plans/completed/051-case-release.md)

### ASOS-055 — Lifecycle transitions and staff actions

- Depends on ASOS-054. Give cases one vocabulary and one write path for progress, closure, reopen and merge. Retain staff MFA and reporter-only review requests.
- [Plan and verification](plans/completed/052-case-lifecycle.md)

### ASOS-056 — Case queries and audience projections

- Depends on ASOS-055. Keep scoped staff SQL and mobile case projections separate from request parsing. Preserve role-specific read access and replay filtering.
- [Plan and verification](plans/completed/053-case-read-models.md)

### ASOS-057 — Backend routing and startup

- Depends on ASOS-056. Give the API, worker and media worker explicit entry points. Keep mobile route registration independent of case publication.
- [Plan and verification](plans/completed/054-backend-composition.md)

### ASOS-058 — Module boundaries and process entry points

- Depends on ASOS-057. Isolate capability rules, transport and persistence. Check command delegation and import boundaries across the backend. Keep readiness checks and load scenarios out of entry files.
- [Plan and verification](plans/completed/055-backend-module-boundaries.md)

### ASOS-059 — Architecture and module contracts

- Depends on ASOS-058. Define package dependencies, capability ownership and measurable migration criteria. Check the initial inventory and negative examples in Docker.
- [Plan and verification](plans/completed/056-define-module-contracts.md)

### ASOS-060 — Backend development tooling

- Depends on ASOS-059. Pin and exercise local lint, mock generation, commit checks and SQL validation. Supply versioned opt-in Git hooks and consistent Make targets.
- [Plan and verification](plans/completed/057-backend-tooling.md)

### ASOS-061 — Configuration, Unit of Work and HTTP infrastructure

- Depends on ASOS-060. Centralize typed configuration, HTTP responses and transaction handling. Test commit, rollback, cancellation, committed denials and nested work.
- [Plan and verification](plans/completed/058-backend-platform.md)

### ASOS-062 — Cases module

- Depends on ASOS-061. Move case publication, reads, assignment, lifecycle, follow-up and blocking to independent use cases with typed repositories and thin transports. Preserve existing projections and atomic writes.
- [Plan and verification](plans/completed/059-case-use-cases.md)

### ASOS-063 — Identity and sessions

- Depends on ASOS-062. Migrate sign-in, rotation, replay, revocation, acceptance and account access. Cover committed denials and key reuse without PostgreSQL.
- [Plan and verification](plans/completed/060-identity-use-cases.md)

### ASOS-064 — Responders, regions and public configuration

- Depends on ASOS-063. Move volunteer profile and verification decisions, geography, contacts and public configuration to their owners. Preserve coverage checks and specialist eligibility.
- [Plan and verification](plans/completed/061-responder-geo-use-cases.md)

### ASOS-065 — Messaging and media

- Depends on ASOS-064. Give messaging ownership of reads and sends. Separate media upload, access and processing. Exercise denial, retries and revocation through ports.
- [Plan and verification](plans/completed/062-messaging-media-use-cases.md)

### ASOS-066 — Notifications, outbox and background delivery

- Depends on ASOS-065. Separate devices, inbox, dispatch, queue leasing, provider calls and delivery results. Keep external I/O outside the business transaction.
- [Plan and verification](plans/completed/063-delivery-use-cases.md)

### ASOS-067 — Staff, moderation and deletion

- Depends on ASOS-066. Move staff authentication, scope and audit, reporting, moderation, erasure and recovery to their owners. Replace remaining private cross-module calls with contracts.
- [Plan and verification](plans/completed/064-staff-use-cases.md)

### ASOS-068 — Final module and integration audit

- Depends on ASOS-067. Remove migration exceptions. Audit every operation and worker against the independent test inventory. Enforce dependencies, run the full local suite and verify concurrent claims and load.
- [Plan and verification](plans/completed/065-verify-backend-boundaries.md)

### ASOS-069 — Pilot request concurrency

- Depends on ASOS-068. Keep independent mobile requests moving during photo I/O. Coordinate HTTP deadlines through the proxy and claim inbox work only when ready to process it.
- [Plan and verification](plans/completed/066-pilot-request-concurrency.md)

### Pilot reliability follow-up

The acceptance path is one interrupted SOS publication, one resulting case, an eligible claim by another account, a current location and permitted photos, an exchange of messages, then release or completion. Check private access and notifications again after the transition. Use the same signed Android candidate and environment throughout the field exercise.

| Task | Work and acceptance |
|---|---|
| [ASOS-070](plans/completed/067-local-pr-checks.md) | Run a repeatable local PR check for backend, migrations, bindings, contract and admin. Include shared tests and Android assembly for mobile changes. Keep hosted automation manual. |
| [ASOS-071](plans/completed/068-restore-android-navigation.md) | Restore safe typed routes on Activity recreation, handle Android Back and reauthorize the destination. Keep session state separate from screen state. |
| [ASOS-072](plans/completed/069-mobile-feature-clients.md) | Separate app construction, session coordination, cache ports and feature clients from navigation and shared HTTP transport. Preserve request identities and error mapping. |
| [ASOS-073](plans/completed/070-staff-case-contracts.md) | Type staff case detail and history at the owning module boundary. Validate live public, participant, staff, replay and error responses against OpenAPI. Generate TypeScript wire types and evaluate Kotlin transport generation separately. |
| [ASOS-074](plans/completed/071-simple-query-boundaries.md) | Keep dependency and transaction rules while allowing simple queries without artificial layers. Verify with positive and negative architecture fixtures. |
| [ASOS-075](plans/completed/072-staff-case-links.md) | Restore operator case URLs and filters with fresh authorization. Offer regions by name and group tests by workflow. Keep sensitive content out of URLs. |
| [ASOS-076](plans/completed/073-offline-draft-recovery.md) | Verified local offline behavior. While session ownership is unverified, hide the existing draft and allow a separate guest draft. Preserve both after verification. Protect an unconfirmed chat command across process loss, then offer manual retry with the same client message ID only after rechecking the account, assignment and access. Test owner changes, revocation and duplicate prevention. Photo recovery still needs a separate decision. |
| [ASOS-077](plans/completed/074-migration-integrity-and-delivery-health.md) | Verify exact applied migration digests and report legacy-unverified rows. The scoped staff summary warns at 20 due delivery jobs or 60 seconds overdue; API readiness policy is unchanged. |
| [ASOS-078](plans/active/075-release-candidate-rehearsal.md) | Identify tested images, migration version, configuration revision and APK in one candidate manifest. Local no-build startup and database, object and revocation recovery without the source passed. Keep access closed when journal freshness is unknown. An approved actual signed candidate remains open. |
| ASOS-079 | Run the acceptance path on two physical phones with the approved signed build, actual providers and the pilot environment. Record this separately from local checks under ASOS-029 and ASOS-034. |

### Post-refactor corrections

The [audit](post-refactor-audit.md) records the baseline at `cbf0643`. Each
completed correction below has its own local acceptance evidence. The
[release checklist](release/m0-checklist.md) still requires a real signed
candidate, deployment approval and field evidence.

| Plan | Findings | Outcome required |
| --- | --- | --- |
| [149](plans/completed/149-integration-isolation.md) | V1 and documentation | Run all fixture groups together with isolated login state, verify failure cleanup and reconcile the acceptance references. |
| [150](plans/completed/150-mobile-report-recovery.md) | A3, A4, B7, B8 | Keep observation keys through busy responses, recover safely from permanent publication conflicts, refresh untouched drafts and preserve valid picker results without exposing private data. |
| [151](plans/completed/151-staff-moderation-context.md) | A5, A6 | Keep moderation decisions visible through navigation and provide a scoped, audited way to inspect the exact reported message. |
| [152](plans/completed/152-operator-continuity.md) | A1, A2, B4 | Route restricted intake and voluntary release to operators. Preserve the ordinary assignment on a visibility hold, track it until restoration, and resume missed matching on reactivation only for current eligible cases. Verify atomicity and deduplication. |
| [153](plans/completed/153-stalled-outreach.md) | A7 | Use private, approved in-app templates for staff reminders and participant contact. Offer a reply through an available channel. Verify scope, duplicate handling and unavailable delivery. |
| [154](plans/completed/154-coordination-consistency.md) | B1, B2, B3 | Align review work, delivery metrics, historical event names and configured coordination thresholds. |
| [155](plans/completed/155-recovery-and-deletion.md) | B5, B6 | Exercise database permission restoration and isolated public deletion entry without opening staff routes. Reconcile local readiness and field dependencies. |
| [156](plans/completed/156-optimized-android-journey.md) | Audit step 4 | Verify [one optimized Android journey](test-evidence/optimized-android-journey.md) across receipt loss, private photos, chat, eligibility loss, replacement and completion. |

## 13. Questions to resolve before the relevant tasks

These do not block the start of P0. Permissions and claims of integration readiness do not resolve these questions.

| Question | Related tasks | Decision or next step |
|---|---|---|
| Can a paused responder manually claim a new case? §6 explicitly defines how pause affects recommendations but does not set out the full canClaim contract. | ASOS-008/017, before implementing claim | Pausing stops new recommendations and claims while preserving existing assignments. See [ADR 0002](adr/0002-api-and-access.md). |
| What happens to an active assignment when a responder's verification or capability is suspended? | ASOS-008/018/027 | Revoke grants and reopen incompatible cases in the same transaction. Notify the operator through the outbox. See [ADR 0002](adr/0002-api-and-access.md). |
| A reporter moves the point of a claimed case outside the current region or capability scope. | ASOS-008/014/019 | Reject an out-of-region point. For an incompatible assignment, require scoped staff release before the reporter can retry. See [ADR 0002](adr/0002-api-and-access.md). |
| Possible duplicates: 300 m with a public grid of about 500 m. | ASOS-008/016 | Use only the public point for user-facing results and thresholds, even when coarsening lowers accuracy. Keep exact staff search separate and audited. |
| Real accounts, keys, devices and store IDs. | As needed for ASOS-003/005/006/025/031 | Name the missing input and exact open test. Independent dev adapter work continues. |
| Pilot, operator, responder network, verified contacts, documents and brand. | Before ASOS-034/035 | Use DEMO and specification defaults. Do not treat Burgas or public contacts as approved. |

## 14. Verification and evidence

ASOS-002 added the mobile Gradle wrapper and Xcode project. ASOS-007 added the
Go module and checked `make dev-up`, `make db-migrate`, `make test-backend`
and `make admin-check` with Docker. ASOS-008 added and verified `make contract-check`.
See the [testing standards](standards/testing.md) for commands and evidence.
ASOS-011 provides local integration and lint checks. Remote execution is manual.

For each task, save the date, commit and file state, environment, command, result and limitations in docs/test-evidence/. Keep device evidence separate from build, sandbox separate from store approval and fake adapters separate from provider proof. Do not repeat a passing check on unchanged behavior without a reason.

Tests must detect missing behavior in critical scenarios: concurrent claim, idempotency, private projections, worker crash and recovery, media substitution, access revocation and deletion, and purchase recovery. The primary integration layer uses real PostgreSQL/PostGIS.

### Acceptance criteria traceability

| AC | Main evidence tasks |
|---|---|
| AC-01 | ASOS-004, ASOS-009, ASOS-015 |
| AC-02, AC-03 | ASOS-003, ASOS-012, ASOS-015, ASOS-042 (Android AC-02) |
| AC-04, AC-05, AC-06 | ASOS-013, ASOS-015 |
| AC-07, AC-08, AC-09, AC-10 | ASOS-017, ASOS-018 |
| AC-11, AC-12 | ASOS-019 |
| AC-13, AC-14 | ASOS-024 |
| AC-15 | ASOS-022 |
| AC-16, AC-17 | ASOS-005, ASOS-022, ASOS-023 |
| AC-18, AC-19, AC-20 | ASOS-025 |
| AC-21 | ASOS-014, ASOS-018, ASOS-020, ASOS-026 |
| AC-22 | ASOS-012, ASOS-014, ASOS-016 |
| AC-23 | ASOS-021, ASOS-027 |
| AC-24 | ASOS-016, ASOS-019 |
| AC-25 | ASOS-020 |
| AC-26 | ASOS-009, ASOS-010, ASOS-017 |
| AC-27 | ASOS-028 |
| AC-28 | ASOS-032 |
| AC-29, AC-30, AC-31 | ASOS-006, ASOS-030, ASOS-031 |
| AC-32 | ASOS-029 when OFF; ASOS-031 for M1 |
| AC-33 | ASOS-029 |
| AC-34 | ASOS-010, ASOS-026, ASOS-027 |
| AC-35 | ASOS-001–006, ASOS-023, ASOS-025, ASOS-031, ASOS-034/035 |
| AC-36 | ASOS-014, ASOS-019 |

## Appendix A. Product route inventory

This planning inventory maps routes to implementation tasks. The [product OpenAPI](../contracts/openapi.yaml) defines the wire contract under `/api/v1`. Use the specification and OpenAPI when implementing handlers. Conditional store webhooks are specified when their verification integration is selected.

Common types: Id = UUID; Instant = UTC ISO 8601; Point = {lat:number[-90,90], lon:number[-180,180]}; Cursor = opaque string without private fields. Page<T> = {items:T[], next_cursor:Cursor|null}; list default 30/max 100, spatial search separately up to 500 items with zoom_in_required. Client-supplied IDs do not grant permissions. Response DTOs are distinct from database structs.

Common commands: Versioned = quoted If-Match; Idempotent = Idempotency-Key with a body hash and current access check on replay; StaffAction = {reason:string} + Versioned for the case being changed. Reason and free text are private by default. Error = {error:{code,message_key,request_id,field_errors:[{field,code}],retry_after_seconds:number|null}}. Successful deletion or logout may return 204 without a DTO.

### A1. Core DTOs

| DTO / command | Fields and access boundaries |
|---|---|
| PublicConfig | flags, public limits, enabled regions, terms_version, privacy_version; no keys or server secrets |
| ServiceRegion | id, name, polygon, enabled, timezone, operator_hours, locale; public policy subset |
| RegionalContact | id, region_id, category/capability, organization/name, phone/URL, hours, verified_at, expires_at; show when expired |
| GeoSearchRequest / GeoReverseRequest | query + region/locale, or Point; rate and length limits and processing purposes |
| GeocodeResult | provider reference, display label, Point, accuracy if known; do not log private requests or responses |
| EmailChallengeRequest / EmailChallenge | email, locale → challenge_id, expires_at, resend_after; neutral response |
| EmailVerifyRequest | challenge_id, code, terms_version, privacy_version; the server records which documents were shown |
| MobileSession / RefreshRequest | opaque access_token, refresh_token, expiries; refresh request with a separate retry key; tokens go only to the mobile auth endpoint |
| Me / UpdateMe | id, display_name, locale, account state, safe role indicators; only allow approved display_name/locale/contact updates, without role or verification changes |
| PublicCase | id, animal_type, situation, public status, observed_at/updated_at, public point\|null, public_area; no free text, photos, private events or sequences, or exact distance |
| PreacceptCase | PublicCase + allowed structured observations and urgency, approximate distance from the public point and available action permissions; media descriptor only through a separate access request |
| ParticipantCase | case id/version, status/response state, observations, exact location, private details, active assignment and contact only with consent; check current access for each request |
| ClosedCaseSummary | safe short outcome and history, without new exact location, media or chat grants; separate read-only access period for the former responder |
| CreateCase | client_request_id, animal_type, situation, observations, urgency, observed_at, location{lat,lon,source,accuracy_m?}, private_landmark?, description?, reporter_is_nearby; no media IDs |
| UpdateCase | Versioned + fields the reporter can edit; the allowed subset depends on state; coordinates → event |
| ClaimCase / ReleaseCase | Versioned + Idempotent; claim does not accept responder_id; release requires reason and returns an authorized safe view or 204 |
| ProgressCase | Versioned + Idempotent + event type from the allowed set; retries do not duplicate history |
| CompleteCase / CancelCase | Versioned + Idempotent + outcome/outcome_note or cancel_reason/note; role rules from §5 |
| ReopenRequest | reason and disputed outcome or observation; does not change status directly |
| CaseEvent | id, type, actor label only if authorized, created_at, allowed payload; private reference stays outside the public projection |
| Follow / Observation | case id; observation: structured facts, observed_at, private_note?; response does not grant participant access |
| ResponderApplication / ResponderProfile | name/organization, contact for verification, proposed area, animal types, requested capabilities, availability; matching uses only the staff-approved area |
| CaseMessage / SendMessage | id, assignment_id, sender, sent_at, plain_text; command assignment_id/client_message_id/plain_text; current participants only; staff have separate authorized read access for a justified task, with audit, and cannot send through participant chat |
| DeviceRegistration / Device | device_id, platform, provider_token, locale → id/state; associated only with the current user |
| Notification | id, type, safe case reference, created_at/read_at; an owner-only complaint reply includes a report ID and approved reply key |
| UploadRequest / UploadSession | declared type/size → id, short PUT URL, required headers, expires_at, limits; check quota and ownership before issuing |
| CompleteUpload / MediaState | idempotent completion command → media id, processing_state, sensitivity, moderation_state; raw and final bucket keys are not client identifiers |
| MediaAccess | short GET descriptor or authenticated stream descriptor, expires_at, content type; depends on current access and state, no-store |
| ReportRequest / ReportReceipt | target type/id, reason, private explanation → id/status; do not return another participant's content |
| BlockRequest / BlockResult | blocked_user_id → block state and permitted state of the affected case, without another user's data |
| DeletionRequest / DeletionStatus | fresh auth proof, confirmation → request id/status, requested_at, disclosed deadlines and exceptions; staff summary without raw content |
| SupportConfig | enabled flags, platform product IDs; localized checkout prices come from the store |
| SupportTransactionRequest / SupportTransaction | store, product_id, signed proof/purchase token → id, evidence_status, processing state; amount is not accepted as trusted proof |

### A2. Admin routes and DTOs

All routes require staff auth, server-side role and region policy, and safe audit. CSRF protects changes; critical actions require fresh MFA. Check object scope independently of region_id in the request. Staff do not get generic public CRUD over tables.

| Route | Request / response |
|---|---|
| POST /admin/auth/email/challenge | EmailChallengeRequest → EmailChallenge; same external response shape for unknown and non-staff addresses |
| POST /admin/auth/email/verify | EmailVerifyRequest → StaffLoginState{mfa_required,enrollment_required}; short-lived preauth cookie only, without full staff access |
| POST /admin/auth/mfa/enroll; POST /admin/auth/mfa/verify | fresh preauth/enrollment session; enrollment → TOTP setup secret and recovery material once, with no-store; verify{code} → StaffSession{user,role,regions,expires_at,csrf_token}, cookie |
| POST /admin/auth/step-up; POST /admin/auth/logout; GET /admin/me | fresh factor → step-up expiry; logout 204; me → StaffSession without reusable secrets |
| GET /admin/cases; GET /admin/cases/{id} | region/status/urgent/unassigned/stale/cursor filters → Page<StaffCaseSummary>; detail → StaffCase, private data only as needed and audited |
| GET /admin/cases/{id}/outreach | StaffCaseOutreach with the current task, channels and fixed replies |
| POST /admin/cases/{id}/remind, /contact | Version, idempotency key and StaffCasePrompt → StaffPostedOutreach. Contact requires fresh MFA. |
| POST /admin/cases/{id}/assign | StaffAction + responder_id → ParticipantCase/StaffCase; server-side eligibility and one active assignment |
| POST /admin/cases/{id}/release, /progress, /complete, /cancel, /reopen | StaffAction + corresponding lifecycle command → current StaffCase; same domain invariants |
| POST /admin/cases/{id}/merge | StaffAction + target_case_id + expected versions of both cases → MergeResult{source,target}; source becomes cancelled/duplicate, chats stay separate |
| GET /admin/responders; GET /admin/responders/{id}; POST /admin/responders/{id}/review | queue → Page<ResponderReviewItem>; review{outcome,approved_capabilities,approved_area_request_id?,reason} → StaffResponderReviewDetail + ReviewRecord{id,reviewer,time,reason} |
| GET /admin/reports; GET /admin/reports/{id}; POST /admin/reports/{id}/decision | queue → Page<ReportSummary>; detail subject to scope; decision{action,reason,target} → ReportDecision{id,status,action,actor,time} |
| POST /admin/reports/{id}/message/access | StaffReasonInput → StaffReportedMessage. Current regional scope, active complaint or appeal and audited access to that target only. |
| GET /admin/media; POST /admin/media/{id}/access; POST /admin/media/{id}/decision | restricted/pending queue → Page<MediaReviewItem> without bytes or URLs; access{reason} → MediaAccess; decision{moderation_state,sensitivity,reason} → MediaState |
| POST /admin/cases/{id}/moderation; POST /admin/messages/{id}/moderation | StaffAction + visibility/moderation action → permitted case/message status; no raw text in audit |
| GET /admin/users/{id}; POST /admin/users/{id}/status; POST /admin/users/{id}/deletion-request | UserAdminView with minimal contact data; status{status,reason}/deletion{reason,fresh_auth} → result and coordination task; destructive actions require explicit confirmation |
| GET/POST /admin/contacts; PATCH/DELETE /admin/contacts/{id} | ContactInput{region,category,name,phone/URL,hours,verified_at,expires_at,reason} → RegionalContact/204 |
| GET /admin/jobs; POST /admin/jobs/{id}/requeue | Page<JobSummary>{id,kind,state,attempts,due,last_safe_error}; requeue{reason} → JobSummary; no raw payload |
| GET /admin/operator-tasks; POST /admin/operator-tasks/{id}/resolve | Page<OperatorTask>{id,type,case_id,created_at,due,state}; resolve{reason} → state; does not close the case |
| GET /admin/deletion-jobs | Page<DeletionStatus>; audit by scope, without returning deleted fields |
| GET /admin/audit | cursor/actor/action/region/target filters → Page<AuditEvent>{id,actor,action,target,region,reason,request_id,time}; no PII |
| GET/POST /admin/regions; PATCH /admin/regions/{id}; PATCH /admin/config | admin-only RegionInput/ConfigPatch with reason → safe configuration; this API does not edit secrets |
| POST /admin/staff/{user_id}/roles; DELETE /admin/staff/{user_id}/roles/{role_id} | admin + fresh MFA; StaffRoleInput{role,region_id,reason} → StaffRole{id,user,role,region,assigned_at}; no self-promotion through a moderator endpoint |

StaffCaseSummary contains safe queue fields and technical state. StaffCase extends ParticipantCase only with allowed moderation and coordination data. StaffLoginState and incomplete MFA do not grant access to admin routes. Access to chat, contacts or extreme media requires a reason and a separate audit event even with a staff role. The public web deletion page API uses user reauthentication instead of staff cookies.

## Appendix B. Basis for the initial spike

Official pages were reviewed on 2026-11-06. They establish the need for checks but do not prove compatibility of a particular build:

- [MapLibre Compose](https://maplibre.org/maplibre-compose/) supports Android and iOS and warns that the API is unstable. Keep AnimalMap as a separate boundary and pin versions.
- [Room KMP setup](https://developer.android.com/kotlin/multiplatform/room) requires platform database builders and KSP target setup. The example at the time used an alpha dependency; do not automatically adopt its version as the selected stable stack.
- [Compose compatibility](https://kotlinlang.org/docs/multiplatform/compose-compatibility-and-versioning.html) ties compatibility to Kotlin, Gradle, AGP and Xcode. A documented version list does not replace Android and iOS build and device evidence.

The initial estimate predates the device rehearsals. Use the [current progress
and next steps](progress.md#next-steps) and [M0 matrix](test-evidence/m0-acceptance.md)
for remaining work. Task numbers describe scope rather than release approval.
