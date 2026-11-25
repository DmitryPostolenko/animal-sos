# ASOS-023 — Device bindings, push delivery and routing

Status: Completed for local integration. Depends on ASOS-005, ASOS-021 and ASOS-022.

## Purpose / Big Picture

Bind a device only through its current authenticated installation. Send safe
push data from the persisted inbox and reauthorize navigation on the client.

## Non-Goals / Out of Scope

Provider credentials, signed devices and real external notifications require
separate pilot authorization and evidence. Operator escalations belong to ASOS-024.

## Progress

- [x] 2026-11-25: Confirmed device and notification contracts and provider boundaries.
- [x] 2026-11-25: Implemented encrypted bindings, rotation, logout revocation and cleanup.
- [x] 2026-11-25: Connected safe delivery, platform callbacks and authenticated deep links.
- [x] 2026-11-25: Verified with Docker, the development transport and both mobile toolchains.

## Surprises & Discoveries

The native push adapters already check configuration presence. Session families
carry the installation ID used to authorize registration. The Compose lint analyzer
crashed on a local test factory. Moving the factory to file scope preserves coverage
and keeps the detector enabled.

## Decision Log

- 2026-11-25: Use a separate infrastructure key to seal provider tokens.
  Queue an independent push delivery from each committed in-app notification.
- 2026-11-25: Put only display-safe data and IDs in push. Resolve the tapped
  notification through the current user's authorized inbox.
- 2026-11-25: Use the Firebase HTTP v1 endpoint with Google OAuth application
  credentials. The Go OAuth module provides authenticated requests. The
  recording transport exercises delivery locally without provider credentials.

## Outcomes & Retrospective

Docker passed with PostGIS, Mailpit and the recording transport. Android and
iOS shared and native simulator checks passed without provider credentials.
Signed devices and configured delivery remain open pilot acceptance checks.

## Context and Orientation

See specification §6.2–3 and §14, AC-16/17/35, OpenAPI device and notification
routes, and the P0 native push evidence.

## Architecture

A device binding belongs to an account, session family and installation.
A token rotation advances its revision. The worker rechecks the current
binding, recipient preference, message TTL and notification case grant before
calling the selected transport outside a database transaction.

## Plan of Work

1. Add binding and push lease storage, API routes and session cleanup.
2. Add the development and FCM transports and fenced delivery attempts.
3. Wire platform permission, token callbacks and safe mobile notification routing.
4. Verify revocation, stale ownership and delivery paths locally.

## Concrete Steps

Apply migration 0014, regenerate SQLC and run existing Docker and mobile
commands. Keep provider credentials outside local builds and test fixtures.

## Validation and Acceptance

- Docker verifies installation mismatch, repeated registration, token rotation,
  logout and provider rejection, safe payload, expiry and stale grant checks.
- Local Android and iOS checks cover registration, link parsing and routing.
- Signed-device testing covers configured FCM/APNs and permission states when
  its separate pilot inputs are available.

## Risks and Mitigations

An in-flight push may arrive after a grant changes. The payload stays safe and
opening it fetches the current grant. Network acceptance is distinct from
reading the inbox entry.

## Idempotence and Recovery

Keep one binding per account and installation. Lease tokens and the binding
revision protect updates by stale workers. Keep in-app notifications available
when push retries or fails.

## Interfaces and Dependencies

`POST /devices`, `DELETE /devices/{id}`, the in-app inbox and Firebase Cloud
Messaging. Docker uses a named development transport and synthetic tokens.

## Artifacts and Notes

Local evidence: `docs/test-evidence/asos-023-device-push.md`.
