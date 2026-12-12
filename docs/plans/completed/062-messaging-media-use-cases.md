# ASOS-065 — Messaging and media

Status: Completed

## Purpose / Big Picture

Give messaging ownership of participant history, staff reads and message writes. Separate media upload, private reads, deletion, image processing and retention from HTTP and database code.

## Non-Goals / Out of Scope

Preserve product behavior, access policy, wire contracts, database schema and
mobile clients. No hosted jobs, external keys or delivery to real providers.

## Progress

- [x] 2026-12-12 — Check the starting revision, constraints and verification scope.
- [x] 2026-12-12 — Move both capabilities behind typed contracts and preserve access checks, replay, storage safety and background work.
- [x] 2026-12-12 — Validate the result and record evidence.

## Surprises & Discoveries

Messages are persisted by the cases HTTP receiver. Staff reads use a database client directly. Media exposes 22 driver row results and a single package handles the HTTP API, storage, database and job execution.

The local HTTPS object gateway was another transport. Its signed upload and download operations now have independent tests. Losing a processing lease after retention updates needs a rollback even when another worker may safely continue.

## Decision Log

2026-12-12 — Bind message reads to the existing staff audit transaction and mobile writes to the current account and case lock. Keep storage implementations private and use a narrow staff reader. Keep authorized staff grant orchestration with staff until ASOS-067.

## Outcomes & Retrospective

The [operation map](../../backend-operation-map.md#messaging) covers seven API routes, a staff history operation, three worker operations and two local object endpoints. All 40 media SQL statements matched the starting revision. The PostgreSQL adapter now returns typed results instead of 22 public row results. Docker tests, dependency guards, lint, race detection, and OpenAPI passed. The full Compose run passed 45 top-level tests without skips. After separating the development object gateway, all 18 media checks passed again, including libvips, HTTPS upload, private access, moderation and the worker. The private storage protocol used a local test server. No external storage or device was used.

## Context and Orientation

Depends on ASOS-064. See [architecture](../../standards/architecture.md)
and [testing](../../standards/testing.md). Move backend/internal/messaging and media under backend/internal/modules. Remove the message routes from the legacy cases package and update composition, local test targets and documentation.

## Architecture

Commands and queries own transactional work and consume typed ports. Bind protected read operations to an active grant. Separate queue leases and completion from external storage or processor calls. Preserve immutable object paths, retry fencing, expiry, stream scope and signed URL lifetimes.

## Plan of Work

Extract message history, send and replay. Separate media access and upload, object adapters and worker completion. Update the operation map with independent tests for each entry. Run protected API, staff and worker scenarios in disposable Docker projects.

## Concrete Steps

From the repository root, use Docker for backend tools and run
`make backend-lint test-backend test-backend-race contract-check` and `scripts/ci-integration.sh`.

## Validation and Acceptance

Exercise current grants, moderation, scoped pagination, replay and limits. Test upload quota, immutable completion, revoked streams, failure, retry, cleanup and deletion in Docker. Verify zero raw driver results at both module boundaries.

## Risks and Mitigations

A stale grant can disclose private data. Preserve request digests, cursor bindings and lock order. Check stream permissions after reading and use only synthetic data in the local storage tests.

## Idempotence and Recovery

Repeat checks in disposable containers. Revert this change as a unit. No data conversion is required.

## Interfaces and Dependencies

Keep the existing Go module, PostgreSQL/PostGIS and the local Docker toolchain.

## Artifacts and Notes

Use synthetic data only. Keep generated evidence and local credentials out of version control.
