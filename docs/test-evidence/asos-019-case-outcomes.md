# ASOS-019 — Case outcomes and coordination

Date: 2026-11-24. Base: 8011474. Server validation used disposable Docker
Compose with synthetic PostgreSQL, PostGIS and Mailpit data.

## Backend and staff console

- `make test-backend lint sqlc-check contract-check admin-check` passed.
  Contract validation checked 115 operations, 66 fixtures and 44 inline
  examples. The staff console passed typecheck, production build and eight tests.
- `make test-integration` passed the full suite, including previous authentication,
  regional coverage, case views, responder verification and concurrent claims.
- The lifecycle integration covers reporter completion and cancellation of open
  cases, assignee progress and completion, and a review receipt for an assigned
  cancellation or terminal reopen request. Queueing a review leaves the case
  version and assignment intact. Milestones are unique per assignment and type.
- Completion ends the active grant and records a concrete outcome. For seven
  days the closing assignee may see the summary and one safe closing event,
  subject to the current session and block policy. A former released assignee
  has no such grant. The original completion replay fails after reopening.
  The accepted list pages current assignments and permitted terminal summaries
  together. Regression checks cover the closed-field allowlist, block and expiry
  filtering, and cursor scope.
- Staff checks cover regional access and current MFA, explicit replacement with
  two assignment-linked events and no intermediate dispatch, reopening and
  version checks on both sides of a duplicate merge. Merge retains both
  histories. An injected target outbox failure rolls back both sides.

The first lifecycle probe exposed a reopening test assertion that counted the
staff-only request event and the actual reopening as one write. The revised
test checks them separately. The full suite also reached the shared IP send
quota during the final synthetic responder checks. The test script uses a
separate 120-send budget for the disposable case phase and preserves the
default budget in the authentication checks.

## Mobile

- `make mobile-check` passed 72 Android host tests, runtime dependency locks,
  debug assembly and lint. Lint retained baseline warnings and reported available
  dependency updates for unchanged settings.
- `make ios-check` passed the unsigned simulator build and 76 tests on iOS
  27.2. Kotlin/Native reported nonfatal debug-symbol linker warnings.
- Shared tests cover expected version headers, safe and private history parsing,
  receipt retry and removal of private fields after closure. The reporter detail
  retains the completion note, clears it when refreshed after reopening, and
  rejects the private payload on the anonymous path.

## Source checks

- `make secret-check dependency-check` passed locally in Docker. Gitleaks found
  no leaks in the source snapshot. Trivy reported no high or critical findings
  across the five dependency manifests and lockfiles.

## Operating limits

All inputs were synthetic and external provider keys were unnecessary. Manual
native UI interaction and physical-device checks have separate evidence.
Messaging, media and notification delivery are separate milestones.
