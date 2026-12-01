# ASOS-039 — Private Android pilot ingress and policy export

Status: Completed

## Purpose / Big Picture

Ship loopback-only Docker ingress targets for private TLS termination, and
rehearse them locally with Android, PostgreSQL/PostGIS, Mailpit and synthetic
policy editions. Export the approved policy format and check API revisions.

## Non-Goals / Out of Scope

Tailnet creation or access changes, public TLS issuance, remote deployment,
approved legal copy, real provider keys, signing for distribution and Play.

## Progress

- [x] 2026-12-01: Verified the current main and isolated the change.
- [x] 2026-12-01: Implemented ingress, policy export and the local rehearsal.
- [x] 2026-12-01: Validated Docker routes, TLS, policy revisions and Android publication.

## Surprises & Discoveries

The existing Caddy routing already excludes admin API paths from the API host.
Its public certificate listener needs distinct loopback targets for Serve.

## Decision Log

- 2026-12-01: Keep TLS termination at Serve for the private deployment. Use
  the production Caddy routes at separate API and operator ports. Rehearse
  the same routes through a separate loopback proxy with a synthetic CA.
- 2026-12-01: Read the three versioned sections in each approved language
  edition. Fail export on unresolved placeholders or inconsistent revisions.

## Outcomes & Retrospective

The rehearsal validated the two loopback destinations, distinct routes,
policy-version checks, default Android trust and publication through TLS.
An owner-approved host and tailnet access remain inputs for live deployment.

## Context and Orientation

Follow ASOS-038 and the local Android acceptance in ASOS-034. The existing
production and dev Compose files are retained. The private ingress overlay
uses the existing Caddyfile and binds separate ports to host loopback.

## Architecture

Serve terminates HTTPS. Caddy restricts the API listener to mobile routes
and exposes an independent operator listener. PostGIS and API containers
stay behind the proxy. Rehearsal TLS and Mailpit use synthetic local data.
The policy exporter writes the existing Android build directory structure
and checks all three revisions against public API configuration.

## Plan of Work

1. Configure the private ingress and local rehearsal overlays.
2. Add policy export and revision verification.
3. Exercise the routes and the Android flow and document the run.

## Concrete Steps

Use an isolated Compose project and portable test inputs. Build the Android
artifact with the exported fixtures. Use a test-only certificate and DNS
override for the positive emulator probe.

## Validation and Acceptance

Verify effective production bindings, HTTPS with and without local trust,
blocked tester routes, operator route, policy export and revision mismatch,
Android email sign-in and case publication, and secret and diff checks.

## Risks and Mitigations

Restrict tester and operator reachability separately at the tailnet. Do not
trust peer-supplied forwarding headers. TLS fixtures and Mailpit are local
and do not form part of the deployed ingress. Keep production policy text
and access changes under owner control.

## Idempotence and Recovery

Use separate Compose project names for rehearsal and deployment. Export to
a new directory and publish it only after validating all editions.

## Interfaces and Dependencies

Docker Compose, Caddy, Python 3 and the existing Android release build.
A tailnet, owner access, chosen host and configured email remain required
for live acceptance.

## Artifacts and Notes

[Private pilot runbook](../../runbooks/private-pilot.md)
· [Local validation](../../test-evidence/asos-039-private-pilot-ingress.md)
