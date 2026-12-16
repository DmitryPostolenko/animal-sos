# ExecPlan 132: Give Notifications direct layers and explicit PostgreSQL wiring

Status: Completed

## Purpose / Big Picture

Remove Notifications' extra internal tree without changing the Inbox or
Delivery behavior. Keep the existing Rescue and Moderation handoffs.

## Non-Goals / Out of Scope

No SQL, schema, API, feature, delivery policy, scheduling or deployment
changes. Do not move additional ownership or use a real push provider.

## Progress

- [x] 2026-12-16: Locate the bounds, persisted cursor format and exact pins.
- [x] 2026-12-16: Move all layers and enforce the adapter and seal boundaries.
- [x] 2026-12-16: Compare live worker/API behavior and verify existing cursors.

## Surprises & Discoveries

The inbox cursor JSON tags live in the application type. Registration
checks pin exact worker, moderation and Rescue declarations by path.

## Decision Log

- 2026-12-16: Move HTTP serialization into transport and retain the
  original cursor wire format in its codec. Reuse existing work units
  and typed queue contracts. Move the existing worker adapter assembly
  intact and keep the sealed projection imports narrow.

## Outcomes & Retrospective

Notifications now has direct layers and a driver-free mobile root. The
existing worker assembly and Staff, Erasure, Rescue and Moderation
transaction participants are unchanged. Four legacy module internals
remain outside this plan.

## Context and Orientation

Baseline a44a047 (PR #155), ADR 0014, the Rescue response/lease work and
the joint Moderation notice projection. Staff and Erasure bind their
original typed operations on the caller's transaction.

## Architecture

Direct application, domain, transport and infrastructure beside contract.
The mobile root composes existing use cases without PostgreSQL. Concrete
wiring binds stores, queue/provider selection and background worker.

## Plan of Work

Observe the existing API and worker routes. Capture a historical cursor
with synthetic key and data. Move the complete capability; update guard
paths, role links and inventories, leaving pins and statement bytes intact.

## Concrete Steps

Run focused Go and architecture tests, race checks, and synthetic PostGIS
Inbox/device/worker suites. Compare original code bodies and cursor format.
Run make pr-check on the exact committed candidate.

## Validation and Acceptance

Unchanged cache policy, inbox fields, cursor scope and issuing format,
device bindings, worker cadence, notice seals, claim/fence behavior,
and conditional read/acknowledgment. Reject misplaced packages and
cross-module access to concrete adapters.

## Risks and Mitigations

Exercise old and new cursor bytes. Maintain exact trust allowlist and
registration pins. Test actual worker delivery without external sends.

## Idempotence and Recovery

Previously opened inbox pages remain valid. Reverting requires no data
migration and must not duplicate an inbox entry or notice delivery.

## Interfaces and Dependencies

Keep existing application work, provider, and queue operations. No new
library, generic repository or runtime configuration switch.

## Artifacts and Notes

On macOS arm64 with Go 1.27.3, app, architecture, Notifications and Erasure
package tests passed with and without the race detector. The driver-free
Notifications root has 329 transitive dependencies and no database
packages. The checked import inventory still has 122 edges. A separate
snapshot rejected an extra nested internal, pgx or the Moderation seal in
core, and a Staff import of the concrete Notifications adapter.

The [cursor fixture](../../../backend/internal/modules/notifications/infrastructure/cursor/testdata/v1-inbox-cursor.json)
was produced by the exact baseline with synthetic data. The new codec
reads that token and emits the exact original JSON and framing. In a
separate shared PostGIS stack, old and new API binaries alternated through
three inbox pages using each other's cursors, in both directions.

The baseline and candidate passed the same 87 tests/subtests with no skips
across TestModerationProjectionIntegration, TestDeletionReadProjections,
TestNotificationIntegration, TestOperatorResponseIntegration,
TestReportModerationIntegration, TestDevicePushIntegration and
TestNotificationWorkerCompose. These cover recipient and case fences,
lease and notice atomicity, scoped replies, synthetic device bindings and
actual worker polling. The same PostgreSQL statements, source pins,
wire contracts, transaction binders and worker bodies are preserved.
No external push provider or release environment was used. Exact commit
check and PR review are separate merge gates.
