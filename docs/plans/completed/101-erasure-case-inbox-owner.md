# ExecPlan 101: Route case inbox erasure to Delivery

Status: Completed

## Purpose / Big Picture

Delivery owns removing case-linked inbox entries during Erasure intake. The
existing PostgreSQL cascade still removes outbound push jobs for those
entries. This does not disable a push installation or touch unrelated inbox
entries.

## Non-Goals / Out of Scope

Do not move account-wide inbox clearance or cleanup SQL. Do not change push
lease, provider, targeting or device policy, other writers, workflow ordering,
schema, API, deployment, or ASOS-078/079.

## Progress

- [x] 2026-12-15: Verify and isolate #124.
- [x] 2026-12-15: Characterize the actual inbox and push cascade before the file boundary.
- [x] 2026-12-15: Transfer the same scoped DELETE and retain the four Rescue debt rows.
- [x] 2026-12-15: Verify exact committed checks.

## Surprises & Discoveries

A hidden case makes the push target unavailable independently of deleting a
push job. A nil target alone cannot establish the physical cascade. The
rollback test must first claim a real push lease and inspect both rows.

## Decision Log

- 2026-12-15: Bind a narrow Delivery case-inbox command inside the existing
  Erasure unit. Preserve SQL and ordering after media and before Cases job
  retirement. Do not add a push-specific UPDATE, manual cascade or provider
  call.

## Outcomes & Retrospective

Delivery owns the unchanged, case-scoped inbox DELETE in the original
Erasure transaction. The existing FK removes that inbox entry's leased
push job and leaves other inbox and device rows intact. The writer guard
remains at 25 Rescue sites and four registered foreign sites.

## Context and Orientation

[ADR 0014](../../adr/0014-backend-context-boundaries.md) assigns the inbox
and outbound push jobs to Delivery. The existing outbound push FK cascades
from the in-app notification. Staff, account intake and serializable ledger
recovery share the Erasure store binding.

## Architecture

Remove only inbox rows with the given case ID in the original intake
transaction. Scope is the case, not the account or the recipient. Leave the
case and its original leases to the Cases port as before.

## Plan of Work

Use the real Staff request and a provider-free, installed synthetic device
to claim a real outbound push job. Characterize the late journal rollback
and success on #124, then add the Delivery adapter and rerun the same tests.

## Concrete Steps

1. Put the real push lease, its inbox row and unaffected other-case and
   same-recipient case-less rows in the Staff fixture. Fault the database
   journal INSERT only after the actual inbox/push rows are gone and the
   Cases leases are retired. Check that rollback restores the complete
   lease, device/token material and target and writes no journal file.
2. Retry the same authorized request. Verify physical row absence and one
   record. A late UNREGISTERED completion must not detach the device.
   Cover authored-case intake and serializable recovery through their
   separate real suites.
3. Move the exact one-line DELETE into the original bound Delivery port.
   Keep account inbox clearance, case/account cleanup and all four writer
   guard exceptions unchanged. Run native, race and committed checks.

## Validation and Acceptance

Verified on macOS arm64, Go 1.27.3 and disposable PostGIS 18/3.6:

- Exact #124 with only characterization and the candidate passed
  `TestStaffDeletionIntegration` using the exact read-only Linux API and
  worker. A registered synthetic device had a real delivered inbox and
  outbound push lease obtained through `Queue.ClaimPush`, without calling
  any provider. At the late database journal fault, the exact inbox and
  its push job were physically absent and the Cases jobs were fenced.
  The 503 restored full inbox, lease, active device and current target.
  The scratch read-only key verified the original synthetic token could
  still be decrypted, and the journal mount had no new record.
- Same-key retry physically removed the inbox and dependent job and
  wrote one journal record. Replay and late `UNREGISTERED` completion did
  not detach the device, recreate either row, or change the original
  case-less inbox/push sibling on that same device or the other-case inbox.
  This is physical row evidence, not an inference from a nil push target.
- `TestDeletionCleanupIntegration` verified account intake clears the
  authored case's notice for a different recipient while preserving their
  case-less notice. `TestReplayRestoredSnapshot` did the same by case in
  serializable recovery. Scratch database and journal mounts are not a
  crash or host-restart durability test.
- Native `GOTOOLCHAIN=go1.27.3 GOPROXY=off go test -count=1 ./...`
  passed all 65 tested packages. Targeted architecture, app, Delivery,
  Erasure and unit-of-work race checks passed. The raw DELETE is unchanged
  and the account inbox clear, cleanup, Cases code and guards are identical
  to #124. Push providers, production deployment and pilot were off.

Committed `make pr-check` passed on `39b5fca`: migrations, backend lint and
tests, the 119-operation OpenAPI contract, generated SQL/admin wire parity,
and 44 admin tests. The final commit only moves and completes this plan and
runs the same exact-head gate.

## Risks and Mitigations

Changing the scope would erase unrelated notices or leave leased push work
behind. Completing an old lease after cascade deletion must still be a
no-op. Preserve the FK, existing staff locks/receipt/audit, and the external
journal file order. Use synthetic accounts and a read-only check mount.

## Idempotence and Recovery

No data migration. Same-key replay and existing recovery behavior remain
unchanged. A source revert requires no repair.

## Interfaces and Dependencies

One narrow Delivery contract bound to Erasure's existing transaction.
No new database or external dependency.

## Artifacts and Notes

Verified base: `bc99cc4b21eac667ecd4e46497186e6ea94814f5` (#124).
