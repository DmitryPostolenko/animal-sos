# ExecPlan 113: Bind the case outbox deletion to Cases

Status: Completed

## Purpose / Big Picture

Cases supplies the existing deletion of outbox jobs attached to one case.

## Non-Goals / Out of Scope

No separate execution, new transaction, schema, retention policy, account
erasure change, deploy, provider or pilot.

## Progress

- [x] 2026-12-16: Characterize canonical main on disposable PostgreSQL.
- [x] 2026-12-16: Bind the exact statement to Cases and retire only its old exception.
- [x] 2026-12-16: Verify native, race, real candidate and immutable runtime evidence.

## Surprises & Discoveries

The first audit statement relies on job references still existing. Deleting
before the audit would leave job-target audit reasons unchanged.

## Decision Log

- 2026-12-16: Preserve the fixed second slot and use the same narrow
  infrastructure sealing approach as ExecPlan 112.

## Outcomes & Retrospective

Cases supplies only the original case outbox DELETE in slot 2. Canonical
and candidate real PostGIS both showed report/audit scrub before slot 2,
the exact target job absent before slot 3, and the old slot-5 fault restoring
every captured physical tuple including xmin. Both routes retried successfully.
Cleanup retained one failed attempt and its original five-second retry;
retention left no intake job. The redacted event skeleton and unrelated case
remained as before.

## Context and Orientation

[Existing batch proof](../../erasure-observation-batch.md) describes Cleanup
and retention. Base #136 is 904c8c0223ee999d644bb396dcdb9fbcaf341d5b.

## Architecture

Reuse the same immutable composition-and-runner shape established in #136.
Validate the contribution before report redaction. Both callers use the
existing single SendBatch with the same typed UUID and full result drain.

## Plan of Work

Prove the ordering in the original database transaction. Transfer only the
existing second literal to the Cases adapter and extend the bounded AST gate.

## Concrete Steps

1. Observe real audit/outbox/inbox sequence and forced rollback in both paths.
2. Pin the owner, seal, ordinal and composition, including negative mutations.
3. Retire one exception; keep account erasure and the last exception unchanged.

## Validation and Acceptance

Exact baseline and candidate Cleanup/Prune and Recovery, disposable
Staff/Web composition smoke, native/race, immutable archive byte parity,
independent source review and exact committed make pr-check.

## Risks and Mitigations

Check actual AST declarations including binding and reject alternate/missing
references. No claim of general SQL or dynamic source analysis.

## Idempotence and Recovery

Preserve savepoint failure and existing outer retry; retention creates no job.

## Interfaces and Dependencies

The seal is restricted infrastructure assembly, not a public domain/application
interface, driver or arbitrary batch callback.

## Artifacts and Notes

Canonical tree d33d4e7e4d65a8e92134fe013903f6ffe3bd7358. The Cases literal
has raw SHA-256 a034a3be635acb795fbd0d174b1ed72b0553b42cc5efdde95683984a045867ec.
Replacing only the new seal access and restoring the literal reconstructs
the entire original cleanup_sql.go byte-for-byte. The guard measured 28
Rescue sites and one foreign site (the unchanged eraseAccount exception).
The operator signal reciprocal registration was not changed.

On Go 1.27.3/macOS arm64, native (66 tested packages) and focused race
passed. Exact base and candidate ran local PostGIS Cleanup (savepoint and
Prune) and Recovery. Exact Linux arm64 API and worker mounts were read-only
in the real disposable Staff/Web run. All data and credentials were synthetic;
storage and push providers were off. Archive parity and the exact committed
make pr-check are local delivery gates; no hosted or release evidence is claimed.
