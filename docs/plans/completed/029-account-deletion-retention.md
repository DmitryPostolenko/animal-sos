# ASOS-028 — Account deletion and retention

Status: Completed. Depends on ASOS-024 and ASOS-027.

## Purpose / Big Picture

A person can confirm account deletion from the app or an independent web page.
The successful request revokes access immediately and queues deletion and safe
operator follow-up. Staff can monitor the deadline and retryable cleanup.

## Non-Goals / Out of Scope

ASOS-032 covers an isolated restore and RPO/RTO evidence. The approved privacy
and retention policy, production backup destination and live notification
providers are separate pilot gates. No payment ledger is present in M0.

## Progress

- [x] 2026-11-25: Mapped account-deletion routes, data paths, revocation and recovery.
- [x] 2026-11-25: Added mobile and web confirmation screens, proof primitives,
  scoped job reads and the admin forms. Verified the clients and read paths.
- [x] 2026-11-26: Connected the authenticated request and worker paths.
- [x] 2026-11-26: Persisted deactivation, handoff and queued cleanup atomically.
- [x] 2026-11-26: Added retention, encrypted journal mirroring and recovery replay.
- [x] 2026-11-26: Verified all request surfaces, cleanup, access revocation and
  journal replay in the full Docker integration suite.

## Surprises & Discoveries

Current media and device triggers protect new work after revocation. Cleanup
must also remove existing ready derivatives, stored personal fields and private
chat history. A restored SQL backup alone does not hold post-backup revocations.

## Decision Log

- 2026-11-25: Reuse existing email-rate and OTP primitives with distinct,
  account-bound web and mobile deletion purposes. Never create an account
  during deletion authentication.
- 2026-11-25: Preserve only the minimum safe case and operator history. Record
  a new operator task before releasing a pending case from the person's account.
- 2026-11-25: Keep the deletion journal outside the PostgreSQL backup volume.
  Record safe IDs only. Keep local journal evidence separate from independent
  pilot storage and the restore drill.
- 2026-11-26: Persist a deterministic authenticated intent before the database
  commit. A verified retry adopts the same intent and deadline.
- 2026-11-26: Track physical media through abandoned processing generations.
  Keep a job in processing until linked cleanup records have cleared.

## Outcomes & Retrospective

The full local Docker integration suite passed, including request routes,
cleanup and replay of the journal against an older database copy. Authenticated
mobile and web confirmation and privileged staff requests share a durable
cleanup path. Release gates for independent backups, pilot policy approval
and measured restoration remain in ASOS-032 and M0 acceptance.

## Context and Orientation

See specification §9.3–4 and §14.2, AC-27/28 and the deletion operations in
OpenAPI. Reuse session/device revocation, case release and media tombstones.

## Architecture

Separate proof verification from the shared deletion transaction. The worker
processes persistent deletion jobs with bounded transactions. Deactivation and
a matching cleanup job survive retries without restoring sessions. Retention
uses the current case/account gates before removing previously stored data.

## Plan of Work

1. Support mobile, independent web and privileged staff requests.
2. Deactivate the account, release coordination and record operator follow-up.
3. Process physical cleanup and expose the safe job status and deadline.
4. Persist independent restore journal records and exercise replay.
5. Verify clients and retention on the isolated stack.

## Concrete Steps

Migrations 0020 and 0021 cover deletion proofs, jobs, and recovery. Compose
mounts the journal separately from PostgreSQL. The worker binary provides
the replay command documented in the [deletion runbook](../../runbooks/user-deletion.md).

## Validation and Acceptance

Use disposable PostgreSQL/PostGIS, Mailpit and private local media storage.
Verify purpose-bound reauthentication, status concealment, no duplicate jobs,
active reporter and responder paths, revocation, audit, cleanup and journal
replay. Use shared Android/iOS tests and Docker staff UI tests.

## Risks and Mitigations

Never restore a revoked grant from an old backup. A recovery deployment starts
with SMTP and push disabled. Stop new access as soon as the deletion command
succeeds, and check that late workers cannot recreate private objects.

## Idempotence and Recovery

Consume the proof once and enforce one cleanup job per target. The worker and
journal can resume safely. A confirmation with a lost response cannot require
restoring access or minting replacement tokens.

## Interfaces and Dependencies

OpenAPI deletion challenge, request and job contracts, existing identity, case,
media, audit and operator task APIs. No new SDK or provider credentials.

## Artifacts and Notes

Evidence: `docs/test-evidence/asos-028-deletion.md`.
