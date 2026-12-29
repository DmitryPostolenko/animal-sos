# Animal SOS MVP specification for agent-assisted development

**Version:** 1.0  
**Date:** November 6, 2026  
**Document language:** English, including entity names, API identifiers, and code  
**Working brand:** Animal SOS  
**Working store name:** Animal SOS: Rescue Alerts  
**Status:** MVP specification for planning and implementation. Product readiness and store approval require separate verification.

> Animal SOS helps people report an animal in distress, find a suitable responder, and learn how the case was resolved. The platform provides coordination. Operating its own emergency service, providing veterinary advice, social networking, and earmarked fundraising are outside its scope.

## How to use this document

This specification is for developers and AI agents building a working product beyond demonstration screens. Read it in order before starting the first task, then refer to requirements and acceptance criteria by ID.

- **[C] — confirmed direction:** follows directly from project discussions and the chosen stack.
- **[D] — design default:** proposed by this specification and not previously approved separately. It may be used during development; record material changes in an ADR.
- **[G] — release gate:** requires real data, integration verification, or an owner decision. Fabricated evidence and undisclosed placeholders are prohibited.
- **MUST / MUST NOT** indicate a requirement or prohibition in this version of the specification.
- **SHOULD** indicates a preferred approach. Explain any deviation in an ADR.

Creating paid accounts, publishing the app, changing production, and accepting legal terms on behalf of the owner require separate authorization. Local development may proceed without integration keys through explicitly identified adapters. The corresponding release checks remain blocked until the keys are available.

## Contents

