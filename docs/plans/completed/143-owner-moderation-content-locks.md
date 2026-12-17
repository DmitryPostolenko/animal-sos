# ExecPlan 143: Media and Messaging own moderation target locks

Status: Completed

## Purpose / Big Picture
Move the existing locked moderation target reads to the modules that own their rows.

## Non-Goals / Out of Scope
No Identity, Delivery, Geo, schema, public API, authorization, behavior, or deploy changes. The initial joined report/content discovery reads remain where they are.

## Progress
- [x] 2026-12-17: Exact #166 baseline selected and disposable paired checks started.
- [x] 2026-12-17: Moved both locks to their owner adapters on the existing Staff transaction.
- [x] 2026-12-17: Paired live checks and focused race passed. Exact stock gate remains a publication prerequisite.

## Surprises & Discoveries
The owner write ports already exist and are bound by Staff to its transaction, so the two locks can use those same narrow bindings.

## Decision Log
- 2026-12-17: Keep both original singleton SQL statements, destination adapters and sequencing explicit. Do not copy policy or join the queries.

## Outcomes & Retrospective
The baseline and candidate each passed the same 28 named live PostGIS tests
and subtests with no skips: access, report Media target, Media moderation and
Staff moderation actions. Existing execution and replay paths cover current
scope and MFA, delayed delivery and late audit rollback for Messages and Media.
Focused native race passed for the architecture and Staff, Media, Messaging and
Moderation modules. The new ownership guard rejected both original lock sites
on the baseline and passed on the candidate.

## Context and Orientation
Staff retains permissions, scope, step-up, receipt and audit. Moderation retains decision policy. Media and Messaging already apply approved changes on the Staff transaction.

## Architecture
Enlarge only the narrow existing Media and Messaging moderation ports to include each owner's locked state. Staff invokes those ports under its existing unit of work.

## Plan of Work
Move the two SQL executors unchanged. Preserve both result shapes and scope handling. Guard ownership and validate the transaction and order.

## Concrete Steps
Move `LockReviewMedia` and `LockMessage` out of Moderation. Update the Staff coordination call sites to the corresponding owner.

## Validation and Acceptance
Compare paired disposable PostGIS report/media/moderation actions and access, focused Go race tests, and exact stock `make pr-check`. Require byte-identical SQL and error/scope/replay semantics.

## Risks and Mitigations
Keep case lock before content lock, then replay, policy, effect, delivery retirement and audit. Reuse the same bound module port for the lock and approved write.

## Idempotence and Recovery
Receipts and existing reply/audit behavior remain unchanged. Revert this code-only change without data migration.

## Interfaces and Dependencies
Staff binds the existing Media and Messaging collaborators on its transaction; only their portable contract types cross the boundary.

## Artifacts and Notes
No external provider, hosted service, deployment or device is used.
