# ASOS-047 — Restricted photos across Android connectivity and lifecycle changes

Status: Completed

## Purpose / Big Picture

Observe an assigned volunteer's open photo when the emulator loses network
access or the app goes to the background and staff block the same photo.

## Non-Goals / Out of Scope

Hosted services, physical devices, external provider credentials and Play distribution.

## Progress

- [x] 2026-12-02: Selected two independent scenarios on a dedicated API 36 emulator.
- [x] 2026-12-02: Measured offline removal and verified the same assignment after reconnection.
- [x] 2026-12-02: Observed the existing Android task across a browser-confirmed block.

## Surprises & Discoveries

Offline assignment details cleared while the original media grant still had time left.

## Decision Log

2026-12-02: Run the release app normally. Keep the host dashboard online and
use separate synthetic cases, one photo per case, and the same volunteer for
each case's entire observation.

## Outcomes & Retrospective

The blocked photo stayed hidden after recovery. Across two Home returns, none of the 21 and 19 captured frames contained matching fixture pixels. All four cases retained their active assignment. The timed offline repeat bounded disappearance to 6.98–11.01 seconds after confirmed TCP loss.

## Context and Orientation

ASOS-045 covers browser moderation and ASOS-046 covers an online foreground viewer.
Specification §8 defines private delivery and the lifetime of delivered bytes.

## Architecture

The staff console updates the API. Android holds a decoded photo in the
foreground and polls the current assignment. Local PostGIS records the server grant.

## Plan of Work

Observe the device through loss and recovery of connectivity. In a separate
case, observe already rendered content across Home, moderation and resume.

## Concrete Steps

Start an isolated media-enabled Docker rehearsal, provision synthetic accounts,
allow each photo in the console, open it on Android, then apply the scenario
and block the photo in the same console.

## Validation and Acceptance

Check the target media, grant expiry, actual network state, return frames and
assignment after recovery. Keep precise observation limits with the results.

## Risks and Mitigations

Use neutral synthetic media. Keep screen data, accounts, coordinates and MFA
out of logs and Git. Restore emulator connectivity even after a failed run.

## Idempotence and Recovery

Use fresh fixture identities. Stop the dedicated emulator and Compose project.

## Interfaces and Dependencies

Android API 36, ADB, local TLS and Docker PostGIS, API, worker, media store,
media processor, Mailpit and staff console.

## Artifacts and Notes

See the [device measurements and reproduction steps](../../test-evidence/asos-047-android-photo-lifecycle.md).
