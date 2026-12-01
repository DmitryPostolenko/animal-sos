# ASOS-046 — Observe moderation with the volunteer photo viewer open

Status: Completed

## Purpose / Big Picture

Measure what the assigned volunteer sees when staff block a photo that is
already displayed on an Android emulator.

## Non-Goals / Out of Scope

Changes to moderation policy or display timing, hosted services and Play delivery.

## Progress

- [x] 2026-12-01: Select the ASOS-045 local setup and a foreground observation.
- [x] 2026-12-01: Confirmed the staff block after the release app displayed the photo.
- [x] 2026-12-01: Measured removal and checked the same assignment and its visible controls.

## Surprises & Discoveries

The Compose instrumentation experiment did not exercise ordinary foreground
polling. All four measured runs observed the normally launched release via ADB.

## Decision Log

2026-12-01: Observe the current pilot release. Keep the case in the foreground
during the device measurements and use an explicit dashboard success response.

## Outcomes & Retrospective

Across four independent runs the first absent sample ended between 6.30 s
and 12.46 s. Each case remained assigned, and the final screen offered no
photo action. The final observer verified photo identity, moderation state
and visible bounds.

## Context and Orientation

ASOS-045 checked the volunteer view after re-entry. Specification §8 describes
the difference between new media access and bytes already delivered.

## Architecture

The staff console submits a moderation decision. The assigned volunteer uses
the existing case projection and restricted photo stream in the pilot release.

## Plan of Work

Prepare a synthetic restricted photo and an active assignment. Approve access
through the console, open the photo on Android and block it through the console.

## Concrete Steps

Observe the displayed image across the confirmed block, through the local
grant lifetime. Check whether the same screen still offers a photo action.

## Validation and Acceptance

Use the real Android UI and Docker API. Correlate browser and device times,
record visible controls and verify the assignment stays active.

## Risks and Mitigations

Use a dedicated emulator, synthetic accounts, local HTTPS and MFA. Exclude
media bytes, credentials and private response contents from evidence.

## Idempotence and Recovery

Use fresh case and photo IDs for each attempt. Stop the dedicated services
and emulator at the end of the run.

## Interfaces and Dependencies

ASOS-045, Android API 36, PostGIS, Mailpit, the local media worker and store,
and the existing staff and mobile endpoints.

## Artifacts and Notes

See the [device measurements and reproduction steps](../../test-evidence/asos-046-open-photo-moderation.md).
