# ASOS-037 — Volunteer onboarding and ordinary claims

Status: Completed

## Purpose / Big Picture

After email verification, a user can request help, offer help or choose both.
A user who completes the basic volunteer area and availability can immediately
accept a matching ordinary case. Manual verification remains the route to
specialized claims. The first device target is the Bulgarian Android pilot.

## Non-Goals / Out of Scope

Hosted deployment, external keys, changes to payment or store configuration,
approved legal text and changes to the existing staff region policy.

## Progress

- [x] 2026-11-30: Confirmed current Git base and isolated the implementation.
- [x] 2026-11-30: Specified and implemented the shared eligibility rules and onboarding API.
- [x] 2026-11-30: Connected registration, profile editing and case access in the Android app.
- [x] 2026-11-30: Verified Android registration, ordinary claim and the
  persisted assignment with an unreviewed volunteer.
- [x] 2026-11-30: Passed local regressions and recorded acceptance evidence.

## Surprises & Discoveries

All reads, claims, notification candidates and active grants consume the same
PostGIS matching view. Existing profiles require an approved area and capability.

## Decision Log

- 2026-11-30: Keep stored usage intent independent of verified capabilities.
  Enrolling only grants the ordinary eligibility path. The backend owns the
  allowlist and uses the existing matching and assignment transaction.
- 2026-11-30: Start the ordinary trial with listed dog/cat cases marked
  standard and categorized as illness or injury with no high-risk or unknown
  observations. The existing staff-reviewed capability mapping continues to
  govern the verified path. Unknown animal types remain unmatched.
- 2026-11-30: Store enrollment on the existing responder profile. Preserve the
  working area when requesting specialized review. Staff suspension and account
  moderation remain authoritative. Changing to Request help pauses future
  matches while retaining an existing assignment.

## Outcomes & Retrospective

The local Android API 36 flow reached a committed ordinary assignment.
Docker verified the specialist approval, private access and contention paths.
The iOS simulator build and shared tests passed. Hosted and store acceptance
retain their separate gates.

## Context and Orientation

Extends ASOS-009, ASOS-017, ASOS-018 and ASOS-024. Relevant requirements are
specification sections 3, 4 and 6 and AC-07 through AC-10 and AC-26. Code lives
in backend/internal/identity, responders and cases, backend/db, contracts,
and the shared Compose auth and responder screens.

## Architecture

The authenticated, replayable enrollment write updates account intent and
a basic responder profile in one transaction. The existing account lock
serializes claims with changes. Existing accounts and clients can still sign in
and use the original verification path without selecting an intent.
Keep case projections and access grants separate from the public map.

## Plan of Work

1. Add the migration, onboarding contract, profile projection and common
   eligibility predicate.
2. Reuse the existing case edit guard and assignment revocation checks against
   the updated match. Retain assignment and outbox transaction boundaries.
3. Add the onboarding and settings UI, enabling eligible reads for ordinary
   volunteers and retaining the specialist review flow.
4. Cover fresh enrollment, failures, legacy profiles and concurrency in tests.

## Concrete Steps

Run the backend tests, integration suite, contract validation and SQL binding
check in Docker. Run Android host checks and exercise the onboarding on a local
emulator against a disposable Docker environment. Only use synthetic data.

## Validation and Acceptance

- Email verification, three choices and recoverable area validation.
- Ordinary claim succeeds immediately, while the same account is denied a
  specialized case until staff approves the required capability and area.
- Notifications and eligible list use the same match as claim authorization.
- Protected location/chat remain restricted before assignment. Version and
  idempotency behavior and one-winner concurrency stay enforced.
- Pausing keeps current coordination. Updated case risk, a block, or
  suspension cannot silently leave an incompatible assignment active.
- Existing verified and pending application data keep their privileges.

## Risks and Mitigations

Client-supplied fields never grant approved capabilities. Only server-defined
ordinary classifications qualify. Keep eligibility changes, event and outbox
updates in the same transaction and retain current region limits.

## Idempotence and Recovery

Use the existing responder request ledger for a lost onboarding response.
Keep version fencing, unique active assignment and replay projection in place.

## Interfaces and Dependencies

Planned: POST /v1/me/pilot-onboarding, usage_intent in the private account
profile, ordinary_access in the private responder profile, migration 0023,
and regenerated SQL bindings. No external services are required for validation.

## Artifacts and Notes

[Local acceptance evidence](../../test-evidence/asos-037-volunteer-onboarding.md).
