# ExecPlan 142: Media owns the Staff grant target read

Status: Completed

## Purpose / Big Picture
Move the existing locked target selector to Rescue.Media without changing grant or stream behavior.

## Non-Goals / Out of Scope
No schema, SQL text, storage, authorization, HTTP, deployment or other workflow changes.

## Progress
- [x] 2026-12-17: Verified base #165 and started baseline Compose checks.
- [x] 2026-12-17: Moved the byte-identical selector and verified unchanged Staff call paths and transaction binding.
- [x] 2026-12-17: Paired live suites and focused native race checks passed. The exact stock gate is a separate publication prerequisite.

## Surprises & Discoveries
The same selector is already used during issue, consume and the final post-read audit check.

## Decision Log
- 2026-12-17: Keep the original joint statement and move its executor, not its policy, lock shape or transaction boundary.

## Outcomes & Retrospective
The original 1,060-byte scoped statement is owned by Media, preserving its
transaction and all call sites. In separate local Compose stacks, the baseline
and candidate each passed the same 11 named tests and subtests from
`TestMediaAccessIntegration`, `TestModerationMediaIntegration` and
`TestReportMediaTargetIntegration`, with no skips. This covers scoped access,
short grant lifetime, one-time streaming, actual-read audit, immediate media
revocation and late audit rollback. The source guard rejected the old Staff
adapter and passed on the candidate. A native race run of architecture, Staff
and Media passed, including explicit same-transaction and denial/error forwarding.

## Context and Orientation
Staff retains sessions, roles, step-up, grant records and audit. Media owns rendition and lifecycle selection for existing media.

## Architecture
Add a narrow Media contract, a PG adapter on the caller's transaction, and bind it in API wiring.

## Plan of Work
Move the selector and typed input/output; guard SQL ownership and same-transaction forwarding.

## Concrete Steps
Move `staff/infrastructure/postgres/media.go` target method only. Pass the original `pgx.Tx` through Staff's existing Unit; keep the use case's three call sites.

## Validation and Acceptance
Compare live media access/moderation/report target checks before and after against disposable Compose. Run focused race tests and stock `make pr-check`. Require byte-identical statement and original context, arguments, lock membership and scope.

## Risks and Mitigations
Keep case/media/upload locks together; never replace the final live reread with a cached result.

## Idempotence and Recovery
Grant/token and error semantics are unchanged. Revert the code-only change without migration.

## Interfaces and Dependencies
Portable Staff and Media depend on a narrow Media-owned grant target reader; only wiring passes `pgx.Tx`.

## Artifacts and Notes
No external provider, hosted service, deployment or device is used.