1. [Product, scope, and success criteria](#s01)
2. [Decisions, alternatives, and open questions](#s02)
3. [Roles, access, and privacy](#s03)
4. [User flows and screens](#s04)
5. [Case lifecycle](#s05)
6. [Volunteers, matching, and notifications](#s06)
7. [Maps, coordinates, and geocoding](#s07)
8. [Photos and moderation](#s08)
9. [Authentication, security, and data deletion](#s09)
10. [Platform support and purchases](#s10)
11. [Architecture and repository structure](#s11)
12. [Data model and constraints](#s12)
13. [API contract and concurrent operations](#s13)
14. [Mobile implementation and design system](#s14)
15. [Admin panel](#s15)
16. [Infrastructure, operations, and constraints](#s16)
17. [Testing and acceptance criteria](#s17)
18. [Agent-assisted development stages](#s18)
19. [Release checklist and risks](#s19)
20. [Official sources](#s20)
21. [Initial task for the agent](#s21)

---

<a id="s01"></a>

## 1. Product, scope, and success criteria

### 1.1. Core value [C]

```text
A witness finds an animal in distress
    → creates a case with the location and observed situation
    → eligible responders get a chance to respond
    → one responder takes responsibility for coordination
    → the reporter and responder communicate and share updates
    → a concrete outcome is recorded beyond clicking “Close.”
```

The iOS and Android app serves both reporters and responders. Platform operators need a web admin panel. A volunteer may also be the reporter on a different case.

### 1.2. Product invariants

| ID | Rule |
|---|---|
| INV-01 | SOS, receiving and accepting cases, messaging, and all coordination features are free. |
| INV-02 | Payment never affects visibility, urgency, responder matching, or processing order. |
| INV-03 | The platform does not accept, hold, or distribute funds earmarked for animals, cases, shelters, or volunteers. |
| INV-04 | Voluntary support for operating, developing, and improving the platform is the only form of monetization. |
| INV-05 | “Case created,” “Notification queued,” “Accepted,” and “Responder on the way” are distinct states. |
| INV-06 | The app does not guarantee a response, arrival, medical outcome, or rescue. |
| INV-07 | Photos are optional. The absence of a photo, GPS permission, or a map-derived address MUST NOT by itself prevent case creation. |
| INV-08 | Only the server determines roles, permissions, assignments, and allowed transitions. |
| INV-09 | A case has at most one primary assignee at a time. |
| INV-10 | Sensitive photos and protected exact coordinates are inaccessible through the public API or a public object URL. |
| INV-11 | Completing a case does not automatically mean the animal was rescued. |
| INV-12 | The app has no public feed of animal suffering, likes, hero rankings, or gamification. |

### 1.3. MVP scope

**M0 — required working pilot.** Create and update cases, map and list, authentication, responder verification, matching, push and in-app notifications, concurrency-safe acceptance, text messaging, history and outcome, private photos, reporting and blocking, admin panel, regional contacts, account deletion, monitoring, and backup restoration.

**M1 — commercial release.** M0 plus one-time platform support through store purchases. The payment screen may be disabled in a closed pilot. A public release MUST NOT show a demonstration payment button that gives the appearance of a working purchase.

**M1-G — conditional scope.** Monthly platform support is a desired product feature [C] and can be enabled only after separate verification of the offer, store rules, and subscription lifecycle implementation [G]. Do not silently substitute a web donation or declare the feature approved.

**Out of scope.** Video, continuous GPS tracking, in-app voice calls, built-in navigation, AI diagnosis, automated pain assessment, shelter CRM, adoption, lost pet searches, full team shift management, municipal integrations, public fundraising, ads, paid SOS, and fees for assistance.

Cases involving suspected cruelty or deceased animals may be routed under separate categories [D]. Catalogs of violent videos and evidence archives are out of scope. These cases do not automatically receive the highest priority for live rescue.

### 1.4. Pilot and metrics [D]

Launch in an explicitly defined area with responders and an operator who are actually onboarded. Burgas and its surroundings are a candidate pilot area pending approval. Outside the active zone, the app may show the map and reference contacts. It MUST NOT promise an operating network there. Publication of new cases is disabled outside the zone by default, with the draft saved locally.

Minimum product metrics include the share of successful case submissions, time from starting the form to submitting it, share of cases with no candidates, time to acceptance, share of stalled cases, share with a recorded outcome, and the number of duplicates and substantiated complaints. Count `assistance_provided`, `handed_over`, `not_found`, and `deceased` separately and avoid an aggregate “rescued” metric.

Avoid advance promises about high rescue rates or arrival times. The numerical targets below apply to engineering tests only.

<a id="s02"></a>

## 2. Decisions, alternatives, and open questions

### 2.1. Technology stack

| Component | Decision | Status |
|---|---|---|
| Mobile apps | Kotlin Multiplatform + Compose Multiplatform | [C] |
| HTTP / serialization / concurrency | Ktor Client, kotlinx.serialization, Coroutines / Flow | [D] |
| Local drafts and cache | Room KMP with secure tokens stored separately | [D], verify the version matrix [S3] |
| Map | MapLibre Compose over native SDKs | Discussed baseline with a required spike [S1] |
| Tiles and geocoding | MapTiler Cloud | Discussed baseline [S2] |
| Backend | Go + Gin, REST/JSON, OpenAPI | [C] |
| Data | PostgreSQL + PostGIS, pgx + sqlc | [C] |
| Photos | Cloudflare R2, private buckets | [C] |
| Notifications | Firebase Cloud Messaging, with APNs on iOS | [C] [S4] |
| Background tasks | Go worker + transactional outbox in PostgreSQL | [C] |
| Deployment | Docker Compose on a VPS, separate backups | [C] |
| Admin panel | React + TypeScript + Vite, simple SPA using the same API | [D] |
| Email | EmailSender interface, SMTP, and Mailpit locally. Configure the production provider separately. | [D]/[G] |
| Purchases | StoreKit 2 / Google Play Billing, with RevenueCat optional | [C] |
| Reverse proxy | Caddy with TLS | [D] |

### 2.2. Chosen approach and rejected alternatives

**Modular monolith.** One repository and one database. `api` and `worker` may run as separate processes from the same image. A monolith supports shared transactions and keeps operational dependencies lower than microservices.

**Shared mobile UI.** Use a shared UI across the two platforms and thin adapters for platform SDKs. If MapLibre Compose blocks a release on one platform, consider a native MapLibre wrapper first. Rewriting the entire app requires an ADR.

**Dedicated Go backend.** Supabase was an infrastructure option during earlier evaluation. Adding Supabase Auth, Realtime, or DB alongside the current stack requires an agreed reason.

**External map provider.** Use the provider's tiles so the project can operate without its own tile server. SOS data and access permissions remain in our database. MapTiler does not store cases. Public OSM tile servers MUST NOT serve as a production backend [S5].

**Polling + push for chat.** For MVP, short-interval polling on the active screen is sufficient. Introduce WebSocket/SSE only if measurements establish a need.

**Excluded by default.** Kubernetes, Redis, Kafka, Elasticsearch, and RevenueCat. Agent convenience alone does not justify adding any of them.

### 2.3. Versions and platforms [D]

Do not use `latest` for dependencies or production images. In P0, choose a compatible stable matrix for Kotlin / Compose / Ktor / Room / MapLibre / Xcode / Android Gradle Plugin and record it in `docs/compatibility.md` and the lockfile/version catalog. Beta/RC/alpha versions require a separate ADR and a replacement plan.

The initial support target is Android 9/API 28+ and iOS 16+. The library minimums still require verification. Confirm or revise the target based on the spike before building the full UI system. Check Target SDK and Xcode requirements immediately before publication.

MapLibre Compose explicitly warns about API instability [S1]. Isolate the map behind `AnimalMap` and keep SDK types out of domain models.

### 2.4. Development defaults and release blockers

| Question | Development default | Required before production |
|---|---|---|
| Region | Configurable test region with synthetic data | Pilot area, contacts, and an actual responder network |
| Sign-in | Email + one-time code, with no SMS or social login | Working sending domain and email deliverability |
| Languages | i18n from day one, with `en` as the base and `bg` for the proposed Bulgarian pilot | Approve markets and verify translations. Adding `uk` or `ru` must require no code changes. |
| Specialist verification | Manual, using the minimum information | Identify the reviewer and acceptable criteria |
| Subscription | Extension contract and feature flag OFF | Product offer, store review, and correct cancellation/renewal |
| Prices | Example tiers only in test fixtures | Product IDs and localized prices from the store |
| Privacy | Conservative periods from §9 | Data controller, policy, processor agreements, and legal review |
| Age | The product is outside the children's category and has no features designed to engage children | Accurate age rating questionnaires and rules for minors |
| Brand | Working name and attached visual reference | Rights to the name and icon, and store metadata |

<a id="s03"></a>

## 3. Roles, access, and privacy

### 3.1. Roles

`guest` — signed out and able to view a de-identified summary and create local drafts.  
`user` — signed in and able to publish and manage their own cases.  
`responder` — a user with a basic volunteer profile for ordinary cases or staff-reviewed capabilities for specialized cases.  
`moderator` — an operator assigned to a region with moderation and coordination permissions.  
`admin` — manages staff roles, configuration, and audit.

An organization is an entity with a name and a verified representative. It has no separate app and receives no automatic access to all cases. In the first version, one representative may be assigned on behalf of an organization. Team permissions and shifts are outside MVP.

**Verification alone does not establish that a volunteer is a veterinarian, a specialist in all wildlife, or a round-the-clock responder.** Store verified capability categories separately from identity or organization verification status.

### 3.2. Access matrix [D]

| Action / data | Guest / outsider | Reporter | Eligible responder before acceptance | Current assignee | Regional moderator |
|---|---|---|---|---|---|
| De-identified summary of an active case | Yes | Yes | Yes | Yes | Yes |
| Approximate point | Yes | Yes | Yes | Yes | Yes |
| Exact point and private landmark | No | Yes | No | Yes | Yes, audited |
| Structured observations | Public minimum | Yes | Yes | Yes | Yes |
| Private free text | No | Yes | No | Yes | Yes |
| Processed photo for assessment | No | Own photos | Ordinary or sensitive photos on explicit opening and eligibility check | Yes, within policy | Yes, for assigned duties |
| Extreme or disputed media | No | Own photos after technical processing, except blocked media | No | Only with moderator approval | Yes, with a warning |
| Messaging | No | Yes | No | Yes | For complaints or coordination, audited |
| Reporter's phone number | No | Own number | No | Only with the reporter's explicit consent | Only as needed |
| Accept a case | No | Cases submitted by others | Yes, if eligible | No repeat acceptance | Assign a suitable responder |
| Change working status | No | Only permitted reporter actions | No | Yes | Yes, with a reason |

The server computes `eligible` from the applicable eligibility path in §6.1, an active account, permitted region and assistance type, and absence of a block between the responder and reporter. Access to a pre-acceptance photo is granted only on explicit request for a specific open case. Bulk downloads are prohibited.

Releasing an assignment revokes the former assignee's access to exact data, photos, and chat. Past participation grants no indefinite access. Following updates on a duplicate does not grant chat participant permissions.

### 3.3. Public projection

Public responses contain only the ID, animal type, general situation category, public status, observation and update times, approximate point, and district. Exclude reporter names, free text, photos, exact distances, phone numbers, and exact coordinates.

The initial privacy grid is approximately 500 m [D], configurable per region. Sensitive wildlife cases use a coarser area or omit the public point. Public bounding-box and radius filters, distance sorting, and clustering MUST use the public projection. Otherwise, successive queries could reconstruct the hidden point.

The exact address MUST NOT appear in a public DTO, push payload, analytics, logs, or route URL before authorization. Prefer separate DTOs for public and private case details over a shared model with conditionally hidden fields.

<a id="s04"></a>

## 4. User flows and screens

### 4.1. Main navigation [D]

```text
Nearby       My cases             Notifications        Profile
Map / list   Reported / accepted  Events and updates   Help, settings, platform support
                         [Prominent SOS action]
```

The SOS button is available even when the map fails to load. Do not show a payment offer before submission, in a modal over an active case, or in place of the submission result.

### 4.2. US-01 — Submit an SOS report

1. The user opens the app. A short introduction is optional, and browsing and local drafts are available without registration.
2. The user taps “Report an animal in distress.”
3. In “What happened?”, the user selects the animal type and observed situation. Include an “I don't know” option.
4. In “Where and when?”, the user can adjust their current position or choose a manual point or address, specify the time last seen, and optionally provide a landmark.
5. In “Details,” the user can add a short description, up to three photos, and a sensitivity rating, and choose “I'm still nearby” or “I've left.”
6. Before the first submission, the user completes a short email sign-in and accepts the UGC rules and Terms. The draft is saved throughout the flow.
7. The server or client suggests potential duplicates while allowing a new independent case.
8. Submit the core data and upload photos independently. Confirm submission only after the server responds.
9. Open the actual case details and show “Case created. No one has accepted it yet.”

**FR-REPORT-01:** Require an animal type (including `unknown`), one situation category, a WGS84 point, and an observation time. Description and photos are optional. The user must confirm a GPS-selected point.

**FR-REPORT-02:** Provide a manual point when GPS is unavailable. If the map is unavailable, allow coordinate entry or address search where available. Free text such as “somewhere near the park” alone is insufficient for automatic dispatch. Save the draft and show local contacts. Do not fabricate coordinates.

**FR-REPORT-03:** Ask for observations only, with fields for not moving, unable to stand, near a road, trapped, visibly injured, and unknown. Base urgency (`urgent / standard / unknown`) on explicit observations or the reporter's selection. Unverified AI diagnoses are prohibited. A moderator may adjust urgency with an explanation.

**FR-REPORT-04:** Show this guidance. “Do not put yourself in danger to take a photo. The app does not guarantee an immediate in-person response.” Do not suggest touching, catching, treating, or feeding a wild animal without specialist instructions.

**FR-REPORT-05:** Default the observation time to “now.” An empty draft opened in advance takes the time of its first report input. Preserve an explicit time, a frozen command and any older stored time whose origin is unknown. Reject times more than 5 minutes in the future and clearly label older observations as such.

### 4.3. US-02 — Potential duplicate

Suggested heuristic [D]. Search for open cases of the same animal type within 300 m from the past 24 hours. Merging requires a separate action. Show the user only the public projection they are allowed to see.

The user can choose “This is the same situation” to follow safe updates and
submit a private clarification, or “This is a different case” to continue the
submission. Submitting an observation also follows the case in the same
transaction. A supplementary observation grants no access to the main case's
contacts, chat, or private photos.

A moderator merges duplicates manually. The source case becomes `cancelled/duplicate`, and `duplicate_of_case_id` points to the main case. Keep the source case's history. Do not automatically merge private chats.

### 4.4. US-03 — Follow and update a case you reported

The reporter sees the current status, assignee, latest update time, chat, history, and outcome. They can change “I'm nearby,” add a photo or observation, and report that the animal moved.

Before acceptance, coordinate edits apply directly and are recorded in the history. After acceptance, any edit to the exact point creates a `location_updated` event, increments the version, and notifies the assignee. The reporter updates the point manually, with no GPS tracking.

The reporter cannot overwrite the assignee's recorded outcome with one tap. To dispute it, they can choose “Help is still needed / The outcome is incorrect” and contact a moderator. The reporter may directly close only their own unaccepted case and must provide a reason.

### 4.5. US-04 — Become a responder

After verifying email, choose “I need help for an animal”, “I can help an
animal” or “Both”. A user who offers help enters a service area and availability
to become eligible for ordinary matching immediately. The choice remains
editable from the profile. Choosing help only pauses future matching and
preserves active assignments.

A responder can submit a specialist application from the profile with
district/radius, animal types, requested capabilities, name or organization
name and a contact for verification. A moderator verifies the relevant
capabilities separately from contact details. An ordinary responder keeps their
ordinary service area during review. Do not collect passport photos by default.

Responder profile settings include availability or pause, a fixed service area, categories, access to transportation, and notification preferences. No continuous background location access.

### 4.6. US-05 — Accept and handle a case

The responder opens a notification and sees current details and warnings. Before acceptance, the district, approximate distance, observations, and authorized photos are available. The “Accept case” action explains that the responder takes responsibility for coordination. Departure is a separate action.

After the server confirms the assignment, the responder can see the exact point, private details, and chat. Actions include “I'm on my way,” “I'm on site,” “A specialist is needed,” “I can't continue,” and “Complete with an outcome.” Open directions in an external navigation app.

If someone else has already accepted the case, show the current state and withhold local success feedback. The assignee may request other help through a coordinator. Adding a group of participants is outside MVP.

### 4.7. US-06 — No response

If there are no suitable responders, the case details say so explicitly and offer verified local contacts. If there are candidates and no one accepts, show that the case is waiting and avoid promising arrival.

Configurable initial timers [D]. Remind the operator after 15 minutes for `urgent` cases and after 60 minutes for other cases. The staff stale filter uses the same inclusive windows since the last update for cases without a closure timestamp. The worker additionally requires a current assignment, active reporter, enabled region, eligible case status and visibility, and no existing task for this activity. This SLA applies to the internal signal only. Do not automatically expand dispatch beyond agreed areas or capabilities.

### 4.8. Required states for each networked screen

`loading`, `content`, `empty`, `error with retry`, `offline/cached`, `permission denied`, `unauthorized`, `forbidden / access revoked`. Actions that change state also support `submitting`, `confirmed`, `failed`, and `conflict`.

Do not leave a spinner running indefinitely when an error is known. Retrying MUST NOT create a duplicate case, message, or payment.

<a id="s05"></a>

## 5. Case lifecycle

### 5.1. Main fields

`status`: `open | accepted | in_progress | completed | cancelled`.  
`visibility`: `listed | restricted | hidden`.  
`moderation_state`: `normal | under_review | blocked`.  
`urgency`: `unknown | standard | urgent`.  
`response_state` is derived and indicates whether suitable responders or notification attempts exist. The case still has its own primary status.

The private participant DTO may also contain `coordination_review` for the
reporter. A restricted open case is `restricted_review`. An assigned case
under operator supervision because its responder lost access on restriction
is `assignment_hold`. This indicator takes precedence over matching copy.
The public case and map never include it. Neither indicator promises help.
The reporter may still remove a shared phone number and consent during a
hold. Send this as a separate patch. Restoring access never restores
withdrawn consent.

The mobile client tracks draft, sending, retry and conflict states separately from case and push delivery status. An uncertain publication retains its original payload and keys for explicit retry. A confirmed client request or idempotency key conflict freezes the local copy. The owner can check My cases, then explicitly archive the copy to free the editor. Archiving never sends a report or confirms success. Keep at most one read-only local archive per draft store, subject to the 30-day draft retention limit from archival and removal on sign-out. Require explicit confirmation before deleting that copy. Hide owner data until the account is verified.

For a pending witness observation, a busy response preserves the command and its idempotency key within the current session. Respect the retry delay. A retry requires explicit action by the same owner for the same case. When the receipt window is no longer safe, explain that the outcome is unknown. Acknowledging this stops retries without submitting any new observation.

### 5.2. Allowed transitions

| From | To | Actor | Conditions |
|---|---|---|---|
| — | `open` | Reporter | Required fields successfully saved |
| `open` | `accepted` | Eligible responder / moderator | A single atomic assignment. The responder must differ from the reporter. |
| `accepted` | `in_progress` | Current assignee / moderator | Explicit action only |
| `accepted`, `in_progress` | `open` | Assignee / moderator | Release the assignment with a reason and revoke access to exact data |
| `open` | `completed` | Reporter / moderator | Assistance already provided outside the platform, with an outcome selected |
| `accepted`, `in_progress` | `completed` | Assignee / moderator | Outcome and short note required |
| `open` | `cancelled` | Reporter / moderator | Reason required, such as mistake, duplicate, or other |
| `accepted`, `in_progress` | `cancelled` | Moderator | The reporter can only request cancellation; coordination must not be dropped silently. |
| `completed`, `cancelled` | `open` | Moderator | Confirmed error or resumption, a reason, and a new lifecycle version |

A coordinator decides whether to reopen an old case after a significant period. Create a new case for a separate incident and link it through `related_case_id`. Preserve the existing history.

### 5.3. Outcomes and events

Outcomes for `completed` are `assistance_provided`, `handed_over`, `not_found`, `resolved_without_intervention`, `deceased`, and `other`. Require an explanation for `other`. `handed_over` records the transfer only and does not establish recovery.

Reasons for `cancelled` are `duplicate`, `mistake`, `withdrawn`, `policy_violation`, and `other`.

Events include `created`, `assigned`, `departed`, `arrived`, `animal_located`, `animal_secured`, `location_updated`, `handover_recorded`, `assignment_released`, `completed`, `cancelled`, `reopened`, and `moderation_changed`. When needed, `departed/arrived` transition `accepted` to `in_progress` in one transaction. Repeated `departed` events MUST NOT grow the history without bound.

### 5.4. Stalled cases and terminal states

For an open stalled task a scoped operator may post one private prompt per
current participant. A reminder asks if they are still involved. A contact
request asks if they need help from an operator and requires fresh staff MFA.
These two fixed templates share the same limit. Neither sends a push or
discloses a phone number. Only the addressed reporter or currently eligible
assignee may answer. The two fixed replies are “I am still involved” and
“I need help from an operator”. A reply never changes case status, assignment
or priority. Refresh the case to check for replies. Staff must distinguish
posting from a reply and must review any request for help before closing work.

The task, case version, assignment, role and region have to remain current.
Closing the task ends the exchange. If no eligible channel exists, keep the
work with the duty operator for review or reassignment. Never assume a
participant was reached. See the [procedure](runbooks/provider-failure.md).

Do not auto-close a case with the outcome “rescued.” A prolonged absence of updates creates a task for the duty operator. The operator decides whether to request an update. Cases in terminal states disappear from the public active map and remain accessible to participants within the retention period. Closure ends the active assignment. The former assignee may retain access to a short outcome history for up to 7 days [D], but stop serving photos or exact coordinates to them. Implement this limited read-only access explicitly rather than through an indefinite participant role.

<a id="s06"></a>

## 6. Volunteers, matching, and notifications

### 6.1. Matching [D]

The server selects active users with `availability=available` and a valid
ordinary enrollment or approved capabilities for the case. The exact point
must be within the stored assistance radius and permitted region. The accepting
user cannot be the reporter. A block between the two users excludes the pair.

For the first Android pilot, ordinary enrollment covers listed dog and cat
cases marked `standard` and categorized as `injured` or `ill`. The only
structured observation allowed for this path is `visible_injury`. Other
case classifications require the relevant staff-reviewed capability where a
verified path exists. A suspended responder cannot use either path.

Only responders with verified capabilities in the relevant categories are eligible for dangerous or specialized wildlife cases. If there are none, route the case to the operator and show verified contacts. Keep qualification requirements in force even when there are no candidates.

Availability controls new recommendations and push notifications. An existing assignment stays in effect. Pausing availability leaves messages on active cases visible.

The initial dispatch sends one wave to all eligible responders in the pilot area. Cascading radii and dispatch optimization are outside MVP. Identify a new dispatch wave after a return to `open` by its cycle number, `dispatch_generation`.

Restricted intake creates one regional review task in the publication
transaction. It does not depend on photo readiness or the worker. After hours
the task waits for authorized staff in that region or an administrator. Staff
may acknowledge it with a reason. Acknowledgement does not publish the case,
change eligibility or undo the notice that it was sent for review.

Restricting an ordinary assignment retains the occupied primary slot. The
volunteer loses private case and chat access. Staff can open the case from
the queue and restore normal visibility after review. Restoring private
access through visibility, eligibility or region recovery clears the hold,
as does ending or replacing the assignment. A staff release of a restricted
case creates a fresh regional review in the new generation. A manual
queue acknowledgement cannot clear it. A qualified responder whose access
is still valid needs no hold. Restore reapplies the normal visibility rules,
including protection for a report of suspected cruelty.

A voluntary release creates one operator notice per new dispatch generation
in the release transaction. A fast replacement does not erase the notice.
Staff checks the current case before acknowledging it. Closing, hiding or
moving the case out of the region also retires the notice.

If dispatch is skipped because a region is disabled, the worker records
that cause under its existing lease. Re-enabling the region requeues only
that missed job for a still-current eligible open case with no observation
or delivery for that wave. Matching and recipient permissions are checked
again at delivery. Older ambiguous terminal records require separate review.

### 6.2. Event types

| Event | Recipient | Channels |
|---|---|---|
| Eligible new or reopened case | Eligible responders | In-app notifications + push |
| Responder assigned | Reporter | In-app + push |
| New message | Other current participant | In-app + push without message text |
| Change to location or significant status | Reporter / assignee | In-app + push |
| Assignee releases assignment | Reporter + operator, followed by new matching | Reporter inbox and eligible push, scoped operator queue |
| No candidates or no response | Operator, with informational notice to reporter | In-app and operator channel |
| Verification decision | Responder | In-app + push/email |
| Complaint decision | Person who filed the complaint | In-app |

Push is a supplementary channel. The backend persists the in-app notification regardless of push success. FCM does not confirm that a person read the message. Delays and TTL are part of the delivery model [S4, S6]. A provider response alone is insufficient to tell the reporter that “all volunteers have been notified.”

### 6.3. Delivery and reliability

- Save the case change, its event, and its outbox record in one database transaction.
- The worker claims jobs in a short transaction using `FOR UPDATE SKIP LOCKED` and then makes external calls outside the database lock. Store the lease and its expiration and return expired leases to the queue [S7].
- Use at-least-once processing. The external network has no exactly-once guarantee. Use `(event_id, recipient_id, channel)` as the unique notification key and deduplicate on the device by `notification_id`.
- Before dispatching a new SOS, recheck that the case is still open and unblocked and the candidate remains eligible. Mark stale dispatch jobs as `superseded`.
- Retry with exponential backoff, jitter, an attempt limit, and next_attempt_at. When retries are exhausted, dead-letter the job, notify the operator, and allow manual requeue.
- The initial push TTL for a new case is 15 minutes [D]. Tapping the notification always fetches case details from the server. Choose a separate TTL for messages and assignments. Do not reuse one collapse key for all events.
- Deactivate invalid device tokens and update a device's push registration token when the provider refreshes it. Unbind the token from the account on logout.
- Include `notification_id`, `case_id`, event type, and safe short text in the payload. Exclude photos, exact location, phone number, chat text, and medical details.

<a id="s07"></a>

## 7. Maps, coordinates, and geocoding

### 7.1. Separation of responsibilities

`MapLibre Compose` handles rendering and interaction. `MapTiler` provides styles, tiles, and geocoding. `Go/PostGIS` handles cases, permissions, areas, and matching. The app has no built-in route calculation.

Do not upload SOS markers or their data to MapTiler as a public dataset. Keep exact case locations out of third-party analytics.

### 7.2. Map and list

Required features include centering on the user's location on request, a manual pin, viewport search, clustering, marker selection with a bottom sheet, a list of the same results, filters by animal type, status, and situation, and a freshness indicator.

The list works when the map service fails. A complete offline region is optional. Show the latest available cached data with a clear label. A cached case may already have been assigned.

Limit the area and number of results for public API viewport queries. The MVP allows at most 500 public points or clusters per response [D]. When the limit is exceeded, return `zoom_in_required` so cases are never silently dropped. Client-side clustering is acceptable for a limited pilot. Larger areas require server-side aggregation. Sort and filter public data by bounding box using only the safe projection (§3.3).

### 7.3. Geospatial data

Store the point as `geography(Point,4326)` with a GiST index. Use `ST_DWithin` for radius queries in meters [S8]. JSON uses named `lat`/`lon` fields. PostGIS geometry creation uses `lon, lat` order. Tests must catch swapped coordinates.

Store `location_source` (`gps/manual/address`), `accuracy_m` when available, `observed_at`, and `location_updated_at`. Do not present approximate distance as an exact ETA. Use a district or locality as the public address. Keep any reverse-geocoded street address private.

### 7.4. Geocoding and costs

Call forward and reverse geocoding through a backend adapter to control data and enforce limits. Rate-limit autocomplete, require at least 3 characters, and debounce by 400 ms [D]. Run reverse geocoding after pin confirmation only. If it fails, retain the coordinates and manual landmark.

The app loads tiles directly from the provider. Treat the map key in the mobile binary as public. Use separate dev/staging/prod keys, available provider-side restrictions, usage monitoring, and rotation. Keep server-side MapTiler management credentials out of the app.

Display MapTiler/OSM attribution according to the plan and licenses, and keep it visible when the bottom sheet is open. Do not copy the Google watermark from the AI reference. Bulk downloads and offline region packs are outside MVP. Check the provider agreement for caching and geocoding terms.

As of November 6, 2026, the MapTiler page lists Flex from $30/month. Use it only as a reference. Avoid budget guarantees and hardcoded pricing. For a third-party SDK, request quotas and map opens are distinct [S2]. Configure owner alerts at 50/80/100% of the agreed budget and allow costly auxiliary requests to be disabled while SOS stays available.

<a id="s08"></a>

## 8. Photos and moderation

### 8.1. Media policy [D]

MVP supports photos only, at most 3 per case. Public case details never contain photos. There is no public gallery or action to share graphic photos.

Levels are `unknown`, `non_graphic`, `sensitive`, `extreme`, and `prohibited`. The `suspected_cruelty` flag is separate. Treat `unknown` as potentially unsafe. By default, a placeholder covers every new photo even for an eligible responder until they explicitly open it.

Use the reporter's assessment only as a signal. That assessment alone cannot authorize publication. Even when a photo is needed to assist, extreme content remains subject to store rules. Before launch, verify UGC rules, content boundaries, and that moderation works [S9, S10].

`extreme/unknown with strong risk/suspected_cruelty` may additionally enter a restricted review queue. Creating the core case and alerting the operator proceed independently of manual photo review. An unavailable photo must not prevent a responder from accepting the case based on its text.

### 8.2. Technical limits

Limit source uploads to 10 MiB/file and 30 MiB/case [D]. Accept JPEG/PNG after platform conversion. Convert HEIC on iOS before upload. Validate magic bytes and actual decodable format, enforce a maximum of 40 megapixels, and bound decode time and memory. Reject SVG/GIF/video/HTML.

The processed derivative is up to 2048 px on the longest side with a target size of at most 2 MiB. Strip EXIF, GPS, and other metadata after normalizing orientation. Create a separate small preview derivative. Use an opaque placeholder for prohibited or extreme content, since weak blur can leave details visible.

Run the media decoder in the worker with CPU, RAM, and time limits and an updatable library. The default [D] approach is a libvips-based image processing adapter. Confirm the specific package and build format in a spike. Validate content independently of the file extension or client `safe=true` flag.

### 8.3. Upload pipeline

```text
POST upload session (auth + ownership + quota)
 → short-lived presigned PUT to private quarantine
 → the client uploads the file
 → POST complete (idempotent)
 → the worker reads the exact bytes, validates and normalizes them
 → creates a new immutable final object under a server-generated key
 → deletes the source on TTL expiry
 → media=ready/restricted/rejected
```

A presigned PUT authorizes upload only. Verify the actual content separately [S11]. Reusing a still-valid link to overwrite the upload MUST NOT modify the already validated final object. Never return a quarantine key as a ready photo after processing. The server generates a new object key and excludes the user-supplied filename. Before finalizing, the worker rechecks that the media, case, and account have not been deleted or blocked. Processing that finishes late MUST NOT resurrect a deleted object.

An `upload_session` belongs to a reporter and case. The complete operation cannot attach another user's object. Check limits before issuing the URL and after the actual upload. Remove incomplete uploads automatically. A safe case remains available while its photo is `processing`.

### 8.4. Granting and revoking access

Allowed ordinary or sensitive derivatives may use a presigned GET valid for at most 60 seconds after server-side authorization [D]. Do not log these links or store them in the database as permanent URLs. The client does not cache originals to disk and clears the sensitive cache at logout and on access revocation. Private responses use `Cache-Control: private, no-store`.

An issued link remains valid until TTL expiry, and already delivered bytes cannot be revoked immediately. Serve `extreme` media and staff views through an authorized backend stream with access checks on every request. Keep them off public CDNs. Deletion or hiding stops new access grants. The app cannot guarantee that users are unable to take screenshots.

Use private buckets and domains only. Select the R2 EU jurisdiction explicitly if required by the storage policy. A location hint does not guarantee placement [S12].

### 8.5. Complaints and blocking

Users can report a case, photo, message, or user. Complaint categories include shock content or content unrelated to assistance, violence or threats, disclosure of personal data, spam or fraud, incorrect information, and other. One complaint alone neither establishes a violation nor automatically closes an SOS.

A moderator can hide individual media, restrict a case, remove a violation, warn or block an account, and transfer coordination. Record the grounds, actor, and timestamp for the decision. Provide a way to contest a mistaken decision.

A user block ends direct communication and prevents new assignments between the pair. If they share an active assignment, the block atomically releases the assignment, returns the case to `open`, and notifies the operator. Keep alternative assistance available. Keep a restricted staff history for the operator and stop delivering messages from the blocked participant as new direct messages.

Avoid promises about the legal preservation of evidence of cruelty. The product stores operational material for a limited period. Long-term preservation or transfer to authorities requires a separate lawful procedure outside the automatic public flow.

<a id="s09"></a>

## 9. Authentication, security, and data deletion

### 9.1. Email sign-in [D]

Use a 6-digit one-time code valid for 10 minutes, with at most 5 attempts per challenge and at least 60 seconds between sends. Initial limits are 5 sends/hour per address plus configurable IP/device limits. A new code invalidates the previous one. Keep codes out of production logs. Store an HMAC of the code using a server secret. A plain hash would be easy to brute-force.

The code request returns a neutral response without confirming whether an account exists. Successful verification creates or restores the account, records acceptance of the Terms, and records the version of the Privacy Policy displayed. Ask for separate consent only for actions that require it, such as sharing a phone number. Acknowledging the Privacy Policy does not establish a lawful basis for processing. An authenticated user can accept the current revisions in Profile while keeping their session and draft. The Android pilot build requires matching packaged and server revisions before enabling new policy acceptance or publication. Development email uses Mailpit. There is no universal production code.

The proposed session model uses random opaque access tokens (15 minutes) and rotating refresh tokens (30 days), with at least 256 bits of entropy. Store only hashes in the database. Resolve permissions from the current database state and treat the mobile client as untrusted. Protect refresh rotation against token reuse, and use single-flight refresh on the client. Handle a refresh retry after a network timeout with a separate idempotency key or short replay window so ordinary retries are not misclassified as attacks. Test this contract.

On mobile, store tokens in Keychain or secure storage backed by Android Keystore. Keep them out of Room and plaintext preferences. Logout revokes the current session and device token binding. “Log out everywhere” revokes all sessions. An account block immediately denies protected actions regardless of the access token TTL.

The admin SPA and API use the same origin, HttpOnly + Secure + SameSite cookies, and CSRF protection for state-changing requests. Keep tokens out of localStorage. Staff sign-in requires an additional factor (TOTP or approved OIDC/MFA), manual role assignment, and reauthentication before critical actions. The public API cannot register admins. Bootstrap the first admin with a separate server CLI command and an owner-provided email. Audit the bootstrap and ensure it leaves no lasting MFA bypass.

### 9.2. App and API protection

| Area | Required behavior |
|---|---|
| Object access | Check permissions on every case, media, message, and user resource. IDs are not secrets. |
| Server validation | Validate sizes, enum values, coordinates, observations, permissions, and versions independently of the client. |
| Spam | Rate-limit OTP, publishing, messages, uploads, and media access. Only the operator may grant a controlled bypass. |
| Publishing | Initial limit of 5 new cases/hour per ordinary user. Keep requests for help free. |
| SQL | Use parameterized sqlc queries. Never concatenate user filters. |
| Text | Render plain text safely without HTML/JavaScript. Links do not open automatically. |
| Secrets | Keep env/secret files out of Git, redact logs, and use separate keys per environment. |
| Transport | Use HTTPS and standard TLS checks. Keep certificate validation enabled in production. |
| Platform | Request only necessary permissions. No contacts, address book, or background location access. |
| Logs | Exclude email, phone, chat text, exact points, EXIF, OTP, tokens, and signed URLs. |
| Admin actions | Record actor, scope, reason, timestamp, and object in the audit log. Audit raw content access separately. |

### 9.3. Account deletion

In the app, use Profile → Account → Delete → clear explanation of consequences → fresh authentication → confirmation. A separate web page allows a deletion request without the installed app. Stores require these paths for apps with account creation [S13, S14].

Allow deletion even if the user has an active case or declines to contact support. Immediately revoke sessions, disable new notifications, release the active assignment, and notify the operator. Send any open case filed by the account for review. Remove personal fields and retain only the justified minimum operational record under the approved policy. Remove names and contact details from event JSON and logs.

Purchases and subscriptions are not automatically cancelled with the account. If subscriptions are introduced, show subscription management and explain the consequence before deletion, while allowing deletion to proceed. Separate financial records with mandatory retention from the public profile and describe them in the policy.

### 9.4. Proposed retention periods [D]/[G]

| Data | Implementation default | Condition |
|---|---|---|
| Incomplete quarantine upload | 24 hours | Automatic cleanup |
| Raw source after successful normalization | At most 24 hours | Do not offer it as an evidence archive |
| Photos, messages, and exact location of a closed case | 90 days after closure | Then delete or anonymize. Review before release. |
| Local draft | 30 days of inactivity | Warn the user and allow manual deletion |
| Application logs | 14 days | Exclude case content and PII |
| Audit/security | 180 days | Minimal metadata and legal review |
| Backups | 35 days | Encrypt and reapply the deletion log during restoration |
| Account deletion request | Immediate deactivation, with main cleanup within 30 days | Disclose actual timing and exceptions to the user |
| Mandatory payment records | Per approved legal and tax policy | The agent must use the approved period |

These retention periods are design defaults and require legal review for sufficiency. Before launch, approve the data controller, lawful bases for processing, processors, cross-border transfers, age restrictions, and exceptions for lawful preservation. Do not retain all data indefinitely as a precaution.

<a id="s10"></a>

## 10. Platform support and purchases

### 10.1. Offer [C]

The “Support Animal SOS” screen is in the profile. Display the following copy.

> Animal SOS is free for people who report animals in distress and for responders. Your voluntary support helps us operate the service, build features, fix bugs, and improve coordination tools. Payments support the platform as a whole and are never earmarked for an individual animal, case, shelter, volunteer, or organization. Support does not affect assistance priority.

Support can fund development and operations, including infrastructure. Do not describe the payment as a tax-deductible charitable donation.

### 10.2. One-time platform support

Proposed tiers are 1.99 / 4.99 / 9.99 / 19.99 in the chosen base currency [D]. Use StoreKit/Play Billing for final prices, currency, and formatting. Avoid hardcoded EUR. Start with 3–4 tiers. Allow custom amounts only if the store supports the corresponding product contract.

Use a consumable IAP or consumable one-time Play product for a repeatable one-time purchase. Before release, verify the specific way voluntary support is presented in each target storefront. Apple allows tipping through IAP, while the full offer remains subject to review [S9]. Exclude external Stripe/PayPal checkouts and links that bypass store billing from MVP.

Required states are loading catalog, available, unavailable, purchase in progress, pending, success, cancelled, and failed. Keep pending and cancelled purchases out of the success state. After success, thank the user and keep rescue permissions independent of payment.

### 10.3. Validation and completion

RevenueCat is optional. With no paid permissions to manage, the system can be simpler while still handling the complete transaction lifecycle.

**iOS:** Use StoreKit 2, handle the transaction signature verification result, process unfinished transactions on startup, and call `finish()` after successful handling. Count only verified transactions as confirmed [S15].

**Android:** Handle `PURCHASED` separately from `PENDING`. Consume repeatable consumables, which also acknowledges the purchase. Pending purchases must remain unacknowledged. Resume processing after restart [S16].

**[D] for production:** Prefer lightweight server verification of purchase tokens or signed transactions and an idempotent ledger. No entitlement service or RevenueCat is required. The client sends the identifier or proof, and the server treats `amount`, `success=true`, and screenshots as untrusted. Skipping server verification requires a separate ADR. In that case, record the event as `client_reported`, exclude it from confirmed revenue, and use store reports for financial accounting. A client-only MVP remains possible with that decision.

Never delay transaction completion (StoreKit finish or Play consumption) for optional analytics or email. Deduplicate callbacks so they create a single ledger event. Repeatable one-time support confers no permanent restorable paid entitlement. Do not promise to restore all contributions as if they were a subscription.

### 10.4. Monthly platform support [G]

Keep the `SupportBilling` interface extensible to subscriptions, with the production flag off until the offer is approved. Apple and Google require ongoing or recurring value. A new label or decorative badge alone does not establish compliance [S9, S17].

If enabled, clearly display the billing period, localized price, automatic renewal, and controls for managing or cancelling. Distinguish active, cancelled-but-valid, grace/hold, expired, and refunded/revoked states. Prevent simultaneous subscriptions to multiple tiers of the same support in one store. Implement restoration, server notifications, and reconciliation. A cross-store unified entitlement is unnecessary while there are no paid permissions. Based on available data, warn users who switch platforms about a possible second subscription.

The billing module MUST NOT update `urgency`, `assignment`, access to cases, or dispatch criteria. Cover this prohibition with a dedicated negative test.

<a id="s11"></a>

## 11. Architecture and repository structure

### 11.1. Components

```text
Android / iOS (Compose Multiplatform)       Admin SPA
            │ HTTPS REST/JSON                 │ HTTPS, staff session
            └─────────────────┬────────────────┘
                         Caddy / TLS
                              │
                          Go API / Gin
                              │
                    PostgreSQL + PostGIS
                    data + outbox + jobs
                              │
                           Go worker
                     ┌────────┼───────────┐
                  R2 private  FCM/APNs    Email

Mobile → MapTiler tiles/styles
API → MapTiler geocoding
Mobile → StoreKit / Play Billing → platform checkout
API/worker → store verification APIs (if server validation is selected)
```

### 11.2. Module boundaries

Organize the Go backend as one deployable system with explicit business
contexts: **Rescue** owns SOS lifecycles, assignments and case communication;
**Participants** owns identity and responder enrollment, credentials and
eligibility facts; **Moderation** owns reports, decisions, appeals and sanction
policy. Geo, delivery, privileged workforce and erasure are supporting
capabilities with their own state. Staff UI and routes are entry points, not
owners of the actions they invoke. Public configuration is a read model.
Platform support remains independent of rescue and access.

The [context ADR](adr/0014-backend-context-boundaries.md) records current
capabilities versus target ownership, including data and transaction seams.
The modules are in-process boundaries, not separate deployments. Keep current
entrypoints, public APIs and the shared PostgreSQL/PostGIS transaction. A
context does not change another context's state directly. Do not send push
notifications or execute multistep business logic from an HTTP handler.

Do not use event sourcing: the current tables are the source of state; event history explains changes. Do not build a general-purpose enterprise framework, generic repositories for every table, or a custom queue on top of multiple brokers. Simple interfaces at external system boundaries are acceptable.

All operations in a business transaction use a single `pgx.Tx`; insert the outbox entry through the same transaction-bound sqlc query set. Use explicit constructors for DI [D]; no DI framework is required.

### 11.3. Monorepo structure [D]

```text
animal-sos/
  AGENTS.md
  README.md
  Makefile
  docs/
    spec/animal-sos-mvp.md
    adr/
    compatibility.md
    progress.md
    test-evidence/
    runbooks/
  contracts/
    openapi.yaml
    examples/
  backend/
    cmd/api/
    cmd/worker/
    internal/modules/{rescue,participants,moderation,geo,workforce,delivery,erasure}/ # target; see ADR 0014
    internal/platform/{db,config,http,logging,clock,ids}/
    db/{migrations,queries}/
    internal/generated/sqlc/
    tests/{integration,contract}/
    go.mod
  mobile/
    composeApp/                 # shared UI/domain/data + platform source sets
    iosApp/                     # native host / signing / platform adapters
    gradle/libs.versions.toml
    docs/platform-adapters.md
  admin/
    src/
    package.json
    lockfile
  infra/
    compose.dev.yaml
    compose.prod.yaml
    Caddyfile
    scripts/{backup,restore,migrate}/
  assets/design/
    README.md
  .github/workflows/           # default CI provider; no mandatory migration for an existing project
```

These paths describe the target structure for a new repository; they do not imply that such a repository already exists. If an agent receives an existing project, it must study it first and adapt the structure without disrupting working conventions.

<a id="s12"></a>

## 12. Data model and constraints

### 12.1. Conventions

Use UUIDs for external IDs, `timestamptz` in UTC, and ISO 8601 in the API. The UI localizes timestamps and shows elapsed time. Represent monetary amounts as integers in minor units plus currency, only when the value actually comes from a trusted source. Use either `text + CHECK` or DB enums consistently; introduce new values through compatible migrations.

Do not put any exact address or chat text in a general-purpose `public_metadata` field. Use dedicated columns or tables for private fields. Classify audit and event fields by privacy level; “append-only” does not override subsequent lawful deletion of personal data.

### 12.2. Main entities

| Table / group | Key fields and purpose |
|---|---|
| `users` | id, normalized_email, display_name, locale, status, terms_version, accepted_at, deletion_requested_at |
| `auth_challenges` | challenge_id, email_key, delivery_email with a limited TTL, code_hmac, expires_at, attempts, consumed_at, resend_after |
| `sessions` | user_id, access_hash, refresh_hash/family, expires_at, revoked_at, device_id |
| `staff_roles` | user_id, role, region_id, assigned_by, revoked_at; keep MFA credentials separate |
| `service_regions` | id, name, polygon, enabled, timezone, operator_hours, locale, policy_config |
| `organizations` | id, name, verified_status, public_contact, checked_at |
| `responder_profiles` | user_id, verification_status, availability, area_center, radius_m, capabilities, organization_id |
| `responder_reviews` | applicant, reviewer, outcome, capability_changes, reason, timestamps |
| `cases` | id, author_id, client_request_id, region_id, animal_type, situation, observations, urgency, status, visibility, moderation_state, version, dispatch_generation, observed_at, created_at, updated_at, closed_at, outcome/cancel_reason |
| `case_locations` | case_id, exact_position, public_position, accuracy_m, source, private_landmark, public_area, updated_at |
| `case_private_details` | case_id, description, reporter_is_nearby, optional contact, contact_share_consent |
| `case_assignments` | id, case_id, responder_id, acting_organization_id, started_at, ended_at, end_reason |
| `case_events` | id, case_id, sequence, type, actor_id, visibility_class, safe_payload, private_payload_ref, created_at |
| `case_follows` | case_id, user_id, source; safe updates only |
| `case_observations` | case_id, author_id, structured facts, private_note, observed_at; additional witnesses without expanded permissions |
| `upload_sessions` | user_id, case_id, object_key, expected_type, max_size, state, expires_at |
| `case_media` | case_id, uploader_id, processing_state, sensitivity, moderation_state, raw_key, final_key, preview_key, byte_size, hash, created_at, expires_at |
| `case_messages` | id, case_id, sender_id, client_message_id, plain_text, moderation_state, sent_at; attachments are outside the MVP |
| `device_tokens` | user_id, device_id, platform, provider_token, locale, valid, updated_at |
| `notifications` | event_id, recipient_id, type, safe_payload, created_at, read_at |
| `notification_deliveries` | notification_id, channel, state, attempts, provider_ref, sent_at; delivery does not mean the notification was read |
| `outbox_jobs` | kind, dedup_key, payload_ref, status, available_at, lease_until, attempts, last_error_code |
| `reports` | reporter_id, target_type/id, reason, status, moderator_id, decision, timestamps |
| `user_blocks` | blocker_id, blocked_id, created_at |
| `audit_events` | actor_id, action, target, region_id, reason, request_id, created_at; no raw PII |
| `support_transactions` | user_id nullable, store, product_id, transaction_ref, evidence_status, state, verified_at; verified financial fields only |
| `regional_contacts` | region_id, category/capability, organization/name, phone/URL, hours, verified_at, expires_at |
| `idempotency_records` | principal, scope, key, request_hash, outcome_ref, expires_at |
| `deletion_jobs` | user_id, status, requested_at, completed_at, exception_codes; log used to reapply deletions after a restore |

This is a logical model. Small technical entities may be combined if the constraints are preserved and an ADR explains the change. Do not remove assignment history or replace roles with a single client-side boolean.

### 12.3. Required DB constraints

- UNIQUE `(author_id, client_request_id)` for case creation, with the same lifetime as the case record. A short HTTP idempotency TTL must not let an old mobile draft create a duplicate.
- UNIQUE active assignment on `case_id` WHERE `ended_at IS NULL`.
- UNIQUE `(case_id, sender_id, client_message_id)` for message sending.
- UNIQUE `(event_id, recipient_id)` for in-app notifications and `(notification_id, channel)` for delivery.
- UNIQUE `outbox_jobs.dedup_key` and `(store, transaction_ref)` for purchases.
- CHECK that `status` is consistent with outcome/cancel_reason/closed_at; all status changes go through a use case. Cross-table assignment invariants are enforced by the transaction and verified by integration tests.
- Use foreign keys for references to existing cases, users, and media. Define deletion rules explicitly; do not cascade deletions to the payment ledger arbitrarily.
- GiST indexes on private/public points and regions; B-tree indexes on `(status, updated_at, id)`, author_id, active responder assignments, due jobs, and message ordering.
- Message pagination index and order: `(case_id, sent_at, id)`. Equal timestamps must not cause messages to be skipped.

Minimal constraint example:

```sql
CREATE UNIQUE INDEX uq_one_active_case_assignment
ON case_assignments (case_id)
WHERE ended_at IS NULL;
```

### 12.4. Shared vocabulary and limits [D]

OpenAPI is the single source for enums and schemas; Kotlin, TypeScript, and Go must match it. Do not use translated UI strings as machine values.

| Field | Values / limits |
|---|---|
| `animal_type` | `dog`, `cat`, `bird`, `wild_mammal`, `reptile`, `other`, `unknown` |
| `situation` | `injured`, `road_accident`, `ill`, `trapped`, `in_immediate_danger`, `suspected_cruelty`, `deceased`, `other`, `unknown` |
| `observations` | A subset of `not_moving`, `cannot_stand`, `near_traffic`, `trapped`, `visible_injury`, `unknown`; no observations are also allowed |
| `verification_status` | `not_applied`, `pending_review`, `approved`, `rejected`, `suspended` |
| `availability` | `available`, `paused` |
| Media `processing_state` | `uploading`, `queued`, `processing`, `ready`, `failed`, `deleted` |
| Media `moderation_state` | `pending`, `allowed_restricted`, `blocked`; absence of a decision does not permit public publication |
| `description` | 0–2000 Unicode code points, plain text |
| `private_landmark` | 0–300 code points |
| `case_message` | 1–2000 code points, no attachments |
| `outcome_note` | 1–1000 code points for completion |
| `display_name` | 1–80 code points after trimming, no control characters |
| Responder `radius_m` | 1000–50000 m within the permitted region; regional limits take precedence |

Route `other/unknown` in a situation involving wildlife risk to a coordinator or relevant specialists; do not send it to everyone automatically. Add animal types and capabilities as compatible extensions. Clients must display a safe fallback for unknown enum values; servers must reject unknown enum values in requests. Do not treat `unknown` or an empty array as a medical diagnosis.

<a id="s13"></a>

## 13. API contract and concurrent operations

### 13.1. Conventions

Use the `/api/v1` prefix and JSON. OpenAPI is the contract, not a list of routes generated after the fact. Document requests and responses, authentication, field visibility, limits, errors, examples, idempotency, and pagination. Do not expose database structs directly.

For private resources the caller cannot access, `404` is acceptable to avoid disclosing their existence. Use `409` for a state conflict on a known case. Requests that change a case use `If-Match`/expected_version; a missing required version returns `428`, and a stale one returns `409 VERSION_CONFLICT` [D].

```json
{
  "error": {
    "code": "CASE_ALREADY_ASSIGNED",
    "message_key": "errors.case_already_assigned",
    "request_id": "opaque-request-id",
    "field_errors": [],
    "retry_after_seconds": null
  }
}
```

Common codes: `VALIDATION_FAILED`, `AUTH_REQUIRED`, `ACCESS_DENIED`, `OUTSIDE_SERVICE_AREA`, `CASE_ALREADY_ASSIGNED`, `VERSION_CONFLICT`, `TRANSITION_NOT_ALLOWED`, `RATE_LIMITED`, `MEDIA_NOT_READY`, `PROVIDER_UNAVAILABLE`. The server does not return SQL or stack traces. Localize by message_key; the server message is not the sole UI contract.

Use cursor pagination, with a default of 30 and a maximum of 100 [D]. Cursors must be opaque and verifiable, bound to the filters, and free of sensitive fields. Geospatial search has its own limits in §7.

### 13.2. Main endpoints

| Method / path | Purpose and constraints |
|---|---|
| `GET /config` | Public feature flags, enabled regions, and public limits; no secrets |
| `GET /regions` | Service area and service status |
| `GET /regional-contacts` | Verified contacts by region/category, hours, and verification freshness |
| `POST /auth/email/challenge` | Start email sign-in; same external response for an existing or new address |
| `POST /auth/email/verify` | Verify the code and issue a session |
| `POST /auth/refresh`, `/auth/logout` | Rotation / revocation |
| `GET /me`, `PATCH /me` | Profile; cannot set roles or verification status |
| `POST /me/deletion-request` | Deletion with reauthentication |
| `POST /devices`, `DELETE /devices/{id}` | Link the current device |
| `GET /cases` | Public projection, bbox/filter/cursor; an extra query parameter cannot expose private fields |
| `GET /me/cases` | Cases I created and cases I claimed; scope is explicit |
| `POST /cases` | Create with `client_request_id` and Idempotency-Key |
| `GET /cases/{id}` | Case details subject to permissions; public/private projection is documented |
| `GET /cases/possible-duplicates` | Safe candidates, without the private address |
| `PATCH /cases/{id}` | Fields the author is allowed to edit, with an expected version |
| `POST /cases/{id}/claim` | Atomic assignment; does not accept an arbitrary responder_id |
| `POST /cases/{id}/release` | End the current assignment with a reason |
| `POST /cases/{id}/progress` | Permitted event or transition |
| `POST /cases/{id}/complete` | Outcome and note are required |
| `POST /cases/{id}/cancel` | Permitted roles and reasons only |
| `POST /cases/{id}/reopen-request` | Request a review of the outcome; no automatic reopening |
| `GET /cases/{id}/events` | History with field filtering |
| `POST /cases/{id}/follow`, `DELETE .../follow` | Safe updates only |
| `POST /cases/{id}/observations` | Additional witness information without expanding permissions |
| `POST /cases/{id}/uploads` | Create an upload session; enforce ownership and quota |
| `POST /uploads/{id}/complete` | Record upload completion idempotently |
| `POST /media/{id}/access` | Check permissions and issue short-lived access or a stream descriptor |
| `DELETE /media/{id}` | Revoke or delete according to permissions and policy |
| `GET/POST /cases/{id}/messages` | Participants only; polling with after_cursor |
| `POST /responders/application` | Apply for verification |
| `GET/PATCH /me/responder-profile` | Area and availability; no self-verification |
| `GET /responder/cases` | Eligible and active cases; pre-acceptance projection |
| `GET /notifications`, `POST /notifications/{id}/read` | In-app inbox. Use `X-Animal-SOS-Outreach: true` to include private operator prompts. |
| `POST /notifications/{id}/reply` | One private template reply while the participant and task are current |
| `POST /reports` | Report an object or user |
| `POST /blocks`, `DELETE /blocks/{user_id}` | Blocking between two users and related coordination |
| `GET /support/config`, `POST /support/transactions` | Catalog of allowed IDs; verification and recording of store evidence |
| `POST /geo/search`, `/geo/reverse` | Limited server-side geocoding adapter |
| `/admin/*` | Verification, reports, assignments, settings, and audit; staff only |
| `/webhooks/store/*` | Only if the integration is selected; verify authenticity and guard against replay |

Detail the admin routes and the schema for each DTO in the first implementation plan. The table defines the minimum behavior, not a requirement to build generic CRUD.

### 13.3. Case creation example

```json
{
  "ugc_rules_version": "demo-ugc-v1",
  "client_request_id": "7c4d9cc5-cc14-47c2-8b3a-cd309b249180",
  "animal_type": "dog",
  "situation": "injured",
  "observations": ["cannot_stand"],
  "urgency": "urgent",
  "observed_at": "2026-11-06T08:30:00Z",
  "location": {
    "lat": 42.66,
    "lon": 27.52,
    "source": "manual",
    "accuracy_m": null
  },
  "private_landmark": "At the park entrance",
  "description": "It's sitting still; I'm still nearby.",
  "reporter_is_nearby": true
}
```

The coordinates above are illustrative; this is not a real SOS. Include the current UGC rules version from config after acceptance. Do not send media IDs on initial publication: upload sessions are created after receiving the case ID. The `201` response contains the real case ID, version, status, permitted fields, and processing state; do not return synthetic success.

### 13.4. Claiming a case: required transactional algorithm

1. Check the current session, responder eligibility under §6.1, area, capabilities, and blocks; the client cannot select another user's `responder_id`.
2. Start a transaction. Lock or conditionally update `cases` while checking `status=open`, moderation, and version. If the profile can change concurrently, recheck critical permissions in the transaction or lock the relevant records consistently.
3. Insert the active assignment. The partial unique index is the final safeguard against races.
4. Update the status and version, add the `assigned` event, and insert a notification outbox entry.
5. Commit; return success and the private DTO only afterward.
6. Any error rolls back the entire operation. The losing concurrent request receives `409 CASE_ALREADY_ASSIGNED` without exposing the winner's private data.

On release, end the assignment, return the case to `open`, increment version and dispatch_generation, and add the event and outbox entry in one transaction. Do not delete assignment history.

### 13.5. Idempotency

Scope Idempotency-Key by user and endpoint or use case, and store the request hash. The same key with a different body returns `409 IDEMPOTENCY_KEY_REUSED`. Repeating the same key and request body returns the original result without another side effect.

Responses with private fields cannot simply be replayed after permissions are revoked. Before replaying, recheck current access and build the permitted projection. `client_request_id` and `client_message_id` are additional long-lived constraints; they do not replace HTTP idempotency.

Transient errors may be retried with backoff. Do not retry `claim/complete/payment` indefinitely in the background. After a timeout, check the server result first; the mobile UI must not report two contradictory successes.

<a id="s14"></a>

## 14. Mobile implementation and design system

### 14.1. Client logic structure

Shared domain and use cases → repositories → Ktor/Room/platform adapters. A screen receives immutable UI state and sends actions. Do not call the network or SDKs directly from a composable. Use lifecycle-aware coroutines, cancel requests when leaving a screen, and handle authentication refresh in one place.

Platform boundaries: `LocationProvider`, `PhotoPicker/Camera`, `SecureSessionStore`, `PushRegistration`, `ExternalNavigation`, `SupportBilling`, `AnimalMap`. KMP still requires native adapters for StoreKit, APNs, and permissions.

### 14.2. Offline behavior and caching

Use Room for drafts, a safe cache of the list and case details, the inbox, and message drafts. Do not store received private media or the exact coordinates of other people's cases on disk by default. If caching is needed, first write an ADR covering encryption and TTL. Store a user's own draft in app-private storage, exclude it from cloud backups, and delete it on sign-out or when the user explicitly chooses to delete it.

Draft submission states: `draft → submitting → published` or `retry_needed`. If the response is lost, retry with the same client_request_id. Show “Not sent” until confirmation. A draft the user has already confirmed may be resubmitted when the network returns only while the app is active. If the observation is stale or the point or account has changed, ask for confirmation.

Claiming, completing, granting access to private media, and paying require online confirmation. A message draft may be saved, but automatic delivery after the assignment is lost is prohibited.

Foreground polling [D]: messages in an active case every 5 seconds; case details every 15 seconds; list every 30 seconds or on pull-to-refresh. Back off on errors, stop in the background, and refresh on push or when the app returns to the foreground. Make these values configurable and test the load.

### 14.3. Visual reference

The visual direction comes from the file supplied by the user, `Generated Image June 19, 2026 - 12_07PM.jpg`: a light civic-tech style, teal and coral, rounded cards, map pins, and a large SOS button. This is a concept, not an exact functional wireframe. Do not reproduce typos, random numbers, incorrect fields, or the Google watermark.

The ZIP bundle for this document includes the reference as `assets/design/reference.jpg`. When sharing only the Markdown, the image can be added separately at the same path. If the agent did not receive the file, it cannot claim a pixel-perfect match. The core tokens below allow work to begin without the image; the final icon requires separate approval.

```text
primary       #1D5D6F    (corrected valid hex instead of the invalid #1DSD6F)
accent        #F76B5A
background    #F8F9F3
text          #37474F
surface       #FFFFFF
spacing       4 / 8 / 12 / 16 / 24 / 32
card radius   16
button radius 12–24, consistent across components
```

Check contrast on the actual color combinations; do not assume small white text on coral is accessible. Distinguish status by text or icon as well as color. The target minimum tap area is 48 logical units. Support Dynamic Type/font scaling, VoiceOver/TalkBack labels, and keyboard focus in the admin panel. These are accessibility targets; verify them on real devices.

Use system typography or licensed Inter. Do not download font assets of unknown origin. Use resource keys for text, not strings in composables. One working light theme is required; dark mode is outside the baseline scope unless approved separately.

### 14.4. Screens required for acceptance

Brief onboarding; map/list; three-step SOS form; submission confirmation/error; case details; history; private messaging; my cases; inbox; profile; sign-in/code; volunteer application; responder settings; eligible/claimed cases; sensitive media viewer; report/block; local contacts; platform support; account deletion; privacy/terms/support.

Every screen must work with server data, and tests must reproduce loading, empty, error, and offline states. Demo data is allowed only in previews or a dev build that is visually distinct from production.

<a id="s15"></a>

## 15. Admin panel

A tool for daily operations, not a marketing dashboard. Staff-only access with MFA and server-side region checks.

| Section | Actual MVP operations |
|---|---|
| Case queue | Filter by open/unassigned/stale/urgent; view case details with history; assign an eligible responder |
| Responder verification | Review applications, set approved/rejected/suspended, record reasons and verified capabilities |
| Moderation | Complaints, restricted photos, hide/remove/restrict, blocking, and reply to the person who filed the complaint |
| Duplicates | Compare safe and accessible data; merge while preserving references and history |
| Stalled cases | Remind, contact a participant, and manually reassign; no “close all as rescued” action |
| Users | Account status, blocks, and access only to necessary contact information |
| Contacts | CRUD for regional contacts, hours, type of assistance, and actual verification date |
| Operations | Failed jobs, oldest job, undelivered notifications, and deletion queue |
| Audit | Who changed status, role, access, or assignments, and why |
| Configuration | Region, operating hours, limits, and feature flags; advanced changes are admin-only |

For a message complaint, a reviewer may request the reported text and its timestamp with an explicit operational reason during active review or a pending appeal. Resolve the target from the complaint and require current regional access. Record the private read before disclosure. Keep text out of lists, URLs, logs and audit data. A deleted or inaccessible target is unavailable. Recheck permissions before any separate moderation action.

Closing or replacing a moderation form during step-up cancels the unsent action. After dispatch, show the outcome or an explicit recovery action in the same staff session. Reuse the original command and key for an ambiguous result.

Moderators cannot grant themselves the admin role or view every region. Viewing original photos requires a separate action with a warning; do not automatically load a grid of originals. Deleting a user or case requires confirmation and a reason; it must not be an action someone can trigger accidentally from a row.

Mark contacts whose verification has expired as “Current details not verified.” Do not invent an animal emergency number. Show the operator's actual schedule; the interface must not promise 24/7 coverage without a team that provides it.

<a id="s16"></a>

## 16. Infrastructure, operations, and constraints

### 16.1. Environments and deployment [D]

Use `dev`, `staging`, and `prod` with separate databases, keys, R2 prefixes/buckets, Firebase projects/configuration, and store environments. Locally, use Docker Compose, PostgreSQL/PostGIS, SMTP via Mailpit, and compatible private object storage or a fake adapter. Name fake integrations explicitly; production configuration must not enable them by default.

Production Compose services: `proxy`, `api`, `worker`, `postgres`; add monitoring containers only as needed. Do not expose the database to the public internet. Run containers as non-root where possible and use resource limits, restart policies, health/readiness checks, and minimal volumes. Run migrations as a separate controlled step so API replicas do not race to migrate at startup.

One VPS is a single point of failure; do not describe this setup as highly available. Separate backup storage must not depend on the same disk or access account without an independent copy of the keys.

### 16.2. Configuration

Minimum configuration: DB connection, session/OTP secrets, SMTP configuration, R2 endpoint/bucket/credentials, MapTiler client/server keys, FCM credentials, store credentials (if verification is enabled), base URLs, allowed origins, regions, quotas, feature flags, and operator contact. `.env.example` contains only placeholders and explanations, never working secrets.

Flags: `reports_enabled`, `media_upload_enabled`, `support_one_time_enabled`, `support_monthly_enabled`, `geocoding_enabled`. Disabling a service or purchases does not delete data and must not be presented as a successful action. Emergency read-only mode shows a clear message and contact information.

### 16.3. Observability

Use Go `slog` with JSON, request_id, and safe technical IDs. Metrics: HTTP latency/error rate; DB pool; outbox lag; retries/dead letters; push attempts; media failures; auth/rate-limit anomalies; time cases remain unassigned; backup age; disk space; external costs.

Use the selected error tracking provider with required redaction. Verify the specific SDK's KMP and platform coverage. Disable session replay and screen recordings that capture personal data. Collect product metrics using only minimal event IDs and types, without text or exact coordinates.

Required runbooks: API outage; DB outage; push failures; leaked key; map quota exceeded; media abuse; backup restore; user deletion; sensitive content report; release rollback.

### 16.4. Backups and recovery

Pilot targets [D]: RPO no more than 24 hours; RTO no more than 4 hours. Take a daily encrypted DB backup, retain it for 35 days, and use independent storage. Verify restoration in an isolated environment before the pilot and at least once a month thereafter. Account for R2 objects separately: document their backup strategy and deletion policy. A database backup alone cannot restore deleted photos.

Apply the deletion and revocation log immediately after a restore so deleted accounts and contacts do not become accessible again. Keep outbound push and email disabled during recovery until verification is complete; otherwise an old outbox will resend real messages.

### 16.5. Performance: acceptance profile [D]

Load test dataset: 10,000 cases, 1,000 open cases, 500 responder profiles, 50 concurrent active clients, and a peak of 10 write requests/sec. This is the benchmark chosen for the pilot; it is not an audience forecast.

Targets when external dependencies are healthy: read API p95 < 700 ms, core create/claim < 1 second, internal notification/outbox lag p95 < 10 seconds. Media uploads and external push delivery are excluded from these times. Report CPU, RAM, network, and measured results. Measure initial VPS resource use; do not assume the lowest tier is guaranteed to handle the load.

Do not sacrifice assignment correctness or privacy for speed. Do not serve stale private DTOs from a shared cache to reduce latency.

### 16.6. CI/CD

Each PR: lint/format checks, unit tests, OpenAPI validation, sqlc generation drift check, DB migration test, Go integration tests with real PostGIS, dependency and secret scanning, mobile common tests, Android build, and admin typecheck/build/tests. iOS builds and tests require a macOS runner. A missing runner means the checks were not run; it does not count as a pass.

Deploy to staging after checks pass. Production deployment requires manual approval. Pin image tags/digests, back up before risky migrations, and use expand/contract for incompatible DB changes. Rolling back the application must not require a destructive rollback of user data.

<a id="s17"></a>

## 17. Testing and acceptance criteria

### 17.1. Verification levels

**Unit:** status transitions, eligibility, access policy, OTP limits, parsing/validation, UI state reducers, purchase state handling.

**Integration:** real PostgreSQL/PostGIS, concurrent operations, constraints, idempotency, outbox leases/retries, media processing, API authentication and field filtering. A mock database does not replace verification of SQL and transactions.

**Contract:** OpenAPI ↔ handlers ↔ mobile/admin clients; required fields, error codes, fallback for unknown enum values, privacy projections.

**Device / store sandbox:** real Android and iOS devices, permissions, camera/photo picker, native map, push in different states, and purchases in pending, cancelled, or restarted flows. An emulator-only result does not verify every platform integration.

**Operational:** backup restore, key rotation, external provider outages, stale worker recovery, cost controls, and admin workflows.

### 17.2. End-to-end acceptance matrix

| ID | Given / When | Then |
|---|---|---|
| AC-01 | A guest starts an SOS and signs in | All draft fields are preserved; publication follows acceptance of the rules |
| AC-02 | GPS access is denied | Manual point placement works; location access is not required |
| AC-03 | The map service is unavailable | The list and contacts remain available; coordinates and the draft are preserved |
| AC-04 | There is no photo | A valid SOS is published and enters responder matching |
| AC-05 | The server saved the case, the response was lost, and the client retried | Exactly one case with the original ID; dispatch is not duplicated |
| AC-06 | The same Idempotency-Key is sent with a different body | Conflict; no second side effect |
| AC-07 | 20 eligible responders claim the same case simultaneously | One active assignment record, one success, and conflicts for all others |
| AC-08 | A responder is ineligible or blocked, or attempts to take a specialized case without the relevant approval | The server rejects the claim even with a modified client |
| AC-09 | A responder tries to claim their own case | Rejected, with no assignments or notifications |
| AC-10 | The assignee releases the case | The case returns to open with a new dispatch generation; prior private permissions are revoked |
| AC-11 | Completion without an outcome | Validation error; status is unchanged |
| AC-12 | Delivery to a clinic is recorded | The UI shows handover and does not automatically say “Recovered” |
| AC-13 | There are no eligible responders | A clear no-candidates state and verified regional contacts |
| AC-14 | No one claims an urgent case within the configured window | Escalation to staff; no automatic promise that anyone will respond in person |
| AC-15 | The worker is killed after acquiring a lease or after making an external call | The job recovers; internal notifications are not duplicated; external at-least-once semantics are documented |
| AC-16 | A push arrives after the case is claimed or closed | Opening it shows the current state; the claim button is unavailable |
| AC-17 | Push is denied or the token is invalid | The in-app inbox works; the failure is not presented as successful delivery |
| AC-18 | A photo fails to upload or cannot be decoded | The core case remains intact; media is marked failed/rejected; retry works correctly |
| AC-19 | An upload is reused or replaced after complete | The verified final object does not change; files owned by someone else cannot be attached |
| AC-20 | A file contains EXIF GPS data or has incorrect orientation | The derivative has no EXIF/GPS data and is oriented correctly |
| AC-21 | A guest or unrelated user changes the media ID or case ID | They do not obtain private text, the exact location point, chat, a URL, or someone else's photo |
| AC-22 | A series of public bbox/radius queries is made | Results depend only on the public point; the exact location cannot be inferred from distance thresholds |
| AC-23 | A user blocks the current responder | Direct communication ends, the assignment is released, the coordinator is notified, and the case remains in the system |
| AC-24 | The author adds an observation to a duplicate | They follow the case but gain no access to other people's contacts, chat, or private data |
| AC-25 | Message sending is retried after a timeout | One message, a stable ID, and correct ordering |
| AC-26 | Role or verification status is tampered with in a client PATCH | The field is rejected or ignored per contract; permissions are unchanged |
| AC-27 | An account with an active case is deleted | Sessions are revoked; coordination is handed over; a cleanup job is created; deletion is allowed |
| AC-28 | An old backup is restored | The deletion log is applied; outbound messages remain disabled until verification |
| AC-29 | Purchase cancelled / pending / timeout | No false success, change to rescue permissions, or repeated automatic charge |
| AC-30 | The purchase is confirmed and the app is restarted | Unfinished processing resumes; finish/consume runs correctly; the ledger has no duplicates |
| AC-31 | Client success=true is forged | It does not count as verified revenue; assistance permissions remain unchanged |
| AC-32 | Monthly flag OFF / products unavailable | No checkout is shown as available; SOS remains fully available |
| AC-33 | Font size is increased or a screen reader is used | Buttons and statuses are accessible; main actions are not clipped |
| AC-34 | A moderator from another region tries to view private media | Access is denied and safely audited |
| AC-35 | External credentials are unavailable | The dev adapter is clearly identified; the production release gate does not count as passed |
| AC-36 | A progress action is retried or an update uses a stale version | No silent overwrites; stable retry behavior or VERSION_CONFLICT |

### 17.3. Task Definition of Done

The requirement works end to end, beyond the UI. Negative tests, migrations, and an up-to-date contract are in place; errors and empty states work; the diff contains no secrets or PII; any affected runbook is updated. Verification commands were actually run and the results are attached. Explicitly identify any check that failed or could not run.

“It compiled,” “the mocks passed,” “the prompt looks right,” and “the agent is confident” do not establish production readiness.

<a id="s18"></a>

## 18. Agent-assisted development stages

### 18.1. Agent working rules

1. First study the repository, this specification, the existing `AGENTS.md`, ADRs, and current progress. Do not repeat completed work or reinitialize a working project.
2. Create small vertical tasks with an ID, dependencies, file paths, requirements/acceptance criteria, a way to verify them, and an explicit result. “Build the whole application” is not one task.
3. Agree on contract or schema changes in an ADR or implementation plan before parallel work. The backend and clients must not invent different statuses.
4. Write tests for critical behavior before or alongside the implementation. Record that the test actually catches the missing behavior. Do not fit tests to an incorrect implementation.
5. Do not add new commercial services, microservices, social features, or fundraisers. Do not switch the stack to Flutter, React Native, or a Firebase backend without permission.
6. Do not invent credentials, product IDs, real organizations, phone numbers, names of verified responders, or approved legal text. Mark test data `DEMO`.
7. A stub is acceptable only behind an explicit dev/test adapter. Production is not ready until the corresponding real integration has been verified.
8. When blocked, continue independent tasks. Record the missing decision, its effect, and exactly what input is needed. Do not fill the gap with an unsafe guess.
9. Do not publish the app or website, make real payments, send real notifications, delete data, or create paid resources without separate authorization.
10. Close each task with an evidence report: changes, commands and results, limitations, and the next step. Do not present an unverified iOS build as working.

### 18.2. Stages and gates

| Stage | Result | Main dependencies / gate |
|---|---|---|
| **P0 — Integration spike** | Empty KMP application on both platforms; MapLibre + MapTiler; manual pin; Room draft; FCM/APNs proof; StoreKit/Play sandbox proof or an explicitly documented blocker; compatibility matrix | Before broad UI implementation. Verify the real platform SDKs, beyond Preview |
| **P1 — Foundation and contract** | Monorepo, dev Compose, OpenAPI skeleton, migrations, CI, identity/session, policy access, staff bootstrap/MFA | AC-01, 26; authentication has no production bypass |
| **P2 — End-to-end SOS** | Draft → sign-in → core case → map/list/case details; public/private DTO; idempotency; geospatial search | AC-02–06, 21–22. Implement permissions and projections before exposing public results |
| **P3 — Responders and coordination** | Verification in the admin panel, eligibility, claim/release, state machine, history, chat, and outcome | AC-07–12, 23–25, 36 |
| **P4 — Delivery and no response** | Outbox, push/inbox, retries, stale handling, contacts, and deep links | AC-13–17; provider failure does not break the case |
| **P5 — Media and moderation** | Private upload/processing, access gates, sensitive media viewer, reports/blocks, and admin queue | AC-18–24, 34. No public originals |
| **P6 — Mobile completion** | All screens, accessibility, permissions, cache/errors, i18n, privacy/deletion | AC-27–28, 33; verify on real Android+iOS devices |
| **P7 — Platform support** | One-time store purchases, sandbox tests, evidence/ledger, finish/consume, monthly feature gate | AC-29–32; recurring support is separate and requires approval |
| **P8 — Operations and pilot** | Load tests, restore drill, runbooks, release check, real contacts and coordinator | All required M0/M1 acceptance criteria, including AC-35 |

P4 and P5 can run in parallel after the P2/P3 contracts stabilize. Build each admin feature alongside the workflow it serves, instead of leaving all admin work until the end. Do not launch the public pilot without moderation, even if the P2 UI already looks polished.

### 18.3. Task template

```markdown
## ASOS-XXX — Short title
Requirements: INV-..., FR-..., AC-...
Depends on: ASOS-...
Scope: specific user-facing or technical outcome.
Out of scope: explicit limits.
Files: create or change the listed paths.
Contract and data: endpoints, DTOs, migrations, access rules.
Tests: unit + integration + device/manual, where applicable.
Verification: exact reproducible commands once the toolchain is selected.
Done when: observable outcome and negative scenarios.
Blockers: missing external inputs and checks not run.
```

Do not cite invented commands from a nonexistent Makefile. In P1, create working targets `make dev-up`, `make db-migrate`, `make test-backend`, `make test-integration`, `make lint`, `make contract-check`, and `make admin-check`. Record the mobile wrapper commands after P0. Use these commands in subsequent tasks.

### 18.4. Context handoff between agents

Record the current stage, completed task IDs, next task, open ADRs, working commands, known limitations, and unverified platforms and integrations in `docs/progress.md`. Keep short reports with the date and environment in `docs/test-evidence/`, without tokens or real animal photos.

`AGENTS.md` must reference this specification, invariants, rules for handling secrets, local setup, and the definition of done. Do not copy the full document into every agent prompt. Give agents working simultaneously non-overlapping sets of files or separate branches. The designated task owner changes the shared OpenAPI contract and migrations.

<a id="s19"></a>

## 19. Release checklist and risks

### 19.1. M0 closed pilot gate

- [ ] Android and iOS pass the full flow on real devices.
- [ ] No open critical defects in access control, concurrent assignment, or data loss.
- [ ] Flows with and without a response have been verified; the interface does not promise an in-person response.
- [ ] Real responders with known capabilities and a real operator are in place.
- [ ] The service region and support hours reflect actual coverage; a person has verified the contacts.
- [ ] Photos are private; reporting, blocking, and a working moderation queue are available.
- [ ] Account deletion works; time frames and exceptions are stated in a reviewed policy.
- [ ] A backup exists and a restore drill has actually been performed.
- [ ] The production build has no demo data, dev OTP bypass, or test credentials.
- [ ] MapTiler/email/FCM/R2 failures are shown without losing the core case.

### 19.2. Additional M1 public release gate

- [ ] The owner has approved the Terms/Privacy/UGC policy/contact URL, and they have been reviewed for the launch markets.
- [ ] App Store privacy disclosures and Google Data safety match the actual SDKs and data.
- [ ] Age rating questionnaires reflect UGC and possible sensitive content; no arbitrary rating is promised.
- [ ] An external account deletion page is available; a “Contact us” email does not replace in-app deletion.
- [ ] One-time purchases have been verified in the sandbox and finalized correctly; prices load from the store.
- [ ] The subscription has passed its own gate or is hidden; no misleading monthly support buttons.
- [ ] Store screenshots are neutral and show the real UI, without AI-generated gibberish or distressing photos.
- [ ] Store review is given valid test roles and scenarios without real personal data.
- [ ] The title, icon, package/bundle IDs, support domain/email, and rights to assets are approved.
- [ ] Current target SDK/Xcode requirements and applicable policies are checked before submission.
- [ ] The owner has accepted the MapTiler/R2 terms and limits on paid services; costs can be monitored.

### 19.3. Main risk register

| Risk | Planned mitigation |
|---|---|
| No one is available to respond | Limited launch area, actual commitments, and a no-response flow |
| Users mistake the service for a guaranteed response service | Accurate statuses; no promise or simulation of an in-person response |
| Store rejection due to UGC or recurring support | Content restrictions, active moderation, a separate subscription gate, and review before making promises |
| MapLibre Compose and native SDKs are incompatible | P0 spike, pinned versions, the AnimalMap adapter, and a native fallback via ADR |
| Privacy is breached through the API, tiles, or logs | Separate projections, access controls, private storage, data minimization, and negative tests |
| A single worker failure loses a signal | Transactional outbox, leases/retries, and the in-app inbox |
| Two responders go out as primary assignees | Atomic claim, DB unique constraint, and up-to-date case details |
| Costs rise because of maps or media spam | Quotas, budgets, upload limits, rate limits, and geocoding that can be disabled |
| A single VPS is unavailable | Acknowledge the pilot's limit; monitor and verify recovery |
| The agent delivers only a polished frontend | End-to-end acceptance criteria, real integration tests, feature gates, and evidence |

<a id="s20"></a>

## 20. Official sources

Checked during preparation on 6 November 2026. The links are for verifying implementation constraints; policies, prices, and versions may change. Before release, the agent or owner must check the current pages. The specification is not legal authorization. Requirements marked [D] are project decisions, not quotations from documentation.

- **[S1] MapLibre Compose:** supported platforms and warning about the unstable API — https://maplibre.org/maplibre-compose/
- **[S2] MapTiler:** pricing — https://www.maptiler.com/cloud/pricing/ ; sessions vs requests — https://docs.maptiler.com/guides/account/sessions-vs-requests/
- **[S3] Room KMP:** official setup — https://developer.android.com/kotlin/multiplatform/room ; do not copy the example's alpha version without checking the stable compatibility matrix.
- **[S4] FCM on Apple platforms:** APNs and client setup — https://firebase.google.com/docs/cloud-messaging/ios/get-started
- **[S5] OSM tile usage policy:** https://operations.osmfoundation.org/policies/tiles/
- **[S6] FCM lifespan / TTL:** https://firebase.google.com/docs/cloud-messaging/customize-messages/setting-message-lifespan
- **[S7] PostgreSQL SELECT / locking / SKIP LOCKED:** https://www.postgresql.org/docs/current/sql-select.html
- **[S8] PostGIS ST_DWithin:** https://postgis.net/docs/ST_DWithin.html
- **[S9] Apple App Review Guidelines:** UGC, IAP, subscriptions — https://developer.apple.com/app-store/review/guidelines/
- **[S10] Google Play UGC:** https://support.google.com/googleplay/android-developer/answer/9876937?hl=en
- **[S11] R2 presigned URLs:** https://developers.cloudflare.com/r2/api/s3/presigned-urls/
- **[S12] R2 data location / jurisdictions:** https://developers.cloudflare.com/r2/reference/data-location/
- **[S13] Google Play account deletion:** https://support.google.com/googleplay/android-developer/answer/13327111?hl=en
- **[S14] Apple account deletion:** https://developer.apple.com/help/app-review/guideline-reference/5-1-1-account-deletion
- **[S15] StoreKit finish:** https://developer.apple.com/documentation/storekit/transaction/finish() ; auto-renewable subscriptions — https://developer.apple.com/app-store/subscriptions/
- **[S16] Google Play Billing integration:** purchase processing / acknowledgement / consumption — https://developer.android.com/google/play/billing/integrate
- **[S17] Google Play subscription policy:** https://support.google.com/googleplay/android-developer/answer/9900533?hl=en

<a id="s21"></a>

## 21. Initial task for the agent

Use the text below for the first session. Attach this specification and the original visual reference if available. Begin with a plan and a spike; do not generate all screens in one pass.

```text
You are developing Animal SOS according to the attached specification, docs/specification.md.

1. Read the full specification, the existing AGENTS.md, the repository, the ADRs, and the progress document.
2. Briefly list the required invariants, the chosen stack, and the actual
   project status. Separate what is present in the code from what is only documented.
3. Do not ask questions that are already answered. Use the defaults marked [D].
   Record [G] questions as release blockers and do not invent answers.
4. Create an implementation plan with small tasks starting at ASOS-001:
   dependencies, exact file paths, contracts/migrations, tests, and acceptance criteria.
5. Start with P0: Kotlin/Compose/MapLibre/Room compatibility on Android+iOS,
   map and manual pin, draft, push, and store sandbox integration checks.
   Identify separately what requires a real device, keys, or access from the owner.
6. After agreement on the plan, execute tasks sequentially and verify each
   vertical flow. Do not add microservices, Redis, Kafka, Kubernetes,
   RevenueCat, advertising, earmarked fundraisers, or paid priority.
7. Do not substitute mocks for production features. Explicitly named dev
   adapters are allowed, but do not count the corresponding release gates as passed.
8. Keep OpenAPI, migrations, docs/progress.md, and test-evidence up to date.
9. For each stage, report what works, which commands ran, which tests passed,
   what remains unverified, and which real blockers remain.
10. Do not publish the product, create paid resources, send real notifications,
    or make real payments without separate authorization.
```

---

**Final product criterion:** a person can submit a real case; an eligible responder can receive, safely claim, and handle it; the participants can communicate and see the outcome; and an operator can address a lack of response, an error, or a violation. The map, design, and payments support this process; they do not replace it.
