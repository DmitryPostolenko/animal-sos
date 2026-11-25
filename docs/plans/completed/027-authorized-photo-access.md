# ASOS-026 — Authorized photo access and mobile workflow

Status: Completed. Depends on ASOS-018, ASOS-021 and ASOS-025.

## Purpose / Big Picture

Reporters can select and upload an optional photo for an active case and
explicitly open its verified rendition. Eligible responders and staff see only
what their current grants allow. Private images stay out of public views.

## Non-Goals / Out of Scope

Moderation decisions and the full review queue are ASOS-027. Hosted R2 and
physical-device acceptance require separately authorized pilot inputs.

## Progress

- [x] 2026-11-25: Matched existing access, upload and native contracts.
- [x] 2026-11-25: Implemented scoped rendition access, revocation, ownership and staff audit.
- [x] 2026-11-25: Connected mobile selection, upload and explicit viewing.
- [x] 2026-11-25: Verified in Docker and on the Android emulator and iOS simulator.

## Surprises & Discoveries

The storage worker already writes bounded JPEG renditions. The accepted source
normally expires as soon as normalization succeeds. Any original access must
enforce the actual verified source retention state.

## Decision Log

- 2026-11-25: Use HTTPS links with a maximum 60-second lifetime for eligible
  ordinary and sensitive renditions. Use authenticated streams for extreme
  content and staff access, with fresh grants and explicit warnings.
- 2026-11-25: Do not restore media access through preaccept eligibility for a
  previously released assignment. A new active assignment carries its own grant.
- 2026-11-25: Keep mobile image data and access links in memory. Upload
  independently after the core case has been saved.

## Outcomes & Retrospective

Local checks verified the reporter, responder and staff access paths. The mobile
clients use the native photo picker, upload after publication, and show protected
images after explicit user action. The staff case workspace offers an audited
verified photo view. Hosted storage and physical-device acceptance remain open.

## Context and Orientation

See specification §8.4, INV-10 and AC-21/34, and the OpenAPI mobile and staff
media operations. ASOS-025 owns normalized private objects.

## Architecture

Issue short-lived access only from live actor, case and media grants. Bind
stream grants to the session, exact rendition and assignment where applicable.
The mobile viewer starts requests after explicit user action and discards
material on viewer close, lost access or account change.

## Plan of Work

1. Implement current authorization, successful access audit and owner deletion.
2. Add signed derivative reads to both storage adapters.
3. Connect explicit viewer, uploads and native photo selection.
4. Verify privacy projections, expired grants, release, blocking and deletion.

## Concrete Steps

Add migration 0017. Regenerate SQLC if query projections change. Run the
private Docker profile, shared mobile checks and native permission or fixture
checks the local toolchains can support.

## Validation and Acceptance

Use owner, unrelated account, eligible responder, current and released
assignees, and matching and foreign staff regions with synthetic photos. Check
the 60-second cap, no-store, warning and explicit open, revoked session,
deletion, and one-time staff audit. Check native choice and cancellation and
client memory expiry without external keys.

## Risks and Mitigations

A signed GET can stay usable through its expiry. Never sign an original and
keep sensitive access bounded. A stream resolves current authority each time.
Run hosted provider and physical-device checks separately.

## Idempotence and Recovery

Deletion is retry-safe for a retained owned tombstone. Upload retries reuse
the existing session and completion request. The in-memory viewer clears
private bytes after logout, action cancellation or changed access.

## Interfaces and Dependencies

Existing media upload, mobile media access/delete and staff access/stream
contracts. Local private HTTPS storage and the R2 interface share the same
authorization boundary.

## Artifacts and Notes

Evidence: `docs/test-evidence/asos-026-media-access.md`.
