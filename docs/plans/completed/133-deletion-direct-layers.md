# ExecPlan 133: Give Erasure direct layers and explicit PostgreSQL wiring

Status: Completed

## Purpose / Big Picture

Remove Deletion's extra internal tree while preserving the Erasure
journal, proof/intake routes, cleanup worker, and recovery behavior.

## Non-Goals / Out of Scope

No SQL, schema, cryptography, policy, cleanup order, API or deployment
changes. No pilot, real deletion, real object archive or provider activity.

## Progress

- [x] 2026-12-16: Locate the Erasure bindings, checkpoint format and SQL pins.
- [x] 2026-12-16: Move all layers and retain exact transaction/statement pins.
- [x] 2026-12-16: Verify the checkpoint and live recovery and API parity.

## Surprises & Discoveries

A signed checkpoint's JSON names and order are persisted and authenticated.
Two registration gates pin the PostgreSQL constructor and exact joint
Rescue.Media and Erasure batch statement pathnames.

## Decision Log

- 2026-12-16: Keep the original constructor and all transaction-bound
  functions intact in PostgreSQL wiring. Keep the driver-free HTTP
  assembly over the existing proof and confirmation ports. Isolate only
  the authenticated checkpoint encoding in a private pure format package.

## Outcomes & Retrospective

Deletion now has direct layers and a driver-free HTTP entry. The original
PostgreSQL constructor and all journal, queue and transaction binders are
unchanged. Three legacy module internals remain out of scope.

## Context and Orientation

Baseline eeedadb (PR #156), ADR 0014, the Erasure TrackMedia and observation/
outbox batch boundaries. Staff and Identity keep their own responsibilities
and original caller transactions.

## Architecture

Direct domain, application, transport and infrastructure beside contract.
PostgreSQL wiring binds the authoritative queue and transaction participants.
The application owns the journal semantics and the versioned checkpoint
format without depending on PostgreSQL or journal files.

## Plan of Work

Observe the original synthetic restore and HTTP/worker behavior. Capture
checkpoint bytes from the baseline. Move the capability and update only
path-based pins, import boundaries and relevant fixture commands.

## Concrete Steps

Run focused Go/architecture/race tests. Run journal replay, cleanup and
media concurrency tests, plus API/Staff/worker checks on local PostGIS.
Verify the recovery drill's fixture path. Run make pr-check on the exact
committed candidate.

## Validation and Acceptance

Original checkpoint, record and wire bytes stay valid. The same locks,
statement order, receipts, rollback and scoped binding hold. Reject sibling
imports of concrete stores and untrusted access to either sealed contribution.

## Risks and Mitigations

Do not rewrite pinned functions, alter SHA pins, or use production journals.
Test with synthetic records and isolated volumes and databases.

## Idempotence and Recovery

A previous checkpoint and journal remain valid after upgrading or
reverting. Existing cleanup/replay continues exactly once where promised.

## Interfaces and Dependencies

Keep the existing proof, transaction, archive, queue and contribution
types. No new library or storage runtime.

## Artifacts and Notes

Use only disposable local Compose resources and test records. Exact commit
check and PR review are separate merge gates.
