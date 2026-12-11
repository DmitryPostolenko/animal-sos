# ASOS-034 — M0 closed pilot acceptance

Status: Blocked. Depends on ASOS-033.

## Purpose / Big Picture

Give the pilot owner one acceptance checklist with evidence, an owner and a
defined way to close each remaining gate. Verify the locally runnable paths
with the current backend, admin and mobile source.

## Non-Goals / Out of Scope

Use synthetic users, local services and the installed emulator and simulator.
Live provider traffic, real invitations, production deployment, publication,
real case data and purchase tests require separate scope or authorization.

## Progress

- [x] 2026-11-26: Anchored the plan to specification §19.1 and the current main.
- [x] 2026-11-26: Recorded local Docker, native and operational verification and the release source audit.
- [x] 2026-11-26: Mapped 33 M0 acceptance criteria and all ten release gates, with role owners and required closeout.
- [x] 2026-11-30: Verified local Android AAB installation, signing, offline
  updates and HTTPS routing. Recorded the [local evidence](../../test-evidence/android-pilot-local-readiness.md).
- [x] 2026-12-02: Reconciled the acceptance matrix with the Android API 28/36
  case journeys and permissions, stale eligibility notices, private photo
  upload, dashboard moderation, network loss and return from Home.
- [x] 2026-12-03: Verified the [Android gallery retry](../../test-evidence/android-pilot-photo-upload-retry.md)
  on API 36 after an interrupted PUT. The open case retained one reservation
  and the reporter opened the processed photo after one explicit retry.
  Reproduced and corrected client rejection of a valid read grant when the
  device clock lagged behind the API.
- [x] 2026-12-03: Verified [cold start with a saved reporter session](../../test-evidence/android-pilot-session-recovery.md)
  on API 36. The report form offered session retry during the outage and
  reopened the same unsent draft after reconnection.
