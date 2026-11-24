# ASOS-017 — Responder profile and manual verification

Status: Completed. Date: 2026-11-24.

## Purpose / Big Picture

Let an active user submit a responder application and let authorized staff
verify it manually. Only a currently eligible responder can see the
pre-acceptance case projection. Covers US-04 and the ASOS-017 portions of
AC-08 and AC-26.

## Non-Goals / Out of Scope

Assignments, claim and release, notification delivery, media, management of
user blocks, and organization-level access have separate milestones.

## Progress

- [x] 2026-11-24: Verified the merged base and read the API and scope rules.
- [x] 2026-11-24: Implemented applications, proposals, staff review and eligible reads.
- [x] 2026-11-24: Connected staff and mobile workflows. The admin build and six
  tests, Android build and 61 host tests, iOS build and 65 simulator tests passed.
- [x] 2026-11-24: Passed the final Docker integration suite with current staff
  scope, concurrent decisions, suspension and reapplication.

## Surprises & Discoveries

The staff console already supports scoped sessions, fresh MFA and auditing.
The public API already separates public and reporter case projections.

## Decision Log

- 2026-11-24: Store approved and proposed areas separately; approval locks
  the latest proposal and binds its exact ID. Derive the account badge from
  verification and keep availability and approved capabilities independent.
- 2026-11-24: Match listed open cases privately against the approved area.
  Ordinary dog and cat cases require basic assistance. Bird, wild mammal and
  reptile cases require wildlife handling. Matching uses these categories.
  Display geography derived from the public point only.
- 2026-11-24: Keep the verification contact in the own and explicitly
  audited staff projections. Verify organization and capability information
  separately from an asserted organization name.

## Outcomes & Retrospective

The Docker suite verifies an application and scoped moderator decision,
recovery from ambiguous results, safe projections, contact auditing and
access revocation. The mobile profile uses a manually entered fixed area.

## Context and Orientation

Mobile accounts use Mailpit and bearer sessions in development. The staff
console uses scoped MFA sessions, CSRF and step-up. PostGIS applies current
regional coverage and policy.

## Architecture

Persist a responder profile, review history and expiring replay records.
Restrict app writes to owned profile fields. Staff writes validate active
scope, self-review, the decision and approved capabilities. Matching derives
from the current server state.

## Plan of Work

Implement the schema and API, then integrate the mobile application/settings
and staff review UI. Verify current eligibility and data projections over
real HTTP, PostgreSQL/PostGIS and Mailpit.

## Concrete Steps

- Add migration 0008 and generated query bindings.
- Submit applications and replace proposals with idempotent mobile writes.
- Add staff queue, scoped detail, audited contact access and decisions.
- Add the eligible case list and pre-acceptance case detail.
- Exercise concurrent edits and decisions, visibility and pause behavior.

## Validation and Acceptance

Run contract, SQL generation, lint, backend and integration checks in Docker.
Run staff build/tests and mobile host and simulator checks. Record the exact
scope of observed verification.

## Risks and Mitigations

Recheck staff scope and step-up before replay. Recheck the case region and
approved area for every eligible read. Separate sensitive contact and matching
geometry from the public case projection and audit payloads.

## Idempotence and Recovery

Bind command keys to actor, operation, target and normalized input. Staff
decisions replay by immutable review reference. Pending proposal replacement
creates a new ID; an old approval request conflicts.

## Interfaces and Dependencies

Use /responders/application, /me/responder-profile, /responder/cases, /cases/{id},
and /admin/responders routes. ASOS-009, ASOS-010, ASOS-012 and ASOS-014 supply
sessions, staff access, coverage and case projections.

## Artifacts and Notes

Verification details: docs/test-evidence/asos-017-responder-verification.md.
