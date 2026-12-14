# ASOS-077 — Applied migration integrity and delivery backlog

Status: Completed

## Purpose / Big Picture

Detect changes to recorded applied SQL before mutating a database. Give staff
a scoped view of overdue delivery work that cannot make the API stop serving.

## Non-Goals / Out of Scope

No changes to readiness policy, queue retry policy, credentials, production
configuration, actual providers, release artifacts, or the pilot environment.
No claim that previously untracked migration bytes have been proven.

## Progress

- [x] (2026-12-14) Verified ASOS-076 is merged at `3bc1915a877a0ba87f556496eab49bbcc2a1baba`.
- [x] (2026-12-14) Verified immutable applied bytes and explicit legacy classification.
- [x] (2026-12-14) Verified the scoped staff backlog summary and advisory UI.
- [x] (2026-12-14) Passed isolated adoption, replay, rollback, delay and access checks.

## Surprises & Discoveries

The old ledger records only a version and timestamp. The API readiness probe
reports reachability, but the existing staff summary does not distinguish
scheduled notification work from overdue notification delivery.

## Decision Log

- (2026-12-14) Keep `/readyz` unchanged. A queue warning does not imply API
  unavailability, and the actual pilot has not validated queue thresholds.
- (2026-12-14) Do not derive a legacy baseline from the current migration files.
  Recording a new digest at apply time does not verify historical changes.

## Outcomes & Retrospective

Source snapshot `b665944903ebe854757b84af425cd081fec8ee34` passed
`make pr-check`, ShellCheck and secret scanning: PostgreSQL verified all 23
file digests, Go lint found no issues, OpenAPI checked 119 operations, sqlc
bindings matched, and 44 admin tests passed. The full local integration
harness passed 46 top-level cases and 11 actual OpenAPI responses, including
both notification warning boundaries, delayed and active leases, restricted
regions, grant revocation, and unchanged readiness while delivery is delayed.

The isolated recovery drill also passed PostgreSQL restore, revocation replay,
cleanup, and readiness. It rejected wider access with incomplete journal
evidence, wrong digests and an incorrect decryption key. The integration and
restore harnesses used disposable explicit subnets only because Docker's
default address pool was exhausted. No test used real providers, physical
devices, release credentials, or production. These observations do not
establish pilot thresholds or real delivery.

## Context and Orientation

`infra/scripts/migrate.sql` runs in a psql transaction under an advisory lock.
Dev Compose, production Compose, the check harness and the restore drill mount
the same runner. The read-only Staff Operations summary lives in
`backend/internal/modules/staff`; the notifications module owns its queue data.
The gateway does not expose `/healthz` or `/readyz` publicly.

## Architecture

Use the existing migration lock and transaction for both digest verification and
ledger writes. Store no deployment credentials or SQL content in the ledger.
Keep queue measurement under the notifications module and authorization under
the staff module. Reuse the existing Staff Operations response and audit path.

## Plan of Work

1. Verify available recorded migration hashes before applying pending files.
   Ensure a changed tracked migration or missing recorded version is rejected
   with no partial changes. Leave an explicit signal for legacy entries.
2. Measure due delivery depth and age under the same access scope with one
   server-side cutoff. Define explicit warning boundaries as advisory only.
3. Update API contracts, operator display and runbook to distinguish reachability,
   overdue delivery, failure, and future work. Record unvalidated pilot gates.
4. Execute the migration and server checks before handing off this plan.

## Concrete Steps

In an isolated checkout, run the existing compilation and local PR checks
(`make pr-check`, `make secret-check`, `git diff --check`). Use only synthetic
data. Inspect the migration and API contracts, then run the applicable local
integration tests against a temporary Compose project.

## Validation and Acceptance

- Fresh SQL records its digest, replay preserves the schema and ledger, and a
  changed previously recorded file blocks all pending changes.
- Legacy rows remain distinguishable from verified rows. A failing migration
  rolls back together with the ledger change.
- Future, terminal and work under an active lease are not counted as due
  delivery; expired leases count when eligible for pickup. Test boundary comparisons and regional isolation.
- The same API readiness cases continue returning the same status; queue
  diagnostics remain scoped to authorized staff. No production validation.

## Risks and Mitigations

Never present legacy checksums as evidence of history. Any authoritative
baseline must be tied to independently verified release artifacts. Evaluate
warning thresholds under the approved pilot profile before changing readiness.

## Idempotence and Recovery

PostgreSQL owns rollback and lock lifetime. On digest mismatch, stop and
confirm known deployed artifacts rather than repair the ledger or replay files
by hand. A warning is observational and does not requeue or mutate work.

## Interfaces and Dependencies

PostgreSQL and psql in the existing migration image; Staff Operations summary
and current admin authorization. No provider or release dependency for local
evidence. ASOS-078 and ASOS-079 are separate release and device work.

## Artifacts and Notes

See [ADR 0012](../../adr/0012-migration-integrity-and-delivery-health.md),
[deployment](../../runbooks/deployment.md) and [provider failure](../../runbooks/provider-failure.md).
