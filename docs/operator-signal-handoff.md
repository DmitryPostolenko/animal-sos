# Operator signal ownership: evidence and proposed next step

ExecPlan 109 characterized the original Delivery adapter. ExecPlan 110
implements the first option below: Rescue owns the call, the single
[RecordOperatorSignal](../backend/db/queries/case_response.sql) is byte
unchanged, and its conditional inbox leg is covered by the exact
[reciprocal agreement](../backend/internal/architecture/testdata/operator-signal-reciprocity.md).
Other [registered Rescue debt](../backend/internal/architecture/testdata/rescue-write-exceptions.md)
remains unchanged.

## Existing boundary

The deadline worker's Deliver path locks the case for update and region for
share, then the exact job under the current status/token/expiry fence. The
response workflow may already skip handling when a signal exists. In the
paused-candidate case it writes the response observation before the signal
and acknowledges the exact lease afterward. Failure inside the transaction
rolls both back. The independent stalled scan locks case and region/reporter
as its original selection specifies, derives the key from assignment activity
version and calls the same Signal port. It does not have a response job to
observe or acknowledge.

The query inserts a uniquely keyed task, feeds its RETURNING row into the
case event and conditionally feeds the resulting event ID into the reporter
inbox. Task and event use the same statement clock; only no_candidates and
no_response create an inbox row. Stalled creates the task and a staff event.
No independent downstream insert runs when the task conflicts. Inbox errors
abort the original unit of work, including any preceding observation.

## What the concurrent probes prove

- Same-job Deliver: two separate database sessions use the same valid token
  as a duplicate invocation. The first transaction pauses after the signal
  before its real acknowledgement. PostgreSQL reports the second waiting
  on the Case lock statement with the first PID as blocker. No uncommitted
  job or observation state leaks. One commits; the waiter rechecks its
  now-spent fence. An actually expired token and then its replaced token
  cannot write; the retried lease counts the original claim attempt.
- Same-key Signal: two independent real Work transactions call Signal
  directly, without Deliver's case/job path. PostgreSQL reports the
  competing INSERT waiting on the first transaction. The winning task
  deadline, event and recipient row are the only ones committed. Neither
  direct call observes or acknowledges a job. This proves the actual same-key
  conflict, not that two valid production workers can both cross the fence.
- The full late-inbox rollback, caller-specific stalled output, and
  after-fence task conflict are characterized separately by ExecPlan 108.

## Options considered in ExecPlan 109

1. **Recommend a Rescue-led, single atomic statement with explicit Delivery
   participation.** Keep the statement together, at the same caller sites and
   in the same existing transaction. Give callers a narrow typed signal command
   accepting case ID, signal kind and due time. The contract exposes neither
   SQL nor a driver transaction. Central database wiring selects the adapter.
   The inbox branch should remain an explicitly agreed, narrowly registered
   cross-owner write, scoped to this exact statement, table and conditional
   recipient behavior; it must not become a general Rescue inbox API. The
   current Delivery-to-Rescue task exception can be retired only when the
   sole caller is actually moved and the replacement debt is recorded.
2. **Keep the registered mixed statement at its present adapter.** If no
   approved mechanism exists for scoped Delivery participation, this is safer
   than forcing a split. The current atomic behavior stays intact and the
   debt remains visible.
3. **Do not split it into sequential statements by default.** They could
   share a transaction and preserve rollback, yet change statement snapshot,
   statement clock and visibility of sibling writes. Passing an event
   ID between Go calls or emitting later does not establish equivalence.
   A future split needs its own accepted behavior and evidence.

This transfer preserves both caller sites, ordering and actual locks;
the original single-statement snapshot and statement timestamp; the full
conflict key and suppression of dependent outputs; one correct reporter inbox
or none for stalled; rollback at inbox failure; original observation,
acknowledgement and expiry/replay behavior. Repeat the exact-source
characterization, including both real PostgreSQL blocking witnesses. No
migration, out-of-process transport, or inbox ownership reassignment follows
from this note. Other registered foreign writes remain outside this proposal.
