# ExecPlan 127: Give Rescue conversations direct, driver-free layers

Status: Completed

## Purpose / Big Picture

Remove Messaging's second internal directory and allow its read and write
operations to be assembled without a database driver. Keep the existing
Rescue-owned chat behavior, both audiences and the transaction boundary.

## Non-Goals / Out of Scope

No other capability moves. No SQL, schema, cache, provider, API, policy,
deployment, pilot, data migration or database topology changes. Do not
change who authorizes history, who locks the Case or what a cursor means.

## Progress

- [x] 2026-12-16: Check canonical #150 and ADR 0014's open layout requirement.
- [x] 2026-12-16: Capture configured chat behavior and legacy cursor encoding.
- [x] 2026-12-16: Move all Messaging layers, enforce ownership and prove parity.

## Surprises & Discoveries

The old module guard requires the extra directory, while the target forbids
it. Two JSON tags in the application are cursor persistence, not HTTP DTOs;
the codec must preserve the format after the move. The previous lint profile
selected only two direct owners by name. Discover both valid application
layouts to keep the same independent coverage after this and future moves.

## Decision Log

- 2026-12-16: Migrate one whole Rescue capability. Reuse its consumer-owned
  Work, Store and Reader ports. Keep the approved single PostgreSQL runtime;
  storage composition belongs in wiring/postgres, not in application or domain.

## Outcomes & Retrospective

Messaging now has direct layers and a portable constructor. Rescue uses its
PostgreSQL assembly; Staff, moderation and erasure keep their original
transaction binders. Eight legacy module directories and the app workload
adapter still have nested internal. No separate storage or cache is claimed.

## Context and Orientation

Baseline f867c94 (#150), ADRs 0013 and 0014, and ExecPlan 119. Rescue wires
conversations; Staff still checks scope and audits; Erasure still owns intake.
No additional ASOS feature, real provider or external access is needed.

## Architecture

Under backend/internal/modules/messaging, place domain, application, transport
and infrastructure directly beside contract. Keep driver binding in the
wiring/postgres package. Rescue may import only that assembly, not adapters.
Keep the existing transaction-bound history, moderation and erasure helpers.

## Plan of Work

Reproduce the existing API behavior, test the old cursor payload, then
replace the legacy package guard with a direct ownership rule and negative
fixtures. Move the capability and update the import inventory and links.

## Concrete Steps

Run the repository's case-publication-test service against isolated API,
Staff web, PostGIS and Mailpit containers. Use Go package tests for the
Messaging ports, cursor format, ownership and route inventory. Check the
committed snapshot using make pr-check before review.

## Validation and Acceptance

Require unchanged participant and Staff history, retry, case lock and late
rollback behavior, cursor compatibility across the move, replaceable
driver-free ports, and rejection of nested and foreign implementations.
No skipped live suite counts as proof. Exact-head PR checks and Codex
Review are separate merge gates.

## Risks and Mitigations

Require production import-graph checks, not just package names. Keep the
same keys, grant checks, lock order, statement snapshot and transaction.

## Idempotence and Recovery

Replays stay scoped and writes stay atomic. Revert the change without
migrating state or invalidating issued cursors.

## Interfaces and Dependencies

Keep the existing account and Case lock binders and the same consumer
interfaces. No new dependencies, runtime switches or cache.

## Artifacts and Notes

On macOS arm64, Go 1.27.3: affected package tests and focused race tests
passed, including a driver-free HTTP exercise and both directions of cursor
compatibility. The direct-layer guard failed on #150 as expected, then passed.
The import ledger still has 121 edges. The lint selector retained the same
28 application packages modulo the move. The operation check with measured
coverage passed for 113 routes and 158 application entry points.

The original and candidate backend snapshots both passed TestCaseMessagesIntegration,
TestBlockPairIntegration, TestModerationActionsIntegration and
TestStaffDeletionIntegration on isolated Compose API, PostGIS and Mailpit.
This covered the original Case lock, replay, outbox failure, scoped Staff
audit failure, message sanctions, grant revocation and erasure cursor
invalidation. No pilot, external delivery or alternate database was tested.
The committed make pr-check and PR review remain separate delivery gates.
