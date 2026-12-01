# ASOS-045 — Staff photo decisions on Android

Status: Completed

## Purpose / Big Picture

Verify the operator console controls photo access on an active Android assignment.

## Non-Goals / Out of Scope

Hosted storage, real staff accounts, device cameras and Play delivery.

## Progress

- [x] 2026-12-01: Selected the ASOS-044 emulator and Docker setup.
- [x] 2026-12-01: Exercised both browser decisions and all three Android phases.
- [x] 2026-12-01: Verified stream denial, audit and assignment state in Docker.

## Surprises & Discoveries

ASOS-044 injected approval into its disposable database.

## Decision Log

2026-12-01: Use three Android instrumentation phases around two browser actions, keeping the
same signed-in responder, case, photo and assignment across decisions.

## Outcomes & Retrospective

The console accepted both decisions with fresh MFA. Android rendered the
allowed photo and withheld it after blocking while coordination stayed active.
PostGIS showed two staff decisions and zero remaining mobile media grants.
The stream check denied both reuse and renewal after blocking.

## Context and Orientation

ASOS-026/027 define media access and staff moderation. ASOS-044 supplies the
Android picker, private HTTPS setup and local worker. The product rules for private media are in specification §8.

## Architecture

Staff sign in with email and MFA. The dashboard submits decisions to the API.
The mobile case projection and media stream use current permissions.

## Plan of Work

Upload a synthetic restricted image, claim its case and verify it is hidden.
Allow access from the dashboard, verify the rendered image, block it from
the dashboard and verify access loss while the assignment is still active.

## Concrete Steps

Start the photo rehearsal, provision a synthetic staff identity, use the Photos
queue and exercise the Android phases against the same case.

## Validation and Acceptance

Confirm both UI decisions, pending/allowed/blocked mobile views, the audit
records and invalidation of the assignment media grant.

## Risks and Mitigations

Use loopback origins and disposable data. Keep MFA and mobile credentials out
of logs. Read only aggregates from the database for evidence.

## Idempotence and Recovery

Use fresh accounts for each test and retain app data across its phases.
Stop the isolated stack and emulator after verification.

## Interfaces and Dependencies

Android API 36, local HTTPS storage, PostGIS, Mailpit, the operator dashboard
and the existing staff decision and mobile case routes.

## Artifacts and Notes

See the [local moderation evidence](../../test-evidence/asos-045-android-photo-moderation.md).
