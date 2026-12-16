# Moderation notice projection: joint statement registration

| Binding | Exact SQL source | Ownership | Disposition |
| --- | --- | --- | --- |
| Delivery worker through job.Outbox.Moderation | notifications/internal/infrastructure/postgres/outbox.go, Queue.Moderation | Moderation owns notice intent, pending lock and delivered marker. Delivery owns inbox representation and polling. | One joint PostgreSQL statement; characterize only in ExecPlan 117. |

Raw SQL SHA-256:
22dea1f28effba287d1c5f8ae1cb958dc08798958ebc7a3086ea95d07ed41b9e.
The bounded registration checks actual function declarations and this worker
route; it does not count global table writes and does not replace the Rescue
guard or the operator-signal reciprocal agreement.

## Current behavior

- The configured Delivery worker invokes the projection after the ordinary
  case-notification pass. The use case passes the same 16-row batch limit.
  Either successful full pass immediately requests another loop; otherwise
  the worker waits on its existing one-second ticker or cancellation.
- One Pool.Exec materializes pending rows: active-account join, delivered
  marker NULL, order by created_at then UUID, limit, lock notices only
  (FOR UPDATE OF n SKIP LOCKED). The ordering governs the rows selected,
  not the physical order of inbox writes. Recipient activity is a snapshot
  filter, not an account lock or a fresh authorization check: in the real
  probe an account suspension committed after selection but before INSERT.
  The already selected intent still materialized physically, while the
  next poll skipped a different pending intent for the suspended account.
  This is not evidence that an inactive client can read that inbox row.
- Each INSERT copies notice ID as event ID, recipient, and original
  created_at. Report intent yields report_reply with report ID and
  report_reply_key only; an account intent yields account_warning with
  account_warning_key only. Both have NULL case and assignment IDs and
  default in_app channel. No report reason is copied.
- The unique event/recipient/channel conflict preserves the original inbox
  tuple and read state. The final UPDATE still marks every selected intent
  delivered using clock_timestamp(), independent of whether the INSERT
  created a row. The returned count is markers advanced, not new inbox
  rows; locked, inactive and already-delivered intents are not selected.
- A real deferred constraint trigger observed the completed marker and
  physical inbox row before failing the implicit transaction. The original
  pending tuple and xmin survived; inbox presence rolled back. Retry
  delivered once. This does not assume sibling writable CTEs can observe
  one another with ordinary table reads or promise physical write order.
- A deferred trigger paused one real poll before commit by holding a
  synthetic advisory gate. PostgreSQL reported the actual blocking PID and
  statement. A separate poll skipped the first locked 16, delivered the
  next 16 among 34 ordered intents, and exposed none of the uncommitted
  first batch. The first committed 16 and the next regular poll drained
  two. No fixed sleep establishes the result.

## A later ownership seam, not approved by this registration

Keep one named joint execution. A possible infrastructure-only composition
has Moderation supply the fixed pending/lock and delivered-marker
legs and Delivery supply the exact inbox INSERT. Pin actual typed source
binding and one byte-identical assembled statement before replacing the
current registration; keep cadence, retry/cancellation and result meanings
with Delivery. Do not transfer the whole SQL to one context, expose a
generic SQL or driver port, or change lock order/snapshot semantics: separate
commands can race on selection, marker updates, recipient status and inbox
conflicts. Physical privacy/access policy is a separate decision. No
separate databases, provider behavior or pilot readiness is implied.
