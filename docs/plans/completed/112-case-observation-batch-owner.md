# ExecPlan 112: Bind the case observation deletion to Cases

Status: Completed

## Purpose / Big Picture

Cases supplies its one existing observation DELETE. Erasure retains the
single original batch, transaction and result drain.

## Non-Goals / Out of Scope

No separate SQL execution, new generic batch API, triggers, migrations,
other cleanup operations, workers, providers, deployment or pilot.

## Progress

- [x] 2026-12-15: Verify exact #135 and the existing PostgreSQL witnesses.
- [x] 2026-12-15: Make the owner contribution a sealed infrastructure value.
- [x] 2026-12-15: Verify exact candidate, independent review, and committed gates.

## Surprises & Discoveries

A general batch callback would expose a mutable driver handle and move
unrelated exception use sites. A per-instance sealed single-statement value
lets the existing runner and its original fourth argument stay intact.

## Decision Log

- 2026-12-15: Put the literal in Cases PostgreSQL. Restrict seal access to
  trusted infrastructure and reject missing or different contents before SQL.

## Outcomes & Retrospective

Cases now supplies the original fourth statement, with the same case UUID and batch.

## Context and Orientation

[Batch evidence](../../erasure-observation-batch.md) covers the two existing
transaction boundaries and nearby effects.

## Architecture

The central composition injects one sealed per-instance value into Erasure.
It can only contain the exact legacy statement by SHA-256; an invalid value
fails closed before report redaction. The internal adapter receives its
text only at the guarded slot. It exposes no SQL or driver through a public
application/domain contract.

## Plan of Work

Reuse the current PostGIS witnesses and move only this statement's source.
Pin the real caller chain and batch order, reject alternate sources and
uses, retire only this original exception, and test both routes.

## Concrete Steps

1. Keep one original case UUID and the same runErasure SendBatch and Close.
2. Require the actual Cases producer, protected argument and both callers.
3. Check scope census, negative mutations and original PostgreSQL behavior.
4. Verify full native/race and exact committed gate.

## Validation and Acceptance

Run the exact #135 and candidate case cleanup, retention and recovery
suites, runtime composition smoke, archived API/worker parity and exact
committed make pr-check. Requires independent source signoff.

## Risks and Mitigations

The guard covers the named bounded chain, not arbitrary Go data flow or
all SQL. Read actual AST declarations so a decoy comment can't authorize
a different producer or missing slot. Keep both other debt rows unchanged.

## Idempotence and Recovery

The original savepoint/timeout and retry still run. Ordinary retention
retains its own transaction and no job. No migration or data repair.

## Interfaces and Dependencies

One concrete infrastructure seal; no public application/domain API, driver
or general callback. Cases and Erasure root wiring are the only suppliers
and recipients allowed by the layer restrictions and site guard.

## Artifacts and Notes

Base: 3eafcfeb5324b2a548c379bd3caa351e53a7210e (#135).
The exact statement SHA-256 is 71b7bc259e19b16066acd90734434b224fc28e0efb70bd47a1968b3f4dd94f91.

Exact #135 and candidate passed real Cleanup with both savepoint and
retention faults and Recovery; the exact candidate API/worker were used
in the disposable Staff/web smoke. The original runner and neighboring
batch SQL matched byte-for-byte after substituting the sealed value.
Original table guard reports 27 Rescue and two existing foreign sites;
only the observation exception was retired. The operator signal's
reciprocal inbox registration was not changed. Native and race passed.
The committed gate and production binary parity are local-only checks.
