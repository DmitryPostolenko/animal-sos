# ExecPlan: ASOS-004 — persistent local draft

Status: Completed
Created: 2026-11-06
Task: ASOS-004

## Purpose / Big Picture

A guest can enter a minimal SOS draft, confirm a location, close the app and reopen
the same fields and client request ID on Android and iOS. The screen always makes
clear that the draft has not been sent.

## Non-Goals / Out of Scope

No authentication service, API submission, photos, provider keys or automatic
background delivery. Full reporting fields and guest-to-sign-in UI belong to
ASOS-015. Account lifecycle behavior is tested through the repository boundary.

## Progress

- [x] (2026-11-06) Map/manual location merged and native checks passed.
- [x] (2026-11-06) Room 2.8.5, SQLite 2.7.1 and KSP 2.3.13 checked against primary sources.
- [x] (2026-11-06) Draft model, lifecycle rules and 25 common tests pass.
- [x] (2026-11-06) Room schema v1, native round trips and actual backup exclusion verified.
- [x] (2026-11-06) Minimal draft UI, save/error status and ID-bound deletion implemented.
- [x] (2026-11-06) Android/iOS process restart preserves fields and request ID; evidence recorded.
- [x] (2026-11-06) Independent review findings resolved; final native checks pass.

## Surprises & Discoveries

The current Room KMP guide demonstrates Room3 alpha. This project uses stable
Room2 and verifies its actual generated code and native build.
The iOS simulator previously cached an obsolete XCTest bundle after delta install;
use a fresh dedicated test runner when verifying changed tests.

## Decision Log

- Use one active local draft in app-private storage. Persist raw coordinate text,
  explicit point confirmation, description, observation time, local state,
  owner identity, last edit time and a stable UUID client_request_id.
  Date: 2026-11-06.
- Keep Room entities and platform builders in data adapters. The domain and
  presentation depend on a small storage interface.
  Date: 2026-11-06.
- Auto-save edits in order and expose saving/error states. Only show saved after
  the database confirms the write; deletion cannot be undone by a queued stale write.
  Date: 2026-11-06.
- Expire drafts after 30 days without edits, explain retention in the screen,
  and clear them on explicit deletion or sign-out.
  Date: 2026-11-06.
- Preserve a guest draft and request ID when an account is attached, but require
  confirmation again. A switch between signed-in accounts clears private data.
  Recover interrupted submission as retry-needed, never published.
  Date: 2026-11-06.
- Reopened drafts require review before a future submission. This spike sends
  nothing and does not introduce an arbitrary stale-observation cutoff.
  Date: 2026-11-06.

## Outcomes & Retrospective

The local draft survives restart on both platforms. Deletion and retention are
verified, and both storage directories are excluded from cloud backup. No server
submission or authenticated user flow is claimed.

## Context and Orientation

Specification sections4.2,9.4,14.2; partial AC-01/02/03.
Depends on the verified ASOS-002 foundation and ASOS-003 local map.
The existing LocationSelection model provides coordinate validation and confirmation.

## Architecture

Draft is SDK-free. DraftStorage exposes load/save/delete; RoomDraftStorage maps
database rows to domain values. DraftRepository owns retention, account and retry
rules. One process-scoped presentation controller serializes edits and persistence, reports failure
without claiming a save, and supplies immutable state to Compose.
Platform bootstrap retains the controller and deferred storage. Database opening
runs on IO; failures reach the retry UI. No I/O runs in composables.
Android uses noBackupFilesDir and disables backup. iOS uses an app-private
Application Support directory marked excluded from backup, including WAL/SHM files.

## Plan of Work

Pin Room/KSP/SQLite, generate version1 schema and implement native builders.
Add draft/domain and repository tests for stable IDs, TTL, owner changes,
confirmation invalidation and interrupted submission. Extend the current minimal
screen with description, observation time, save state and explicit deletion.
Prove close/reopen persistence against Room on both platforms. Update native map
tests to reflect that fields now persist rather than resetting on recreation.

## Concrete Steps

Use existing Gradle Android build/common-test tasks and Xcode AnimalSOS scheme.
Add target-specific KSP processors and exported Room schemas.
Record exact native persistence commands after they exist.
Use only dedicated AnimalSOS_P0 and AnimalSOS-P0 test devices.

## Validation and Acceptance

A saved draft survives force-stop/termination and relaunch with unchanged fields
and client_request_id. Editing the point clears its confirmation; a reopened
draft cannot appear submitted. Opening/closing the database preserves records.
Verify explicit deletion, 30-day inactivity cleanup, guest account attachment,
account switch, sign-out and recovery of interrupted submission. Reject observation
times more than five minutes in the future when confirming the minimal form.
Check backup exclusion and that Room stores no session tokens.
Exercise failed-map/manual entry with persistence enabled.

## Risks and Mitigations

Schema version1 is exported; do not add destructive migration fallback.
Do not log draft bodies, exact points, owner identifiers or tokens.
All validation uses synthetic data. Do not remove unrelated simulator data.
Autosave does not promise durability before the saved indicator appears.

## Idempotence and Recovery

Save updates the same row/request ID. Restart never generates a second ID for an
existing draft. Deletion starts a new draft with a new ID. A write failure leaves
the current fields visible with a retry action. No server data is affected.

## Interfaces and Dependencies

Room2.8.5 and SQLite2.7.1 in common data code, KSP2.3.13 on Android/iOS targets;
Coroutines1.11.0 for ordered persistence. AndroidX libraries declare Apache2.0.
Bundled SQLite adds native package weight but gives consistent database behavior;
platform SQLite is the alternative. Retain notices before distribution.
No network or provider dependency is added.

## Artifacts and Notes

Evidence: docs/test-evidence/p0-drafts.md.
Primary references:
- https://developer.android.com/kotlin/multiplatform/room
- https://developer.android.com/jetpack/androidx/releases/room
- https://developer.android.com/jetpack/androidx/releases/sqlite
- https://github.com/google/ksp/releases/tag/2.3.13
