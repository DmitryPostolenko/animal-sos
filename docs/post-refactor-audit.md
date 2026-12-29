# Animal SOS post-refactor audit

29 December 2026 · [Reviewed revision](https://github.com/DmitryPostolenko/animal-sos/commit/cbf0643158d5d4d01ca4cf5d691e4aa1cf202fc2) · Main `cbf0643` · Android-first pilot in Bulgaria

## Decision

**Keep the closed pilot on hold.** The modular monolith is a viable base for the next release. Preserve continuity of assistance, prevent retries from becoming new commands and give staff a reliable view of actions in flight. A further directory reorganization would leave these failures in place.

A reporter can submit a sensitive SOS and receive no dedicated operator signal through normal dispatch. An ordinary volunteer can remain the sole assignee after losing access to coordination. A client can replace a pending observation key after the server asks it to wait. Staff can close a moderation screen while a confirmed command is still waiting for a second factor, then lose sight of the result. These are separate failures with different remedies.

This review covers the current tree. Some behaviors were deliberately preserved during the refactor and some predate it. Reproduction on this revision establishes current behavior. It does not date the introduction of a problem.

| Priority | Decision | Evidence |
| --- | --- | --- |
| P1 · continuity | Resolve restricted intake and assignment handling before involving real reporters. | A1–A2 |
| P1 · command safety | Preserve retry identity, provide a recovery path for permanent conflicts and make outstanding staff writes visible. | A3–A5 |
| P1 · operator readiness | Provide a safe way to review the reported item and complete the required stalled-case actions. | A6–A7 |
| P2 · operational correctness | Repair event and queue accounting, reconcile timing and notification rules, and finish the recovery procedure. | B1–B6 |
| P2 · mobile reliability | Correct the observation default and verify picker lifecycle transitions on the optimized build. | B7–B8 |
| Verification | Make the aggregate integration run repeatable, then exercise the exact release candidate on the intended systems. | V1 and release gates |

P1 and P2 are proposed engineering priorities. Release sign-off still follows the [M0 checklist](release/m0-checklist.md). A **reproduction** exercises a stated layer on synthetic data. A **trace** follows production code and contracts. A **decision** needs a product or operational rule before implementation. Each entry identifies its evidence boundary and a test for closing it.

### Reading guide

[Participant and operator risks](#a-risks-to-operators-and-participants) · [Correctness and recovery](#b-correctness-and-recovery) · [Architecture](#architecture-and-maintainability) · [Contracts and clients](#contract-clients-and-documentation) · [Verification](#v1-verification-and-reproducibility) · [Next steps](#recommended-sequence-and-remaining-decisions)

## A. Risks to operators and participants

### A1. Restricted intake can miss operator attention

**P1 · HTTP and PostGIS reproduction · Rescue, Delivery and operations**

[Publication](../backend/internal/modules/cases/application/command/publish.go#L163) classifies `suspected_cruelty` as restricted. The [publication transaction](../backend/internal/modules/cases/infrastructure/postgres/publication.go#L96) queues normal matching. [Current dispatch](../backend/db/migrations/0015_operator_tasks.sql#L54) requires a listed, open case, an active reporter, coverage and no live assignment. [Delivery](../backend/internal/modules/notifications/application/job/outbox.go#L107) acknowledges an inapplicable job as superseded before evaluating candidates. That branch produces neither a no-candidates task nor the corresponding reporter notice. The [reporter projection](../backend/db/queries/case_views.sql#L35) can remain `not_evaluated`. A staff member can still find the case by inspecting the general queue.

On a new PostGIS database with all 23 migrations, one otherwise eligible job appeared once in the view when listed, zero times when restricted or hidden, zero times with a disabled region and once after re-enabling the region while the job was still pending. This isolated the predicate independently of the worker. The listed state here was a synthetic control.

A second probe created three separate cases through the local HTTP API and ran the real delivery code against controlled leases. The test read the reporter response over HTTP and counted database effects.

| Scenario | Reporter state after processing | Stored result |
| --- | --- | --- |
| Listed, no eligible volunteers | Open, `no_candidates` | One no-candidates operator task |
| Restricted at creation | Open, `not_evaluated` | Superseded after one attempt, zero tasks, response observations, inbox notices or pending jobs |
| Listed, region disabled during processing then re-enabled | Open, `not_evaluated` after reactivation | Same terminal outcome with no pending replacement at inspection |

The region switch in the last case used a test fixture update. The normal region command is reviewed separately in B4.
The [specification](specification.md#L437) separates core intake and operator alerting from photo review. It does not require exposure of sensitive cases to general matching.

**Close when** a restricted submission with and without a photo reaches a defined, region-scoped staff workflow once. Repeating submission or processing must leave one signal, preserve private data, and give the reporter an accurate status without promising assistance. Keep the public matching filter. Decide who acknowledges restricted reports and what happens outside operating hours.

### A2. Restricting an ordinary assignment can strand both participants

**P1 · reproduced by the moderation integration suite and pending a policy decision · Rescue and staff UI**

The [visibility test](../backend/internal/integration/case_visibility_test.go#L104) deliberately preserves an accepted assignment when staff restrict visibility. The same ordinary helper then gets `404` for the card and chat. Restoring visibility returns access to the original assignment. The [matching projection](../backend/db/migrations/0023_volunteer_onboarding.sql#L53) requires listed visibility for ordinary access. An approved capability can follow a different branch. The [staff confirmation](../admin/src/moderation/ReportView.tsx#L257) says scoped coordination is retained, with no warning about the ordinary helper. The occupied primary slot prevents a second normal claim.

**Close when** staff can see the effect before confirming. Choose an explicit safe handoff or a monitored hold with a named recovery action. Preserve immediate loss of private access. Exercise ordinary and approved responders separately, restore, repeat, concurrent claim and late transaction rollback. Include the reporter status and chat access in the assertions.

### A3. An observation can acquire a different key while the first write is unresolved

**P1 · Android host reproduction with a scripted transport · Mobile and Cases**

The [follow-up controller](../mobile/composeApp/src/commonMain/kotlin/animalsos/cases/CaseFollowUpController.kt#L143) creates a key on a new submit. A lost response retains the original command. If its retry gets `409 REQUEST_IN_PROGRESS` with a retry delay, the controller drops the retry state because [all 409 responses](../mobile/composeApp/src/commonMain/kotlin/animalsos/cases/CaseFollowUpController.kt#L218) are classified as definitive rejections. Submitting the identical input again generated **A → A → B** in the probe. The [follow-up wiring](../backend/internal/modules/cases/wiring/postgres/module.go#L42) enables lock timeouts. The [server transaction](../backend/internal/modules/cases/infrastructure/postgres/work.go#L43) can return a busy result and [observation replay](../backend/internal/modules/cases/application/command/follow.go#L79) depends on the original key. A second write is possible if the first commits. The probe measured client calls only.

**Close when** a lost reply followed by a busy response, a delay and eventual success uses A throughout. Hold the original write open in a database test and prove one observation, one event and one receipt. Keep terminal rejection, stale scope and a genuinely new edit separate. Apply the same classification to adjacent follow-up commands where appropriate.

### A4. A permanent publication conflict leaves a frozen draft with no effective action

**P1 · Android host reproduction and API trace · Mobile and Cases**

[Publication](../backend/internal/modules/cases/application/command/publish.go#L96) distinguishes an existing client request ID with different content. [Draft recovery](../mobile/composeApp/src/commonMain/kotlin/animalsos/report/DraftController.kt#L547) leaves this conflict in `RetryNeeded`. The [screen](../mobile/composeApp/src/commonMain/kotlin/animalsos/report/DraftScreen.kt#L200) limits editing while the command is frozen. Three scripted `CLIENT_REQUEST_ID_REUSED` responses produced the same command three times. The [existing test](../mobile/composeApp/src/commonTest/kotlin/animalsos/report/DraftPublicationTest.kt#L175) allows later success, which does not resolve a persistent identity mismatch. Frequency in real accounts is unknown.

**Close when** an owner can safely reconcile a confirmed conflict with an existing report or explicitly preserve and archive the conflicting local content. Test cold restart, wrong account, unavailable server and a successful lost-response replay. Never mint a new submission ID automatically after an uncertain result.

### A5. A delayed second factor can outlive the staff form

**P1 · three UI reproductions with a mock HTTP client · Admin**

The [staff write handler](../admin/src/regional/staffCoverage.ts#L85) awaits fresh proof before sending a command. [Close report](../admin/src/moderation/ReportView.tsx#L150) can remove the view meanwhile. For hide case, remove message and suspend account, the test confirmed the action, held the proof response, closed the report and observed zero requests to the action endpoint. Resolving proof then issued one write per independent test. The removed form could no longer show its result. Staff had confirmed the original action. The checks demonstrated a lifecycle and feedback gap and made no changes to a server.

**Close when** closing before dispatch cancels the unsent action or the UI explicitly shows a durable in-flight action through navigation. Once a request has left the client, reconcile its result with the same key. Test a delayed success, failure, session replacement, region change and reopening the report. Server-side scope and MFA checks must remain authoritative.

### A6. A moderator may have an action without enough context to assess the message

**P1 · contract and UI trace · Moderation and staff UI**

The [report detail schema](../contracts/openapi.yaml#L9756) and [report screen](../admin/src/moderation/ReportView.tsx#L155) identify a target and allow an optional explanation. An action can be taken on a message ID. The separate [chat inspection route in the UI](../admin/src/cases/CaseChat.tsx#L33) starts with a case and a reason. The report flow lacks a direct, scoped path to the exact message and context. [Tests](../admin/tests/staff.test.tsx#L537) allow decisions without a reporter explanation. A moderator may have to guess which item to inspect.

**Close when** an authorized reviewer can request only the necessary context for the reported item, record the reason, see an explicit unavailable state after deletion and act on the same target. Verify scope loss between reading and acting. Keep message text out of queue rows, URLs and logs.

### A7. The stalled-case workflow stops short of the specification

**P1 · contract and route trace · Staff, Delivery and operations**

The [staff requirements](specification.md#L937) include reminding and contacting participants alongside reassignment. [OpenAPI](../contracts/openapi.yaml#L835) describes these actions. Both are explicitly [unregistered](backend-operation-map.md#L414). The [operations panel](../admin/src/operations/Operations.tsx#L144) provides task handling and the [case panel](../admin/src/cases/CaseActions.tsx#L10) supports separate decisions. Handling a task does not establish that a participant was reached.

**Close when** either the restricted, auditable contact and reminder flows work end to end or the pilot owner approves a narrower documented procedure with a staffed fallback. Test current scope, duplicate clicks, a participant losing eligibility, no contact channel and a provider outage. Distinguish an attempted reminder from actual contact.

## B. Correctness and recovery

### B1. Review requests add pending work with no delivery consumer

**P2 · database observation and query trace · Cases and Delivery**

[Lifecycle](../backend/internal/modules/cases/infrastructure/postgres/lifecycle.go#L100) records a review request and enqueues `case_cancel_requested` or `case_reopen_requested`. The [insert](../backend/db/queries/case_assignments.sql#L49) leaves them pending. The [inbox worker](../backend/internal/modules/notifications/application/job/outbox.go#L22) intentionally has a smaller set of kinds. Staff can process the [review record](../backend/db/queries/case_lifecycle.sql#L33) independently. [Global lag](../backend/internal/app/workload/postgres/metrics.go#L17) covers every pending kind while the [staff job list](../backend/internal/modules/notifications/infrastructure/postgres/staff/jobs.go#L18) filters kinds. An old review row can keep the global lag high even with healthy delivery.

On the fresh test stack, read-only SQL before worker start and after `TestNotificationWorkerCompose` returned the same totals by kind and status. Two cancel requests and two reopen requests were pending with zero attempts in both samples. The samples compared counts and attempt ranges without identifying rows.

**Close when** each emitted kind has one documented consumer or an explicit terminal representation in the originating transaction. Reconcile historical pending rows by kind and review state, keeping queued reviews visible. Verify an idle worker returns to zero deliverable lag and a real failed delivery still raises an alert. Do not silently drop pending review requests.

### B2. Staff history filters out actual visibility events

**P2 · database observation and contract trace · Cases and staff UI**

The [writer](../backend/internal/modules/cases/infrastructure/postgres/visibility.go#L59) emits `case_moderated` with staff visibility. The [staff history query](../backend/internal/modules/cases/infrastructure/postgres/staff/case_reader.go#L165) and [wire enum](../contracts/openapi.yaml#L6065) use `moderation_changed`. The moderation run produced five `case_moderated` staff events. A separate [projection fixture](../backend/internal/integration/case_views_test.go#L63) inserts the other spelling. The staff timeline can miss moderation transitions even while the audit record exists.

**Close when** real restrict, hide and restore commands appear once in the authorized staff timeline. Map historical event names to a stable response value and exercise pagination across both. Assert absence from unprivileged views. Keep audit history intact.

### B3. Staff and the worker can disagree on when attention is due

**P2 · configuration and SQL trace · Staff and Rescue**

The [queue filter](../backend/internal/modules/cases/infrastructure/postgres/staff/case_reader.go#L30) uses fixed 15 and 60 minute thresholds for open-ended records. The [worker settings](../backend/internal/platform/config/worker.go#L12) are configurable. The [sweep](../backend/db/queries/case_response.sql#L34) uses those values for assigned, active cases with its own eligibility checks. [OpenAPI](../contracts/openapi.yaml#L530) calls the filter configured. At 19 and 71 minutes, an otherwise eligible urgent assignment aged 17 minutes already appears stale to staff while the worker still waits. This is a calculation from the two predicates.

**Close when** the shared timing rule has one source, or the UI and contract name two intentional clocks. Test the same eligible assignment one instant before, at and after each threshold with defaults and custom values. Preserve differences in which cases each list should include.

### B4. A voluntary release and a region outage have different gaps in escalation

**P2 · event trace, region-cycle reproduction and operational decision · Rescue and operations**

- The [event matrix](specification.md#L373) includes the operator when an assignee releases a case. [Requested release](../backend/internal/modules/cases/domain/release.go#L15) emits a reporter notice and the [persistence path](../backend/internal/modules/cases/infrastructure/postgres/release.go#L46) starts matching again. The [audience](../backend/db/migrations/0022_bound_notification_eligibility.sql#L69) is the reporter. This path does not immediately create a staff handoff. A later unsuccessful dispatch can create a different signal. Specify whether the operator needs a notice or actionable work even after fast reassignment. Verify exactly one intended outcome and no duplicate handoff.
- A disabled region makes a dispatch job inapplicable. The region-cycle probe in A1 showed no replacement after reactivation. [Manual requeue](../backend/internal/modules/cases/infrastructure/postgres/outbox_requeue.go#L15) accepts exhausted failures. It cannot revive a superseded job. [Region updates](../backend/internal/modules/staff/application/regions.go#L73) have no general reconciliation step for missed waves. Define a scoped review or a new generation for still-eligible cases after an outage. Test reactivation after the previous wave is already terminal, including a case closed while the region was disabled.

### B5. A database restore needs explicit permission and login checks before cutover

**P2 · disposable PostgreSQL reproduction · Infrastructure**

The [runbook](runbooks/backup-restore.md#L63) correctly requires an isolated, distinct target, a role without login and a permission review. [Migration grants](../infra/scripts/migrate/grants.sql#L1) change database-level privileges for the source name. [Restore](../infra/scripts/restore/restore.sh#L31) uses a newly created database and a single-transaction restore into that target. The [role bootstrap](../infra/scripts/migrate/role.sql#L8) creates a missing role only.

In an isolated cluster with a minimal table set, the actual grants file, a custom dump and the same restore options, the source had an explicit database ACL and the new target had its default ACL. The runtime role had effective CONNECT, TEMPORARY and demo-table INSERT on both. Its login stayed disabled on both. This measures a database policy mismatch. Table grants survived and the probe did not exercise a live cutover.

**Close when** the procedure applies policy to the actual target database name, verifies intended grants for PUBLIC and runtime separately, documents controlled login activation and proves the API and worker can connect with their intended runtime identity. Keep outbound delivery off through reconciliation. Exercise an independent encrypted restore with the deletion journal and private objects before release.

### B6. The public deletion page needs a distinct hosting plan

**P2 · deployment and runbook trace · Infrastructure and privacy owner**

The [private pilot runbook](runbooks/private-pilot.md#L75) requires a tester request for `/account-deletion` to return 404. The [gateway](../infra/Caddyfile#L40) and [web host](../admin/nginx.conf#L37) place the page on the operator side. The [distribution checklist](runbooks/android-pilot.md#L21) requires a public deletion URL and Privacy Notice. The available API flow and the public web entry point are separate deliverables.

**Close when** an approved public origin serves the intended privacy and deletion flow without the operator console, admin API, readiness or mail tools. Test unauthenticated entry, confirmation with a synthetic account, failed delivery, receipt and escalation. Keep the existing private gateway boundary.

### B7. An untouched draft can predate the first observation by days

**P2 · Android host reproduction · Mobile**

[FR-REPORT-05](specification.md#L242) defaults observation to the current time. [Opening the editor](../mobile/composeApp/src/commonMain/kotlin/animalsos/drafts/DraftRepository.kt#L84) stores an empty draft. On reopening after a simulated 48 hours, the first edit advanced activity time and left the original observation time in place. The [time controls](../mobile/composeApp/src/commonMain/kotlin/animalsos/report/DraftScreen.kt#L359) allow manual correction. A new report may still appear older than the person intended.

**Close when** a pristine draft defaults to the first real observation or prompts on return. Preserve explicit earlier times and never change a frozen submission. Cover an untouched draft, an intentionally old observation, a guest transfer and a retry after process death.

### B8. A native picker result can arrive after disposal

**P2 · controller reproduction and device hypothesis · Mobile**

[Backgrounding](../mobile/composeApp/src/commonMain/kotlin/animalsos/media/PhotoController.kt#L226) preserves the choosing state. [Panel disposal](../mobile/composeApp/src/commonMain/kotlin/animalsos/media/PhotoPanel.kt#L62) clears it. The [case screen](../mobile/composeApp/src/commonMain/kotlin/animalsos/cases/CaseBrowserScreen.kt#L337) can remove private content on loss of foreground. In a controller test, choosing → background → clear → late successful selection returned to idle and zeroed the input buffer. That cleanup is desirable after access loss. The probe forced disposal. It does not show how often a native picker triggers it. [Earlier gallery evidence](test-evidence/asos-044-android-pilot-photos.md#L98) includes successful selections.

**Close when** an optimized Android build handles slow selection, cancel, rotation, process recreation and loss of access during selection. Keep the private preview hidden while backgrounded. Recheck account, case and permissions before accepting bytes. If the selection cannot be safely resumed, explain how to pick again.

## Architecture and maintainability

### What the refactor achieved

The [target](specification.md#L130) is a modular monolith with an API and background work over PostgreSQL. [ADR 0014](adr/0014-backend-context-boundaries.md) and the [migration map](backend-context-bridge.md) describe ownership. On the reviewed tree, all five Go entry points are 11 lines each. The 13 immediate directories under [modules](../backend/internal/modules) include assembly packages. None contains another `internal` directory. The repository-level `backend/internal` still enforces the intended Go package visibility.

A static pass over production `.go` files under that directory found 40 distinct directed module pairs by canonical import path. Among imports between different module directories, five file/import pairs target a package outside `contract`. All five are explicit PostgreSQL assembly imports in [Participants](../backend/internal/modules/participants/wiring/postgres/responder_profiles.go) or [Rescue](../backend/internal/modules/rescue/wiring/postgres). There were no such imports of a sibling's domain, application, transport or infrastructure implementation. This count collapses repeated imports and does not measure runtime calls, SQL dependencies or indirect edges.

| Boundary | Positive evidence | Remaining constraint |
| --- | --- | --- |
| Rescue | Case, messaging and media assembly is explicit. The [claim test](../backend/internal/integration/assignment_test.go#L62) exercises 20 contenders, one winner and 19 conflicts. The [database constraint](../backend/db/migrations/0009_case_assignments.sql#L15) backs the active slot. | [Eligibility](../backend/db/migrations/0023_volunteer_onboarding.sql#L40) still reads accounts, profiles, spatial coverage, cases, blocks and private locations together. A shortlist must stay advisory. |
| Participants | Credentials and volunteer profiles have separate contracts. Ordinary access and approved capabilities can be tested independently. | Revocation and release of incompatible assignments must remain atomic. A cached match cannot grant access. |
| Workforce and Erasure | Staff depends directly on nine other module directories. Erasure depends on six. The only reciprocal pair is [staff → deletion](../backend/internal/modules/staff/application/deletion_ports.go) and [deletion → staff](../backend/internal/modules/deletion/infrastructure/postgres/intake.go), both via contracts. | This is coordination across modules with acyclic Go packages. Keep shared rollback evidence when changing either side. |
| Moderation and Delivery | The [operator signal](operator-signal-handoff.md), [delivery marker](moderation-projection-boundary.md) and [media tracking](erasure-track-media-boundary.md) preserve atomic compound statements. | These are deliberate shared SQL operations. Splitting them into independent calls could change conflict, visibility or rollback behavior. |
| Database ownership | All 54 canonical table declarations across 23 migrations have entries in the [ownership inventory](../backend/internal/architecture/testdata/context-ownership.md). The [Rescue exception ledger](../backend/internal/architecture/testdata/rescue-write-exceptions.md) has no active foreign entries. | The [write guard](../backend/internal/architecture/rescue_writer_guard_test.go) checks Go writes to three tables only. Triggers, foreign keys, restoration and the remaining tables need their own evidence. |

**Recommendation.** Keep one database and immediate checks for claims, authorization and revocation. When a table is changed, inventory its readers, writers, triggers and recovery behavior. Add a focused boundary check where there is an actual failure mode. Treat any future service split as a separate consistency decision.

### Two end-to-end paths through Cases

**Write · POST /cases.** The [HTTP editor](../backend/internal/modules/cases/transport/http/create.go#L10) parses a command and request key, sets private no-store headers and leaves publication to [Publish.Execute](../backend/internal/modules/cases/application/command/publish.go#L74). [Application execution](../backend/internal/modules/cases/application/work.go#L18) authenticates inside the unit of work. The [PostgreSQL binding](../backend/internal/modules/cases/infrastructure/postgres/work.go#L40) supplies account and coverage operations on the same transaction. The command checks the HTTP receipt and persistent draft identity, writes the case, location, private details, event and dispatch work on first publication, then saves the receipt and reads the participant projection. The application discards the result on a transaction error. The handler returns 201 only on success. A1 occurs in the later dispatch decision. A4 occurs when the client cannot recover from a valid server rejection.

**Read · GET /cases/{id}.** The [HTTP reader](../backend/internal/modules/cases/transport/http/read.go#L42) validates input. [Case detail](../backend/internal/modules/cases/application/query/detail.go#L38) checks the current grant and selects a reporter, assignee, eligible, former or public projection. The [read adapter](../backend/internal/modules/cases/infrastructure/postgres/views.go#L24) loads public fields separately from participant data. The [presenter](../backend/internal/modules/cases/transport/http/response_wire.go#L197) chooses the corresponding wire shape. This explains why preserving an assignment row in A2 does not by itself preserve permission to read the case.

### Local execution and tooling

[Build targets](../Makefile) separate the fast local checks, integration profiles, load, failures and restore. The [backend](../backend/.dockerignore) and [admin](../admin/.dockerignore) have build-context-specific ignore files. The [Go lint configuration](../backend/.golangci.yaml) and [SQL lint configuration](../backend/.sqlfluff) live with the server. Keep operational checks executable from clean sources. The largest immediate improvement is to make the integrated fixture setup repeatable across the entire verification run described in V1.

### Duplication and size

The inventory covered 1,561 tracked paths before this report. For a reproducible source-size sample, filter Go, Kotlin, Swift, TypeScript and TSX in each product directory, excluding paths containing test, fixture, mock or generated and declaration files. Count physical lines. This name-based filter is approximate. It excludes generated code regardless of runtime importance.

| Area | Sampled files | Lines | Files over 400 lines | Largest sampled file |
| --- | ---: | ---: | ---: | --- |
| Backend | 553 | 31,960 | 0 | [Staff directory](../backend/internal/modules/staff/application/directory.go), 306 |
| Admin | 31 | 4,880 | 0 | [Contacts](../admin/src/contacts/Contacts.tsx), 396 |
| Mobile | 129 | 15,120 | 7 | [Draft screen](../mobile/composeApp/src/commonMain/kotlin/animalsos/report/DraftScreen.kt), 644 |

A sliding comparison within each area used 15 consecutive trimmed, nonblank lines after dropping import, package and comment-prefixed lines. Windows had at least 290 characters. It found two exact cross-file windows in Go and none in the other two samples.

- [Case input](../backend/internal/modules/cases/transport/http/input.go#L208) and [HTTP string handling](../backend/internal/platform/http/strings.go#L85) repeat escape and surrogate checks. Share conformance inputs first. Verify identical malformed-input and error-order behavior before consolidating.
- [Chat paging](../backend/internal/modules/messaging/transport/http/page.go#L22) and [inbox paging](../backend/internal/modules/notifications/transport/http/inbox.go#L97) repeat limit and cursor checks. Preserve each endpoint's allowed keys and cursor binding. The similarity alone does not justify a new shared layer.

The more consequential repetition is behavioral. Retry classification, queue-kind lists and timing thresholds already disagree in A3, B1 and B3. Start with a small table of outcomes per command and shared behavioral tests. In mobile, [case browsing](../mobile/composeApp/src/commonMain/kotlin/animalsos/cases/CaseBrowserController.kt), [case UI](../mobile/composeApp/src/commonMain/kotlin/animalsos/cases/CaseBrowserScreen.kt) and [draft control](../mobile/composeApp/src/commonMain/kotlin/animalsos/report/DraftController.kt) have 632, 593 and 592 lines. Separate draft submission from editing and foreground refresh from navigation as the corresponding behavior is fixed. Avoid a line-count-only rewrite.

## Contract, clients and documentation

### Contract coverage

Comparing normalized method and path pairs in [OpenAPI](../contracts/openapi.yaml) and the [operation map](backend-operation-map.md) gave **119 declared, 113 mapped, six explicitly unregistered**, with no extra mapped routes. The registered inventory has 67 POST, 35 GET, six DELETE and five PATCH entries. [TestAPIRoutes](../backend/internal/app/startup_test.go#L13) guards registration. A separate set of 11 live responses exercises a subset of schemas. These numbers do not estimate behavioral coverage.

| Declared only | Disposition |
| --- | --- |
| POST case remind and contact | A7. Decide and verify the actual operator procedure before the pilot. |
| GET and PATCH admin configuration | Document which changes require configuration and restart. Keep unavailable capabilities out of staff instructions. Decide if live editing belongs in M0. |
| GET support configuration and POST support transactions | Leave disabled. AC-29 through AC-31 cover purchases outside the current pilot. Keep AC-32 independence between assistance and payment. |

### Mobile and field readiness

- **Android.** [The release host](../mobile/androidApp/build.gradle.kts#L26) still uses `dev.animalsos.spike`. Approve the permanent ID before distribution. The [optimization record](plans/completed/148-android-release-optimization.md) reports local unsigned bundle size 31,770,347 → 26,915,578 bytes, DEX 32,617,968 → 4,856,288 bytes and three files → one. R8 reported 90.63% shrinking, 90.01% optimization and 90.67% obfuscation. Matching mapping and an offline API 28 upgrade with synthetic local state establish useful compatibility. Exercise the optimized client against the local API, including session rotation, policy acceptance, typed failures, a saved draft, a photo, pending chat and revocation. A signed field candidate still needs its own pass.
- **iOS.** [Scene setup](../mobile/iosApp/AnimalSOS/SceneDelegate.swift#L30) enables the local backend only for a debug simulator. [The shared entry point](../mobile/composeApp/src/iosMain/kotlin/animalsos/MainViewController.kt#L51) supplies no backend origin otherwise and selects a demo map. [The app graph](../mobile/composeApp/src/commonMain/kotlin/animalsos/AppGraph.kt#L70) then omits authentication. A non-simulator field build needs explicit backend, mapping, policies, storage and device evidence when work resumes. The [Android-first decision](release/pilot-decisions.md) keeps iOS distribution paused.
- **Language and accessibility.** The default and Bulgarian Compose resource sets each contain the same 554 unique names. This check covers key parity only. The [four policy drafts](release/policy-drafts/README.md) are English, Bulgarian, Ukrainian and Russian. A policy translation does not establish a translated app. Recheck TalkBack, VoiceOver, large text, focus after errors and permission denial on the approved devices.
- **Location.** Keep manual confirmation available when GPS, map or geocoding fails. [Server geocoding](plans/completed/146-maptiler-geocoding-adapter.md) is off by default. [Mobile selection](plans/completed/147-mobile-draft-geocoding.md) separates a candidate address from a confirmed point. Field map access, operator approval for proxying and intended use, attribution, disclosures and a separate server credential are distinct checks. No external lookup was used in this audit.

### Reconciliation with the earlier review

The [earlier audit](project-review.md) is a historical record. Its ten items have follow-up evidence in [ASOS-048](test-evidence/asos-048-pilot-readiness.md). Treat them as follows.

| Earlier items | Current interpretation |
| --- | --- |
| 1–3 · reporter corrections, map, photos | Follow-up flows exist for editing location, a field style, failed uploads and replacement. [Live contact](test-evidence/asos-051-live-contact.md) and [photo lifecycle](test-evidence/asos-047-android-photo-lifecycle.md) have separate evidence. Retest provider loss and B8. |
| 4–6 · discovery, handoff, time | [Nearby selection](test-evidence/asos-049-android-nearby.md), candidate selection and local age display address the earlier UI omissions. A2, A7 and B7 exercise adjacent situations that require additional decisions. |
| 7–8 · retention and latency | Bounded retention work and database pool limits have local evidence. [Historic intensive p95](test-evidence/asos-048-pilot-readiness.md#L98) was 520.900 ms read, 627.574 ms create and 704.994 ms claim. Rerun the [acceptance workload](specification.md#L980) on the candidate and budget all pools, storage and alerting. |
| 9–10 · shared sign-in and test boundaries | The isolated sign-in check covers a shared allowance. The larger suite now encounters V1. Preserve the real rate-limit test when isolating fixtures. Narrow command tests remain valuable alongside end-to-end flows. |

### Documentation maintenance

1. [Progress](progress.md#L192) still presents ASOS-077 as next. The [implementation plan](implementation-plan.md#L590) records it complete, with ASOS-078 awaiting a real candidate and ASOS-079 awaiting the field run. Separate completed engineering from remaining acceptance in the current-status section. Keep dated evidence unchanged.
2. Two relative file links have moved. [ADR 0005](adr/0005-backend-module-boundaries.md#L53) should reference the current [geocoding command](../backend/internal/modules/geo/application/command/geocoding.go). [Plan 055](plans/completed/055-backend-module-boundaries.md#L35) refers to a former [journal replay test](../backend/internal/modules/deletion/wiring/postgres/journal_replay_test.go) path. For immutable historical text, a revision-pinned link preserves its original meaning.
3. [The README](../README.md#L85) groups provider integrations together. State which are available locally, disabled pending approval, Android-only or deferred. In particular, keep store support visibly outside M0.
4. [PR #28](https://github.com/DmitryPostolenko/animal-sos/pull/28) was still open at review. Its head `db4d487` and commit `b93727e` share tree `dd11ec9c24d2b66ba62b50446d402bcab4c81cd7`. The latter is already an ancestor of the audited main. Recheck the PR head and close it as redundant if unchanged. No merge or branch cleanup is needed for this audit.

## V1. Verification and reproducibility

**The combined integration target failed.** The first full run that reached the tests passed 20 top-level checks and validated 11 live local OpenAPI responses. Eight subtests in `TestOperatorResponseIntegration` then received HTTP 429 with `RATE_LIMITED` during fixture setup. They expected 200 or 202, so those assertions never reached their intended scenarios. The [runner](../scripts/ci-integration.sh#L36) uses a shared source and a database-backed hourly allowance of 200 for sends and verifications after the default sign-in tests. [Rate accounting](../backend/internal/modules/identity/application/command/limits.go#L39) also has other scopes. The original failing bucket was not sampled. Accumulated login activity is the leading explanation.

The operator suite passed in full on a new stack at the same limits, after recreating case creation and lifecycle fixtures. In that run the maximum one-hour count for any recorded scope just after the worker test was 80. The split run supports isolating operator fixtures. It does not turn the original failing command into a pass.

**Close when** a single fresh invocation of [the integration target](../Makefile#L59) completes with the shared-sign-in boundary, all worker suites and live contracts enabled. Give independent fixture groups isolated stacks, retain the default-limit tests and print safe aggregate counts when setup reaches a limit. Avoid relaxing production thresholds or discarding failed subtests. Provide an opt-in network override for hosts without free automatic Docker subnets.

### Evidence ledger

The audit covered the specification, design decisions, plans, historical tests, Go modules and migrations, shared and native clients, operator UI, gateway, release and recovery scripts. Independent reviews of backend, mobile, administration and operations were cross-checked against source and targeted probes. This was a risk-based review of the repository. It did not exercise every endpoint, build combination or user journey.

All new probes used synthetic data. Server exercises ran in Docker. Temporary sources came from the audited Git tree and excluded local uncommitted changes. Reproduction tests intentionally asserted the observed problematic behavior. A passing probe confirms that observation.

| Check | Result and boundary |
| --- | --- |
| Source and contract inventory | Compared the local revision to GitHub main, normalized method/path pairs, counted module dependencies and table declarations, checked resource keys, relative document links and duplicate windows. |
| Integration infrastructure | Docker had exhausted its automatic address pools. Test-only Compose overlays selected free subnets. An initial archive had restrictive file modes that prevented the web container from reading configuration. A clean archive with normal modes inside a private directory resolved that setup failure. Production, application and stock test sources were unchanged. |
| Core stack | Migration checks, moderation projection, deletion cleanup, sign-in, staff, regional coverage, read-only mode, cases, concurrent assignment, chat, eligibility, contracts, notifications and simulated push reached passing results before the operator-suite failure. |
| Isolated continuation | 31 top-level tests passed, including operators, moderation, the configured notification worker, private media processing, journal replay, media concurrency, deletion and cleanup. Two case suites deliberately overlapped the core run to observe queue effects. Across both runs 49 distinct top-level tests passed at least once with no reported skips. The combined target remains red. |
| Case routing | A fresh Compose project ran one added test with three branches using the regular API, a synthetic mail server, PostGIS and the production delivery method with controlled leases. A1 reports all three outcomes. Separately ran the view predicate over all migrations in a network-isolated database. |
| Mobile | Four targeted Android host tests in a disposable copy using offline dependencies. They reproduced key replacement, frozen conflict, stale initial observation and picker disposal. No new device or emulator session. |
| Admin | Three targeted Vitest cases in a disposable copy with delayed proof responses. Fifteen other tests in that file were filtered out of this run. No staff writes to a real service. |
| Recovery | A minimal PostgreSQL dump and restore verified the ACL finding. The separate journal and media test results refer to synthetic recovery. No hosted backup was used. |
| Reused verification | The reviewed commit `6657ff4` for [PR #172](https://github.com/DmitryPostolenko/animal-sos/pull/172) and `cbf0643` have identical tree `ac0d01e06a61dbec0a46c63d815a64e3aa650da3`. The 28 December local PR log records migration checks, Go lint and tests, contract and SQL binding checks, 44 admin tests, Android runtime locks, host tests and a debug build. Android release and lint results are prior evidence. |

The [local PR suite](../scripts/pr-check-suite.sh#L23) is narrower than the [full verification matrix](specification.md#L988). Its success cannot establish integration, iOS or field acceptance. The [hosted workflow](../.github/workflows/ci.yml#L3) remains manual. This audit did not launch it. No new release build, fresh dependency advisory scan, full load or race rerun, hosted restoration, external provider, live notification, payment, physical device, deployment or store action was performed.

## Recommended sequence and remaining decisions

| Order | Work | Evidence needed to move on |
| --- | --- | --- |
| 1 | Isolate the integration fixtures and keep the new restricted-routing, busy-retry and delayed-proof scenarios as tests. | A reproducible local baseline. Preserve failing behavior in characterization tests until each change has its own acceptance assertion. |
| 2 | Fix the observation retry, permanent conflict recovery and staff command lifecycle. | Lost reply, busy, duplicate, confirmed conflict, scope loss, navigation and restart tests. Verify database write counts and visible outcomes. |
| 3 | Approve the restricted intake, assignment hold or handoff, voluntary release and region recovery rules. Implement the corresponding staff actions and message context. | Reporter, ordinary helper, approved helper and operator views agree through moderation, reassignment, rollback and recovery. No widening of private access. |
| 4 | Align queue consumers, history, timing and draft defaults. Check picker behavior and the full optimized Android flow against local services. | One complete local journey from an interrupted publication to an explicit outcome, including chat, permitted photos, loss of eligibility, alternate assistance and revoked access. |
| 5 | Verify the distinct recovery target, publish approved policy and deletion entry points through the release process, and rehearse the real candidate. | Independent restore, verified journal cutoff and objects, signed artifact tied to tested images and configuration, and physical-device evidence. Separate authorization is required for external operations. |

### What requires the pilot owner

- **Operating model.** Confirm the Bulgarian polygon, hours and time zone, a primary and backup operator, restricted report procedure, specialist verification criteria and human-verified fallback contacts. Decide whether a restricted assignment is held or handed off and how staff contact participants.
- **Privacy and distribution.** Confirm the controller, monitored channels, retention terms, four final policy texts and public URLs. Approve the Android package identity, version and signing process. Avoid sharing credentials in documentation.
- **Environment.** Approve staging HTTPS and staff access, independent recovery storage and escrow, permitted provider resources and test recipients. Authorize a separate field exercise on two phones. Keep optional geocoding off pending approval.

The [M0 matrix](test-evidence/m0-acceptance.md#L80) tracks 33 criteria. All ten gates in the [full M0 checklist](release/m0-checklist.md#L18) still require sign-off. The open plans are [ASOS-029](plans/active/030-mobile-m0-readiness.md) for physical accessibility and permissions, [ASOS-034](plans/active/033-m0-closed-pilot-acceptance.md) for pilot acceptance and [ASOS-078](plans/active/075-release-candidate-rehearsal.md) for the actual candidate. The [local manifest](test-evidence/asos-078-local-candidate.json) explicitly describes a synthetic artifact. [The validator](../scripts/release_candidate.py#L97) does not certify an APK signature. [ASOS-079](implementation-plan.md#L592) is the subsequent physical run. Keep Android pilot progress, full cross-platform M0 acceptance and M1 store support separate.
