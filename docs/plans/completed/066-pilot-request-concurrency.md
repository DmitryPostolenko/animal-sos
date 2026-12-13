# ASOS-069 — Keep pilot requests independent under slow I/O

Status: Completed

## Purpose / Big Picture

A slow photo request must neither stall unrelated authenticated work nor lose a successful response to a shorter server deadline. Pending inbox work must keep its attempts until a worker is available. This is the first reliability milestone after ASOS-068, covering specification sections 6, 8 and 9 and the existing pilot photo and notification flows.

## Non-Goals / Out of Scope

No new permissions, schema, HTTP payload, provider, production deployment or release. Keep Actions manual. Preserve the existing cold-start and pending-message policies.

## Progress

- [x] 2026-12-13 — Confirmed whole-request serialization, conflicting timeouts and advance leasing on main at 2b5ebfb.
- [x] 2026-12-13 — Implemented session coordination, bounded media I/O and just-in-time claims.
- [x] 2026-12-13 — Verified the mobile host suite, native compilation, Go race checks and proxy response path.
- [x] 2026-12-13 — Verified failure, concurrency and recovery with disposable PostGIS, Mailpit and private media services.

## Surprises & Discoveries

The shared client also limits JSON requests to 15 seconds. Deletion acceptance currently relies on the lock around the request. The ingress also waited only 10 seconds for headers. A delayed challenge can arrive while a second refresh is in progress, so the client must join that rotation before retrying.

## Decision Log

2026-12-13 — Keep completion synchronous to preserve the existing replay and immutable object contract. Isolate request I/O from session coordination. Keep one serial inbox consumer and claim only when ready.

## Outcomes & Retrospective

Independent downloads and session rotation passed the shared host tests. A deliberately slow immutable copy returned 202 on the first attempt. The second worker could claim waiting work without spending an attempt on it in advance. All 45 top-level Docker tests passed. Physical-device and live provider evidence remain separate.

## Context and Orientation

Start at mobile/composeApp SessionRepository and HttpPhotoApi, backend/internal/platform/server.go, the media transport and notifications/internal/application/job/outbox.go. The pilot proxies and HTTP engines are part of the response path.

## Architecture

Use session identity independent of token rotation. Reject stale results and errors, share refresh and preserve the pending refresh key. Keep access checks before and after private I/O. Retain transactional inbox acknowledgement, bounded retries and stalled-case evaluation.

## Plan of Work

1. Reproduce a paused transfer, overlapping 401s, deletion and account replacement with deterministic host tests.
2. Bound photo I/O through the client, proxy and server, then exercise delayed storage beyond five seconds over real HTTP.
3. Lease one inbox job at a time. Exercise a full batch, concurrent workers, expiry, retry and cancellation.

## Concrete Steps

Run scripts/with-mobile-env.sh mobile/gradlew -p mobile :composeApp:testAndroidHostTest :androidApp:assembleDebug. Use make backend-lint test-backend test-backend-race contract-check, the Docker integration suite in scripts/ci-integration.sh, git diff --check and make secret-check.

## Validation and Acceptance

Independent work starts before a transfer ends. Concurrent challenges share refresh and a previous session cannot affect its replacement. A delayed completion returns the original success. Waiting jobs do not consume attempts, and genuine expired leases remain recoverable.

## Risks and Mitigations

Account changes during I/O must fail closed. Preserve cancellation and distinguish challenge failure from a terminal session. Bound slow clients and keep lease ownership checks on completion.

## Idempotence and Recovery

Re-run with synthetic accounts and disposable Compose projects. Reuse the existing upload and refresh identities after ambiguous delivery. Roll back the application binaries together without a data migration.

## Interfaces and Dependencies

ASOS-065 through ASOS-068. No external keys. Keep the media endpoints and response statuses, database constraints, assignment access rules and event/outbox transaction unchanged.

## Artifacts and Notes

[Local checks and limits](../../test-evidence/asos-069-request-concurrency.md).
