# ASOS-040 — Android pilot case journey

Status: Completed

## Purpose / Big Picture

Verify the full local Android pilot journey through Docker HTTPS and the
actual app screens. The reporter publishes, the volunteer accepts and
coordinates, and the reporter records an outcome after release.

## Non-Goals / Out of Scope

Live tailnet or SMTP, real users and cases, external provider keys, store
signing, publication, and changes to role or lifecycle rules.

## Progress

- [x] 2026-12-01: Located the current pilot ingress and debug probe.
- [x] 2026-12-01: Added the opt-in journey and HTTPS retry fixture.
- [x] 2026-12-01: Verified the Android flow, routed responses and database counts.

## Surprises & Discoveries

The existing mobile publication probe drops a committed create receipt.
Ordinary volunteers see standard-urgency dog and cat cases that meet the
ordinary matching rules. The test chooses standard urgency explicitly and
respects the email challenge cooldown on repeated sign-ins.

## Decision Log

- 2026-12-01: Extend the local proxy for the pilot journey. Only committed
  writes carrying the synthetic markers receive a truncated receipt.
- 2026-12-01: Use normal email sign-in and UI navigation for three synthetic
  roles on a dedicated emulator. Retry only through the app's affordances.

## Outcomes & Retrospective

The release probe reached the recorded outcome. Both retries used the app's
controls and stored one record per intended write. An unrelated account and
a released responder saw no protected point or chat. Docker API integration
checks separately verified current participant grants and release revocation.

## Context and Orientation

Use ASOS-037 onboarding, ASOS-038 Android release wiring and ASOS-039
Docker TLS, fixture policy artifacts and the isolated Mailpit listener.

## Architecture

Android uses its pilot release entry point with test-only trust and DNS in
a scratch copy. The fault proxy sits between the rehearsal TLS endpoint
and the existing restricted API ingress. The backend owns state and access.

## Plan of Work

1. Reuse the publication fault proxy and extend it to a synthetic message.
2. Exercise creation, ordinary claim, public visibility, active chat,
   release and closure on the Android emulator.
3. Inspect only aggregate write and lifecycle counts and document the run.

## Concrete Steps

Run an isolated Compose project, activate its synthetic region, prepare
matching test policy versions and install the test APKs on the dedicated
emulator. Run the opt-in instrumentation with Mailpit.

## Validation and Acceptance

- After a lost receipt, creation and message send are retryable and each
  commits one stored record and applicable side effects.
- An ordinary volunteer can claim. The reporter receives the message and
  the unrelated observer has no exact point or chat.
- Release removes the previous responder's protected UI. The reporter
  records a visible closing outcome.
- Default rehearsal ingress and the earlier publication proxy retain
  their existing paths.

## Risks and Mitigations

The proxy is opt-in, attached only to the synthetic network and does not
publish a host port. Persisted and observed data are synthetic. Review
positive TLS separately from normal Android trust. Avoid logging sensitive
values and bodies.

## Idempotence and Recovery

Replay committed create and send receipts through normal app controls.
Check records and applicable events after the run. Use a fresh project and
app data for independent instrumentation runs.

## Interfaces and Dependencies

Android instrumentation, Caddy, Mailpit and PostgreSQL/PostGIS. No
production configuration or external service accounts are required.

## Artifacts and Notes

See the [Android case journey evidence](../../test-evidence/asos-040-android-pilot-case-journey.md).
