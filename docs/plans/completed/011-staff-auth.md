# ASOS-010 Staff sessions and regional access

Status: Completed

## Purpose / Big Picture

Allow authorized staff to sign in to the local admin shell and verify that
permissions and audit records reflect current server state.

## Non-Goals / Out of Scope

Case queues, media moderation, production provisioning and external delivery
are separate tasks. Bootstrap runs only against synthetic local data here.

## Progress

- [x] 2026-11-07 Confirmed ASOS-009 is in main.
- [x] 2026-11-07 Implemented bootstrap, staff auth, access and audit.
- [x] 2026-11-07 Wired the same-origin admin shell.
- [x] 2026-11-07 Verified the Docker, mobile regression and Chromium scenarios.

## Surprises & Discoveries

ASOS-009 provides PostgreSQL identity data, Mailpit delivery and rate limiting.
The admin shell currently exposes only development status.

## Decision Log

- Use TOTP and hashed one-time recovery codes. Keep the enrollment secret
  encrypted at rest and show it only on first enrollment.
- Bootstrap the first global role with an explicit operator CLI command.
- Keep staff authorization, sessions and CSRF separate from mobile sessions.
- Use a separate email challenge purpose and reuse existing send and attempt limits.
- Bind the local admin origin to localhost and the configured admin port.
- Record a server-defined operational reason for staff role changes to keep
  free text and private data out of the audit projection.

## Outcomes & Retrospective

The local staff shell supports Mailpit email sign-in, TOTP enrollment, session
restore, audit and logout. The isolated API checks verified scoped grants,
step-up, role replay, revocation, cookie security and audit privacy.

## Context and Orientation

Depends on ASOS-009. Implements the staff foundation for AC-26 and AC-34.
The API contract is in contracts/openapi.yaml.

## Architecture

Staff login uses a limited pending cookie until MFA succeeds. Full staff
authorization uses live role and region grants, same-origin CSRF protection
and fresh MFA for critical operations. Record access and privileged writes
with sanitized audit metadata.

## Plan of Work

Implement transactional staff identity and role operations, a local
bootstrap command, and the protected admin sign-in and audit screens.

## Concrete Steps

Apply migration 0003, bootstrap a synthetic admin, retrieve a real Mailpit
code, enroll a test factor, and verify cookies, scope, revocation and audit
through the Docker stack.

## Validation and Acceptance

Exercise pre-MFA denial, one-time use, CSRF rejection, step-up, regional
scope, revocation and logout. Check the admin build and local browser flow.

## Risks and Mitigations

Store only hashes of challenge and session credentials. Protect TOTP secrets
with a separate local key. Never log auth values or private audit content.

## Idempotence and Recovery

Bootstrap is serialized and one-time. Recheck grants on each request and
commit state changes and audit together. Expire pending and full sessions.

## Interfaces and Dependencies

Go/Gin, PostgreSQL, Mailpit, OpenAPI and the React admin shell.

## Artifacts and Notes

Record results in docs/test-evidence/asos-010-staff-auth.md.
