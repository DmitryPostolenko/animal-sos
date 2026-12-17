# ExecPlan 144: Identity owns the moderation account lock

Status: Completed

## Purpose / Big Picture
Move the existing locked moderation account summary to its owner in Participants.Identity.

## Non-Goals / Out of Scope
No report/content, Delivery, Geo, schema, public API or deployment changes. Keep the existing joined regional selection and other read-only Moderation projections.

## Progress
- [x] 2026-12-17: Exact reviewed #143 source selected provisionally and baseline checks started.
- [x] 2026-12-17: Moved the byte-identical statement and retained the Staff transaction and sequence.
- [x] 2026-12-17: Paired runtime and native race passed. Canonical parent verification and its exact stock gate are separate publication prerequisites.

## Surprises & Discoveries
Staff already binds the Identity writer to the same transaction. The new read can use the same narrow binding.

## Decision Log
- 2026-12-17: Preserve the original lock, statement, params and result bytes. Transfer no other query or Staff decision.

## Outcomes & Retrospective
Identity now owns the original 120-byte account lock. The provisional base
and candidate each passed the same 18 named local PostGIS StaffAuth and
ModerationActions checks, with no skips. This covers last-admin protection,
current scope, authorized replay, and late account audit rollback of session,
chat and assignment. Focused native race passed for architecture and the Staff,
Identity and Moderation modules. The lock ownership test rejected the old
Moderation adapter and passed with the Identity adapter. The Staff call trace
checks account lock then current scope before the admin guard and replay.

## Context and Orientation
Staff owns role serialization, scope, step-up, receipt and audit. Identity owns account rows and status writes. Rescue coordinates assignments on suspension.

## Architecture
Route the locked summary through the existing transaction-bound Identity account moderation port; it does not authorize or commit.

## Plan of Work
Move the query, scanner and portable result to Identity. Strengthen ownership and Staff sequence tests.

## Concrete Steps
Move `LockModerationAccount` unchanged into Identity's existing transaction adapter. Staff calls it at the same location; `AccountRegion` remains in the current projection.

## Validation and Acceptance
Run paired local PostGIS Staff auth and moderation actions, focused native race, byte-level guard, and exact stock gate based on merged #167.

## Risks and Mitigations
Keep role lock, authorization, account lock, region, last-admin guard, replay, Rescue coordination, Identity write and receipt/audit order. Do not query or lock anything earlier to accelerate replay.

## Idempotence and Recovery
No persisted digest or schema change; original denial, replay and rollback rules hold. Revert code only if necessary.

## Interfaces and Dependencies
Extend the existing portable Identity account status port with its locked account summary; use caller transaction unchanged.

## Artifacts and Notes
No external provider, hosted service, deployment or device is used.
