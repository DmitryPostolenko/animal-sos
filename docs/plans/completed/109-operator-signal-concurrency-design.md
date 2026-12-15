# ExecPlan 109: Prove operator-signal contention and record the handoff design

Status: Completed

## Purpose / Big Picture

Separate the real worker's fenced serialization from PostgreSQL's fallback
unique-key behavior before considering a change of owner. This plan changes
only tests and design documentation.

## Non-Goals / Out of Scope

No runtime move, new port, separate write, generated SQL, migration, ownership
ledger change, provider, pilot, deployment or approved redesign.

## Progress

- [x] 2026-12-15: Verify and isolate exact #132.
- [x] 2026-12-15: Verify real baseline, candidate and exact committed local gate.

## Surprises & Discoveries

Delivery locks the case before reading the exact job, and an existing
signal can suppress work at that fence. The raw transactional Signal
adapter can reach a same-key INSERT conflict independently, but that is
not an independently claimed simultaneous post-fence lease in production.

## Decision Log

- 2026-12-15: Keep the statement as-is. Record a future Rescue-led atomic
  statement as the preferred option to review, not an implementation decision.

## Outcomes & Retrospective

Both actual contention witnesses passed. Existing owners and production paths remain.

## Context and Orientation

[ADR 0014](../../adr/0014-backend-context-boundaries.md) assigns case
response to Rescue and the private inbox to Delivery.
[ExecPlan 108](108-operator-signal-statement-proof.md)
characterizes the late inbox fault, actual unique conflict and stalled
signals without moving the query.

## Architecture

See the [operator signal handoff notes](../../operator-signal-handoff.md)
for both callers, the observed lock boundary and future options.

## Plan of Work

Use independent PostgreSQL sessions for actual Deliver and actual
Signal through the current Work binder. Keep all production code intact.

## Concrete Steps

1. Expire and reclaim the real response lease; verify an expired/replaced token is inert.
2. Hold acknowledgement after the first job reaches it. Identify the second
   Deliver waiting on the Case statement with pg_blocking_pids.
3. Invoke Signal in two real Work transactions without claiming a second
   production lease. Observe the losing statement blocked on the winner.
4. Confirm exactly one result, the original first deadline, and untouched
   observation/ack state on the direct adapter path.
5. Check the exact local commit and archived test binaries.

## Validation and Acceptance

Run OperatorResponse and Notification on exact #132 and the candidate
with real disposable PostGIS, plus native Go, focused race and make pr-check.
The PID observations and barriers are bounded; a delay alone does not pass.

## Risks and Mitigations

Do not conflate repeated Deliver with two current lease claims. Do not
synthesize bypassed verification in a production path. Use exact physical
rows, hard context deadlines and a safe waiter/holder release.

## Idempotence and Recovery

The second worker cannot advance the observation or acknowledge again;
the second statement at the internal adapter preserves the first signal.
No data or deployment change is needed to revert this test slice.

## Interfaces and Dependencies

No new production interfaces. The probe calls the current typed transaction
callback, not raw SQL or a fabricated second production lease.

## Artifacts and Notes

Base: 97a0364068701dfdf7d89de18b1b27d1b88950aa (#132).

OperatorResponse and Notification passed on exact #132 and the candidate
in separate disposable PostGIS environments. Both database blocking
witnesses observed distinct PIDs and the expected waiting SQL. The first
worker committed one real observation, operator signal and acknowledgement;
the duplicate valid invocation serialized at the case lock and expired,
replaced and spent tokens could not mutate the result. The independent
Signal Work calls proved a real same-key contention point and preserved
the winning due time, task/event clock and reporter identity without
touching the outbox lease or observation. This proof does not claim
multiple current workers can bypass the normal case fence.

Native Go and focused race passed. The final commit keeps unchanged
production/SQL/schema/ledger and is verified by the exact committed gate
and byte parity with both synthetic PostGIS stacks.
