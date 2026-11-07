# ASOS-009 Email authentication and mobile sessions

Status: Completed

## Purpose / Big Picture

Sign in with a code delivered through the local mail stack. Keep mobile
credentials in platform secure storage and preserve an unsubmitted draft.

## Non-Goals / Out of Scope

Staff MFA, provider configuration, account deletion, publishing cases and
production email delivery are separate tasks.

## Progress

- [x] 2026-11-07 Reviewed the task and ASOS-008 base.
- [x] 2026-11-07 Implemented API, persistence and Mailpit delivery.
- [x] 2026-11-07 Wired mobile session storage, sign-in and draft preservation.
- [x] 2026-11-07 Verified the backend and contract in Docker.
- [x] 2026-11-07 Verified Android and iOS mobile targets.

## Surprises & Discoveries

The local stack already includes Mailpit and versioned migrations. Use the
existing API server and draft ownership boundary. The Keychain read required
a Swift adapter verified in the Xcode app host.

## Decision Log

- Keep session issuance, revocation and rotation in PostgreSQL transactions.
- Route development OTP delivery exclusively to the Compose Mailpit instance.
- Generate OTP and replay keys separately in a local Compose volume and keep
  them across service restarts.
- Publish the development document versions from the API. Display and confirm
  the matching development policy in the mobile debug flow.
- Keep cleartext auth available only on the debug emulator or simulator. Use
  Android Keystore and iOS Keychain for credentials and refresh attempt keys.

## Outcomes & Retrospective

A local Mailpit code creates a real mobile session. Docker checks covered
PostgreSQL, throttling, refresh and revocation. Android instrumentation covered
the sign-in and draft UI. iOS covered live Darwin transport and the hosted
Keychain adapter. Production delivery, policy and release checks remain open.

## Context and Orientation

Depends on ASOS-002, ASOS-004 and ASOS-008. Implements specification §9.1,
§14.1 and the identity portion of AC-01 and AC-26.

## Architecture

Implement identity in backend/internal/identity. Use opaque hashed tokens and
transactional replay handling. Keep native secure storage behind a mobile
interface and send auth state changes through the draft controller boundary.

## Plan of Work

Implement the mobile identity endpoints and migrations, the mobile API and
session flow, and a Docker integration probe with synthetic mailboxes.

## Concrete Steps

Validate the mounted contract and run the backend tests in Docker. Start an
isolated Compose stack, retrieve an actual message through Mailpit and exercise
the authenticated API. Compile Android and iOS and check the draft on sign-in.

## Validation and Acceptance

Cover neutral challenge results, OTP expiry, resend and attempt limits, invalid
profile writes, refresh retries and reuse, revocation and draft preservation.

## Risks and Mitigations

Do not put secrets in logs. Rate limit challenges and verification. Keep
replay ciphertext short lived. Treat secure storage failures explicitly.

## Idempotence and Recovery

Serialize token rotation and retries by token family. Reuse the same request
key after an ambiguous refresh result. Expired or revoked sessions require
email sign-in.

## Interfaces and Dependencies

Use the existing OpenAPI mobile auth and profile contract, PostgreSQL/PostGIS,
Docker Compose, Mailpit and platform credential APIs.

## Artifacts and Notes

Record results in docs/test-evidence/asos-009-mobile-auth.md.
