# Animal SOS project review

**12 December 2026 · Local main at `4932b7a` · Android-first pilot in Bulgaria**

This review records the baseline at the revision above. Line references refer
to that revision. See the [engineering follow-up](test-evidence/asos-048-pilot-readiness.md)
for changes and remaining release checks.

## Recommendation

Proceed with internal rehearsals using synthetic cases. Keep invitations on hold. The first change worth making is to let a reporter correct the location of an active case and verify that the assigned responder sees the correction. The next two risks for a field trial are the lack of a real base map in the Android release and ambiguous recovery after photo processing fails.

There is strong local evidence for a single winning responder, retries after lost responses, restricted participant access and handoff after suspension. The remaining work includes product changes that can be tested without provider credentials. A successful backend test cannot establish whether someone can complete the same task on a phone.

This review follows the [specification](specification.md), [implementation plan](implementation-plan.md), [acceptance matrix](test-evidence/m0-acceptance.md#acceptance-criteria) and [release checklist](release/m0-checklist.md). It covers all major components and the 33 M0 criteria, with source inspection of the paths below. Fresh checks, historical device evidence and risks inferred from code are identified separately. It is a technical review, with no release approval, legal opinion or penetration test.

## What works and why it matters

| Area | Evidence and interpretation |
| --- | --- |
| Identity and registration | Email codes, session renewal, revocation, policy acceptance, staff MFA and region scope have Docker tests. [Ordinary onboarding](https://github.com/DmitryPostolenko/animal-sos/blob/4932b7a479a32ad2ee837d1e729ac21294b2e94a/backend/internal/integration/volunteer_onboarding_test.go) and [specialist review](https://github.com/DmitryPostolenko/animal-sos/blob/4932b7a479a32ad2ee837d1e729ac21294b2e94a/backend/internal/integration/responder_verification_test.go) are distinct. A user who opts in, supplies an area and is available can take eligible ordinary cases. Specialist capabilities require approval. |
| Draft and publication | [Room recovery](../mobile/composeApp/src/commonMain/kotlin/animalsos/drafts/DraftRepository.kt#L15) preserves a pending submission across restart and checks the owner. The [creation lookup](https://github.com/DmitryPostolenko/animal-sos/blob/4932b7a479a32ad2ee837d1e729ac21294b2e94a/backend/db/queries/cases.sql#L15) uses author and client request ID. [AC-05 and AC-06](test-evidence/m0-acceptance.md#L89) include a lost response and a changed retry. Keeping the original identity matters when the user cannot tell whether the first request arrived. |
| Geography and privacy | [PostGIS](https://github.com/DmitryPostolenko/animal-sos/blob/4932b7a479a32ad2ee837d1e729ac21294b2e94a/backend/db/queries/geo.sql#L40) projects a public grid point with a region check. [Public search](https://github.com/DmitryPostolenko/animal-sos/blob/4932b7a479a32ad2ee837d1e729ac21294b2e94a/backend/internal/cases/public_list.go#L75) bounds requests and ties cursors to filters. Exact points, private observations and participant photos have separate read paths. Maintain this separation when changing the map. |
| Assignment and outcomes | [Transaction and lock handling](https://github.com/DmitryPostolenko/animal-sos/blob/4932b7a479a32ad2ee837d1e729ac21294b2e94a/backend/internal/cases/assignment.go#L81) and a [partial unique index](https://github.com/DmitryPostolenko/animal-sos/blob/4932b7a479a32ad2ee837d1e729ac21294b2e94a/backend/db/migrations/0009_case_assignments.sql#L15) protect the same invariant. The [race test](https://github.com/DmitryPostolenko/animal-sos/blob/4932b7a479a32ad2ee837d1e729ac21294b2e94a/backend/internal/integration/assignment_test.go#L61) requires one winner and 19 conflicts and exercises rollback. The [outcome checks](test-evidence/asos-019-case-outcomes.md) distinguish a recorded handover from confirmed recovery. |
| Coordination | [Chat](test-evidence/asos-020-private-case-chat.md), [blocking](test-evidence/asos-021-pair-blocking.md) and [inbox delivery](test-evidence/asos-022-in-app-notifications.md) cover changing access and retries. The [handoff rehearsal](test-evidence/asos-024-no-response.md#L149) follows the same case from suspension through no candidates, a later eligible specialist and reassignment. That is useful evidence for a small responder pool. |
| Staff and moderation | The [staff workspace](../admin/src/regional/StaffWorkspace.tsx) includes case queues, applications, moderation, operations and audit. [Media grants](https://github.com/DmitryPostolenko/animal-sos/blob/4932b7a479a32ad2ee837d1e729ac21294b2e94a/backend/db/migrations/0017_media_access.sql#L44) are conditional. The [staff viewer](../admin/src/cases/CasePhotos.tsx#L18) clears the image on backgrounding and expiry. [Android viewer evidence](test-evidence/asos-047-android-photo-lifecycle.md) covers loss of connectivity and returning from Home. |
| Deletion and recovery | [Account and case deletion](test-evidence/asos-028-deletion.md) and the [encrypted restore drill](test-evidence/restore-drill.md#L23) address the risk of restoring previously revoked access. The local drill exercises journal replay. Independent storage, key custody and remote media reconciliation still need a hosted drill. |
| Paid support | [Public configuration](https://github.com/DmitryPostolenko/animal-sos/blob/4932b7a479a32ad2ee837d1e729ac21294b2e94a/backend/internal/publicconfig/config.go#L41) keeps both payment flags off. AC-32 belongs in M0. Purchase and ledger work under AC-29 to AC-31 belongs to M1 and should stay outside the rescue flow. |

## Findings and acceptance checks

### 1. High · The reporter cannot correct a published location from the app

**Confirmed in source.** [US-03](specification.md#L256) requires manual updates when the animal moves and a way to change “I'm nearby”. The [patch parser](https://github.com/DmitryPostolenko/animal-sos/blob/4932b7a479a32ad2ee837d1e729ac21294b2e94a/backend/internal/cases/patch_input.go#L41) and [transaction](https://github.com/DmitryPostolenko/animal-sos/blob/4932b7a479a32ad2ee837d1e729ac21294b2e94a/backend/internal/cases/update.go#L229) support edits, version checks, history and a notice for an assigned responder. The [integration suite](https://github.com/DmitryPostolenko/animal-sos/blob/4932b7a479a32ad2ee837d1e729ac21294b2e94a/backend/internal/integration/case_views_test.go#L312) even exercises rollback when writing the notice fails.

The [mobile case API](../mobile/composeApp/src/commonMain/kotlin/animalsos/cases/CaseApi.kt#L12), [lifecycle actions](../mobile/composeApp/src/commonMain/kotlin/animalsos/cases/CaseLifecycleApi.kt#L67) and [reporter screen](../mobile/composeApp/src/commonMain/kotlin/animalsos/cases/CaseBrowserScreen.kt#L311) expose no corresponding edit. The PATCH in [HttpCaseApi](https://github.com/DmitryPostolenko/animal-sos/blob/4932b7a479a32ad2ee837d1e729ac21294b2e94a/mobile/composeApp/src/commonMain/kotlin/animalsos/cases/HttpCaseApi.kt#L375) changes the responder profile. A witness observation can add context but leaves the destination unchanged. A responder could continue toward an obsolete point.

**Acceptance.** Publish, move the point before acceptance, claim, then move it again with the responder screen open. Confirm one version increment and one event per accepted edit, one notice for the assigned move, a refreshed private destination and only an approximate public point. Repeat with a lost response, a stale version, an invalid region and a concurrent reassignment. Allow a nearby-status change without moving the animal.

**Related consent gap.** The [server](https://github.com/DmitryPostolenko/animal-sos/blob/4932b7a479a32ad2ee837d1e729ac21294b2e94a/backend/internal/cases/patch_input.go#L110) accepts phone sharing bound to an assignment. The [responder screen](../mobile/composeApp/src/commonMain/kotlin/animalsos/responder/CaseAssignmentScreen.kt#L229) can render it, but the reporter has no corresponding control. Keep chat usable on its own. If enabling phone sharing, require explicit opt-in, revocation and a test that a replacement responder never inherits consent.

### 2. High · The Android release has a demonstration grid for nearby cases

**Confirmed in source.** The [release host](../mobile/androidApp/src/release/kotlin/dev/animalsos/spike/Deployment.kt#L11) selects manual reporting and `Demo` for nearby cases. [Map rendering](../mobile/composeApp/src/commonMain/kotlin/animalsos/map/AnimalMap.kt#L64) offers a bundled grid, a failure fixture and manual mode. Native location is enabled, and public case markers can come from the backend. The grid supplies no street context. Supplying a provider key alone will not change the selected rendering path.

**Acceptance.** Keep manual coordinates and the list available during outages. Add a configurable real style with attribution and a build check that prevents accidentally choosing the fixture for field use. Test the successful branch locally with a controlled style and the failure branch with the existing rehearsal. Check streets, gestures, location permission and degraded service on the actual signed pilot build before inviting testers.

### 3. High for photo recovery · A failed photo can look like a pending photo

**Confirmed across the worker, SQL and UI.** The [worker](https://github.com/DmitryPostolenko/animal-sos/blob/4932b7a479a32ad2ee837d1e729ac21294b2e94a/backend/internal/media/worker.go#L127) records terminal decode failure. The [mobile model](../mobile/composeApp/src/commonMain/kotlin/animalsos/media/Photo.kt#L33) reduces those states to a ready flag. The [photo panel](../mobile/composeApp/src/commonMain/kotlin/animalsos/media/PhotoPanel.kt#L86) uses the same unavailable message for queued, processing and failed items. Reporters can remove a visible item. At three items the add button disappears. [AC-18](test-evidence/m0-acceptance.md#L102) demonstrates retry after a broken upload and server handling of corrupt media. A successful transfer followed by a decode failure needs its own mobile check.

**Related risk inferred from the queries.** The [participant projection](https://github.com/DmitryPostolenko/animal-sos/blob/4932b7a479a32ad2ee837d1e729ac21294b2e94a/backend/db/migrations/0017_media_access.sql#L51) hides blocked items even from the reporter, while [quota accounting](https://github.com/DmitryPostolenko/animal-sos/blob/4932b7a479a32ad2ee837d1e729ac21294b2e94a/backend/internal/media/upload.go#L61) counts attached items until deleted. Three blocked attachments could leave the panel offering an upload the API will reject. This combination was not reproduced on a device. Keeping a moderation quota may be intentional.

**Acceptance.** Show pending and failed states separately, with a clear remove-and-replace path for failed files. Use the server's remaining upload capacity or a clear quota response without disclosing hidden content. Try three failed files and three staff-blocked files independently. Preserve the case, revocation and the moderation limit throughout.

### 4. Medium · A single tap cannot distinguish cases in the same grid cell

**Source-based risk.** [Public projection](https://github.com/DmitryPostolenko/animal-sos/blob/4932b7a479a32ad2ee837d1e729ac21294b2e94a/backend/db/queries/geo.sql#L46) deliberately maps multiple exact points to the same position. [The marker callback](../mobile/composeApp/src/commonMain/kotlin/animalsos/map/AnimalMap.kt#L103) selects the first hit. The list provides a fallback. The [AC-22 rehearsal](test-evidence/m0-acceptance.md#L106) used one case per area, leaving coincident pins untested. [Section 7](specification.md#L403) also asks for clustering and animal, status and situation filters. The [server filter](https://github.com/DmitryPostolenko/animal-sos/blob/4932b7a479a32ad2ee837d1e729ac21294b2e94a/backend/internal/cases/public_list.go#L57) has those fields. The shared nearby request currently accepts only viewport and cursor.

**Acceptance.** Seed two cases inside one public cell and a third outside it. Offer a count and a choice of cases. Check that every case is accessible and that filtering, paging and clearing the area preserve parity between pins and rows. Never separate pins using private coordinates.

### 5. Medium · The operator needs a responder ID to complete a handoff

**Confirmed workflow friction.** Staff can [filter responders by region and verification](../admin/src/responders/Responders.tsx#L60). The [assignment form](../admin/src/cases/CaseActions.tsx#L93) asks for an eligible responder UUID. The prior handoff rehearsal establishes that assignment works with a known candidate. It leaves open how a new operator finds someone eligible for this specific case among recently approved, unavailable and out-of-area volunteers.

**Acceptance.** Have an operator find a late replacement starting from the open task, without a supplied ID. Offer a case-scoped list with minimum necessary details and an explicit empty state. Recheck eligibility on submission, including a suspension between selection and save. Preserve the existing task until a valid assignment succeeds. This assists exceptional handoffs while ordinary claims remain voluntary.

### 6. Medium · The interface makes users calculate how old a sighting is

**Confirmed in source.** The [draft](../mobile/composeApp/src/commonMain/kotlin/animalsos/report/DraftScreen.kt#L303), [case card](../mobile/composeApp/src/commonMain/kotlin/animalsos/cases/CaseBrowserScreen.kt#L530) and [inbox](../mobile/composeApp/src/commonMain/kotlin/animalsos/notifications/InboxScreen.kt#L137) display UTC text. The [timeline](../mobile/composeApp/src/commonMain/kotlin/animalsos/cases/CaseLifecycleScreen.kt#L28) renders raw instants. [The time requirement](specification.md#L666) calls for localized and elapsed time. Observation age, last case update and the last successful refresh answer different questions when an animal is moving.

**Acceptance.** Use one shared display formatter. Keep UTC on the wire. Verify English and Bulgarian with a device in Europe/Sofia across midnight, a clock change, a stale cached result and a recent update to an older sighting. Read these labels at large font size and with a screen reader.

### 7. Medium for operations · Retention can accumulate a backlog

**Capacity inference.** The [worker](https://github.com/DmitryPostolenko/animal-sos/blob/4932b7a479a32ad2ee837d1e729ac21294b2e94a/backend/internal/platform/deletion.go#L47) waits one minute after each retention pass. [Pruning](https://github.com/DmitryPostolenko/animal-sos/blob/4932b7a479a32ad2ee837d1e729ac21294b2e94a/backend/internal/deletion/cleanup.go#L140) handles up to 256 expired audit entries and one eligible closed case per transaction. One healthy worker could therefore prune at most about 1,440 cases per day, less with competing work. A recovery backlog of 300 cases would take roughly five hours even if database work were instant. This concerns scheduled retention after closure. Explicit deletion requests have a separate cleanup path.

**Acceptance.** Measure the oldest overdue record and remaining eligible count following an outage. Exercise bounded catch-up with a concurrent reopen and media cleanup. Set an alert against the approved retention window. No overdue real records were examined.

### 8. Medium for growth · The intensive workload misses the write target

**Prior measurement.** In the [pilot polling profile](test-evidence/performance.md#L61), p95 create and claim latency was approximately 29 ms and 40 ms. With [40 reads and ten writes per second](test-evidence/performance.md#L23), those values rose to 1,172 ms and 1,081 ms against a one-second target. The two-CPU database reached about 198% sampled CPU. Those results describe the recorded Docker setup only.

**Acceptance.** Rehearse the expected roster, chat polling and fan-out on the proposed host. Save latency, lock waits, query plans and delivery lag under both profiles before choosing an optimization or raising the pilot limit.

### 9. Medium for rollout · A group sign-in can share one mail allowance

**Deployment risk, already noted in the [private ingress runbook](runbooks/private-pilot.md#L33).** A loopback proxy can make several devices share the same apparent client address. [Production defaults](../infra/compose.prod.yaml#L108) allow 30 code sends and 100 verification attempts per IP per hour. The [integration script](../scripts/ci-integration.sh#L34) raises both to 200 for its case scenarios. Passing those scenarios does not establish that the intended group can sign in together through the chosen ingress.

**Acceptance.** Rehearse a group arrival with synthetic mail, normal limits and a resend. Check aggregate counts and the retry message. Verify the actual proxy path before approving invitations. Preserve rate limits and trust only configured proxies.

### 10. Lower priority · Client responsibilities make it easy to miss a workflow

The 765-line [HTTP adapter](https://github.com/DmitryPostolenko/animal-sos/blob/4932b7a479a32ad2ee837d1e729ac21294b2e94a/mobile/composeApp/src/commonMain/kotlin/animalsos/cases/HttpCaseApi.kt#L71) handles complaints, device registration, inbox, publication, responders and assignments. The admin's 24 tests are concentrated in [one file](../admin/tests/staff.test.tsx). The concrete maintenance problem is that a server operation can pass contract and integration checks while its intended actor has no control to invoke it, as in finding 1.

When adding the reporter edit, give the command a narrow interface with request and conflict tests. Keep the shared session and transport logic. Add a UI check that begins on the reporter's screen. Split staff tests by workflow as they change, keeping common fixtures shared. A broad rewrite would delay the field fixes.

## Documentation and reproducibility

| Finding | Recommended correction |
| --- | --- |
| [README](../README.md#L56) says checks run on pull requests. The [workflow](../.github/workflows/ci.yml#L3) and [testing standard](standards/testing.md#L178) select manual dispatch. | Describe local verification and optional manual dispatch. Keep automatic Actions disabled. |
| [README introduction](../README.md#L3) emphasizes verified responders. The [onboarding rules](specification.md#L264) allow immediate ordinary matching under the eligibility rules. | Explain the ordinary and specialist paths together. Distinguish regional reference contacts from volunteers who accept individual cases. |
| The [implementation plan](implementation-plan.md#L594) still names ASOS-011 as next. [Progress](progress.md#next-steps) treats stale notices as pending and its verification section still lists API 28 runtime. [API 28](test-evidence/asos-043-android-api28-pilot.md) and [stale notice](test-evidence/asos-041-stale-eligibility-notice.md) rehearsals already exist. | Make the matrix the current index. Label old results by date, artifact and environment. Keep real push taps and physical-device checks open. Preserve historical evidence. |
| The reviewed revision contains 42 completed plan files and two active, blocked plans. [ASOS-029](plans/active/030-mobile-m0-readiness.md) needs physical accessibility and permissions. [ASOS-034](plans/active/033-m0-closed-pilot-acceptance.md) needs acceptance evidence. | Track the Android trial separately from the two-platform M0 decision. A count of completed plans would overstate readiness. |
| In the working tree, the rollout decisions, hosting options and four policy editions are outside the reviewed commit. Each local edition has the same 13 distinct unresolved placeholders. [Export](../scripts/pilot-policies.py#L45) rejects them. | Decide which drafts to version as drafts. Keep approved inputs distinct, confirm the operator, contacts, age and retention terms, then verify the three revisions against the API. A fresh checkout currently lacks those local drafts. |

The shared UI has 500 English and 500 Bulgarian resource keys. Key sets and the scanned format arguments match. This says nothing about linguistic quality. Four policy languages and two interface languages match different scopes. Ukrainian and Russian policy files do not localize the app.

## Release boundary

The [ten M0 gates](specification.md#L1104) remain open for sign-off in the checklist. The distinction below matters for an Android-first decision.

| Gate | Local position | Evidence still needed |
| --- | --- | --- |
| 1 · Devices | Prior Android API 28/36 rehearsals and iOS development checks | Signed Android flow, permissions, TalkBack and physical network changes. Full M0 also requires iOS and VoiceOver. |
| 2 · Critical defects | Race, access, rollback and replay checks cover important failure paths | Review the actual candidate and resolve critical access, race or loss findings. No blanket security assurance follows from this review. |
| 3 · Response and fallback | Local acceptance, no candidates, timeout, handoff and recovery | Repeat on the intended build with the duty operator and real hours. |
| 4–5 · People and coverage | Volunteer self-selection and scoped regional data exist | Confirm a Bulgarian service area, hours, operator and backup, moderation owner, willing responders and any published contacts. An individual volunteer needs no directory entry to claim a case. |
| 6 · Private media and moderation | Local storage, processing, staff decisions, block and revocation checks | Close photo recovery gaps and repeat access and deletion against the selected storage. |
| 7 · Deletion and policy | In-app and web paths, worker and local policy tooling | Reviewed editions, monitored contacts, reachable deletion URL and a timed rehearsal. |
| 8 · Recovery | Local encrypted restore and deletion replay | Independent backup, journal and keys, off-host restore, object reconciliation and measured recovery objectives. |
| 9 · Release artifact | [Local bundles](test-evidence/m0-acceptance.md#L64) used synthetic inputs. The [Android build](../mobile/androidApp/build.gradle.kts#L26) still uses the development application ID and version. | Final package and signing, approved policy revisions, reachable private HTTPS, working email and a fresh install and upgrade with standard trust. |
| 10 · Provider failure | [Local failure drills](test-evidence/android-pilot-local-readiness.md#L60) cover simulated loss. [Base deployment](runbooks/deployment.md#L26) leaves reporting and optional providers gated. | Confirm the intended provider configuration, real outage behavior and recovery. Retain manual entry and inbox fallback. |

**iOS has an implementation dependency.** The [host](../mobile/iosApp/AnimalSOS/SceneDelegate.swift#L30) enables local auth only on a debug simulator. The [shared entry point](https://github.com/DmitryPostolenko/animal-sos/blob/4932b7a479a32ad2ee837d1e729ac21294b2e94a/mobile/composeApp/src/iosMain/kotlin/animalsos/MainViewController.kt#L48) supplies no backend origin otherwise, and the [app](https://github.com/DmitryPostolenko/animal-sos/blob/4932b7a479a32ad2ee837d1e729ac21294b2e94a/mobile/composeApp/src/commonMain/kotlin/animalsos/App.kt#L300) falls back to local drafts. An iPhone field test will require deployment wiring first. Keep this on the separate iOS track while distribution is paused.

## Verification on this review

Build checks used an archive of `4932b7a479a32ad2ee837d1e729ac21294b2e94a` to isolate existing local edits to the admin manifest and release documents. The document and localization checks also covered the working tree. Backend, database, worker and admin tests ran in Docker. No external service credentials, real participants or GitHub Actions runs were used.

| Check | Result |
| --- | --- |
| Android offline Gradle | Runtime dependency locks, `testAndroidHostTest`, `assembleDebug` and `lintDebug` passed. 141 tests in 18 suites, zero skipped. Lint reported zero errors and five warnings covering target SDK, backup configuration, launcher icon and two Kotlin suggestions. |
| Go and SQL | Docker `backend-test`, `backend-lint` and an isolated sqlc regeneration comparison passed. |
| [OpenAPI validator](../contracts/check.py#L118) | Valid OpenAPI 3.1, 118 operations, 69 fixtures and 45 inline examples. This checks schemas and examples. Mobile feature reachability needs separate tests. |
| Admin | Type checking, build, 24 tests and Biome passed. A browser rehearsal with an operator is separate evidence. |
| [Integration driver](../scripts/ci-integration.sh) | Passed with the isolation adjustments below. The run logged 44 top-level Go test passes across its commands and no skips or failures. It exercised migration replay and rollback, PostGIS, Mailpit, mobile and staff auth, claim contention, chat, notifications, moderation, local media, deletion and journal replay. |
| Tooling | Local Docker ShellCheck and actionlint passed. Gitleaks found no leaks in the Git-visible working tree, including this report. Ignored files and Git history were outside the scan. |
| Documentation | Resolved all 360 relative links across 116 Markdown files in the source archive and all 471 across 124 Markdown files in the working tree, including this report. All 33 expected M0 rows occur exactly once. The other three rows of the 36-criterion specification cover M1 purchases. |

**Reproduction caveat.** Standard Compose network allocation failed because the host had exhausted its default address pools. The private archive also unpacked the Nginx configuration without read access for the container user. The isolated rerun supplied unused subnets to the temporary Compose projects and restored normal read permissions inside the copy. Test commands and product logic were unchanged. The ordinary checkout had a readable Nginx file. No project network or file-mode change is proposed.

**Limits.** No new emulator, physical device, iOS build, signed bundle, live provider, hosted restore, dependency advisory scan or load test was run for this review. Device, restore and performance observations above refer to the linked prior evidence. The tests do not certify the uncommitted admin manifest or a future distribution build.

## Suggested sequence

1. Fix published location and nearby updates first. Run the same case through reporter, responder and public views, including an assignment change.
2. Exercise post-processing failure and moderation quota on Android. Preserve the existing successful retry and revocation cases.
3. Make overlapping cases selectable, add filters and localize time. Separate the field map configuration from the test grid.
4. Rehearse a handoff without a preselected ID, group sign-in at normal limits and retention catch-up. Update the dated project index as each result becomes available.
5. After the pilot inputs are agreed, verify one identified Android artifact against one staging environment. Record the remaining iOS gate independently.

The first four steps can begin with local fixtures. The final decision needs the intended people, service area, operating hours, approved policies, infrastructure, provider choices, distribution identity and device evidence.