- [x] 2026-12-09: Verified [reporter completion and clinic handover](../../test-evidence/asos-040-android-pilot-case-journey.md#reporter-records-a-clinic-handover)
  on an API 36 emulator in English and Bulgarian. Checked API validation,
  the reopened case and a single completion event and job in PostgreSQL.
- [x] 2026-12-09: Verified the [Android witness observation](../../test-evidence/asos-016-case-follow-up.md#android-witness-observation)
  in Bulgarian and English on API 36, including the public assignment history,
  private reporter note, active chat and assignment-scoped phone consent in Docker.
- [x] 2026-12-10: Verified [own-case exclusion on Android](../../test-evidence/asos-018-atomic-case-assignment.md#android-volunteer-offers)
  with two volunteers on API 36. Docker confirmed self-claim rejection and
  recipient-specific dispatch for an ordinary case.
- [x] 2026-12-10: Verified the [reporter blocking an assigned volunteer](../../test-evidence/asos-021-pair-blocking.md#android-reporter-blocks-an-assigned-volunteer)
  on two Android emulators. The open volunteer screen lost private access and
  the preserved case returned to the regional coordination queue.
- [x] 2026-12-10: Verified [Android self-service deletion with an active assignment](../../test-evidence/asos-028-deletion.md#android-volunteer-deletes-an-account-with-an-active-assignment).
  The two active sessions lost access, the worker completed account cleanup,
  and a regional moderator read the handoff for the reporter's open case.
- [x] 2026-12-10: Verified [manual point confirmation and cold draft recovery](../../test-evidence/asos-042-android-pilot-location.md#manual-confirmation-and-cold-draft-recovery)
  on API 36, including a single tap with the English software keyboard open.
- [x] 2026-12-10: Verified [specialist approval and suspension](../../test-evidence/asos-037-volunteer-onboarding.md#android-specialist-approval-and-suspension) through the staff dashboard, Android release and Docker API.
- [x] 2026-12-10: Verified [handoff of an active wildlife assignment](../../test-evidence/asos-037-volunteer-onboarding.md#suspending-the-assignee-of-a-wildlife-case). The Android detail lost private access, the regional queue received the handoff, and a second specialist accepted the reopened case.
- [x] 2026-12-11: Verified the [reporter and operator flow without a replacement](../../test-evidence/asos-024-no-response.md#when-the-only-specialist-is-suspended). Resolving the no-candidates task kept the handoff and the Android case open.
- [x] 2026-12-11: Verified [late specialist assignment](../../test-evidence/asos-024-no-response.md#assigning-a-specialist-who-becomes-available-later). Android showed waiting after approval and accepted after staff assignment. The original handoff closed and chat reached the new specialist.
- [x] 2026-12-11: Verified the [15-minute urgent response deadline](../../test-evidence/asos-024-no-response.md#an-urgent-case-reaches-the-response-deadline) on Android and in the regional dashboard. The operator resolved the single escalation while the case remained open.
- [x] 2026-12-11: Verified [Android progress retries and stale updates during reassignment](../../test-evidence/asos-019-case-outcomes.md#stale-progress-on-android). Fixed regional assignment of ordinary volunteers and confirmed the replacement alone recorded arrival.
- [x] 2026-12-11: Verified [simultaneous claims on two Android devices](../../test-evidence/asos-018-atomic-case-assignment.md#simultaneous-android-claims). The Docker race with twenty contenders produced one assignment and nineteen already-assigned conflicts.
- [x] 2026-12-11: Verified [the Android inbox with system notifications denied](../../test-evidence/asos-023-device-push.md#android-inbox-with-notifications-denied). The volunteer opened the offer and the explicit read acknowledgement survived a process restart.
- [x] 2026-12-11: Verified [Android viewport search](../../test-evidence/asos-014-case-views.md#android-viewport-search). Each area returned and opened its own public case, the filter survived tab navigation, and clearing restored both cases.
- [x] 2026-12-11: Verified [Android map failure with a draft](../../test-evidence/p0-map.md#android-map-failure-with-a-draft). A guest opened a public case and a regional contact with the style unavailable, then recovered the confirmed point and description after a process restart.
- [x] 2026-12-11: Verified [Android publication conflict](../../test-evidence/asos-013-case-publication.md#android-publication-conflict). After the API rejected a changed retry, the reporter opened the original case and recovered it after a force-stop without another creation or dispatch.
- [x] 2026-12-11: Verified [Android publication without photos](../../test-evidence/asos-013-case-publication.md#android-publication-without-photos). The volunteer accepted the inbox offer and the reporter saw the same case accepted. Media uploads were enabled and storage stayed empty.
- [ ] Obtain pilot configuration, approvals, personnel and live device/provider evidence.

## Surprises & Discoveries

The initial mobile release clients lacked a staging API path and supported
only demo policies. ASOS-038 added the versioned policy and HTTPS configuration
for Android. Local Android runs now cover foreground GPS with manual fallback
and a stale eligibility notice after assignment or closure. Physical GPS,
hosted map tiles and real push delivery still need configured acceptance.

## Decision Log

- 2026-11-26: Keep local, device and hosted evidence at their observed level.
  Reuse valid behavior evidence when inputs and code match. Rerun the current
  cross-surface checks and a synthetic restore on the candidate source.
- 2026-11-26: Keep both support flags off for M0. Apply AC-32 only to disabled
  checkout and continued free core functionality.

## Outcomes & Retrospective

Docker integration, admin, outage and restore checks passed. Android and iOS
local suites verified the development path. The checklist maps every M0 gate to an owner and keeps unverified gates open
for the configured distribution build, approved policies and regional data,
physical devices, provider delivery and hosted recovery. The pilot owner
records final approval after those gates close.

## Context and Orientation

See specification §1.3, §14.4, §16, §17.2 and §19.1. ASOS-029 contains mobile
checks and open physical-device evidence. ASOS-032 and ASOS-033 cover a local
restore and operational drills. This plan maps AC-01–28 and AC-32–36 to the M0
gate. AC-29–31 and real checkout acceptance belong to M1.

## Architecture

Follow the existing mobile, admin, API and worker boundaries. Use a disposable
PostgreSQL/PostGIS, Mailpit and private local object-store stack. Keep the
release checklist separate from the observed results and the approval record.

## Plan of Work

1. Verify the current code, Docker suites, supported local runners and fixtures.
2. Audit the configured-provider and release-artifact boundary.
3. Record evidence for each M0 requirement and owner input for open gates.
4. Keep the pilot approval state blocked until mandatory live checks pass.

## Concrete Steps

Use the documented Docker integration, build, contract, scanner and restore
commands. Run Android and iOS checks against the installed local runners.
Record reused evidence with its exact scope and date. Verify checklist links
and all acceptance-criterion IDs.

## Validation and Acceptance

The checklist addresses all ten §19.1 gates, with no implied approval from
partial evidence. The evidence report includes measured results, commands,
environment, missing inputs and any gaps in product wiring or coverage. Assign
owners by role until the pilot owner names the actual people.

## Risks and Mitigations

Only the signed build and configured environment can establish device and
provider acceptance. Secure storage holds provider configuration. Keep
credentials, contacts, location and case data out of the repository and logs.
Use a dedicated test project for every synthetic service check.

## Idempotence and Recovery

Repeat checks with disposable fixtures and retain the same checklist IDs.
Keep prior observations with their source revision. Attach fresh evidence before
changing a gate's status or recording pilot approval.

## Interfaces and Dependencies

Existing repository Make targets, tooling, Docker Compose and local native
runners. A pilot environment, devices, approved region and team roster are
external inputs for final acceptance.

## Artifacts and Notes

See [M0 checklist](../../release/m0-checklist.md),
[local acceptance evidence](../../test-evidence/m0-acceptance.md) and
[project progress](../../progress.md).
