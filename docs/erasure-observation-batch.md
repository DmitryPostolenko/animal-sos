# Case erasure outbox and observation deletions: batch boundary evidence

ExecPlans 112 and 113 move the fourth and second statement sources to Cases, respectively. Both cleanup and retention
invoke [eraseCase](../backend/internal/modules/deletion/internal/infrastructure/postgres/cleanup_sql.go).
The exact observation deletion is `DELETE FROM public.case_response_observations WHERE case_id=$1`.

## Statement positions

The report-redaction CTE executes first, before the batch, in the same
caller transaction. It uses an invalid account UUID (SQL NULL) and the
case UUID, so it selects case-related reports and scrubs report audit reasons.

The original `runErasure` queues each statement with the same original case
UUID as its only argument, in this order, and performs one SendBatch followed
by Close to consume its results:

| Ordinal | Effect |
| --- | --- |
| 1 | Scrub case, message, media, task and job audit reasons, while links still exist. |
| 2 | Delete this case's outbox jobs through its event IDs. |
| 3 | Delete this case's inbox rows. |
| 4 | Delete this case's response observation. |
| 5 | Delete this case's follow rows. |
| 6–9 | Delete transition/review requests, idempotency records and case observations. |
| 10–12 | Delete case messages, private details and exact locations. |
| 13–14 | Expedite media cleanup and delete case uploads. |
| 15–16 | Redact ended assignments and case event private fields. |
| 17 | Mark the surviving case as erased, clear notes/digest/related case and advance chat revision. |

The trigger in the disposable test is a scoped BEFORE DELETE at ordinal 5,
not a sibling CTE read. It sees the assigned transaction ID, report/audit
redaction, absent target jobs and observation, and original event/private
detail skeleton before the later statements. A nontransactional counter and
distinct SQLSTATE identify that boundary. The cross-session physical
snapshot after failure includes original tuple versions. The test does
not infer any of those writes from an API visibility projection.

Scoped BEFORE DELETE triggers also observe ordinals 2 and 3. The outbox
trigger sees both audit reasons and the report already redacted with its exact
job/event still present. The inbox trigger sees the job already absent but
the original case event, observation and follow still present. The shared
nontransactional sequence checks the order, then the existing ordinal-five
fault tests full rollback. The Cleanup fixture adds one synthetic inbox row
after normal intake because intake already purges the original inbox.

## Existing transaction boundaries

- **Cleanup:** lock one due requested/processing/failed job using FOR UPDATE
  SKIP LOCKED. Enter a savepoint and SET LOCAL lock_timeout to 2s and
  statement_timeout to 5s. Lock/check the marked case before the erase. After
  a forced late statement failure the savepoint restores the case, prior
  audit/report data and its observation, task, follow, event and outbox.
  The outer transaction still commits the job's failed status, attempt and
  retry. First retry delay is five seconds; the schedule is capped at
  3,600 seconds and attempts avoid integer overflow. Once the fixture makes
  that job due, retry removes the observation/follow/jobs, keeps the
  redacted case and event skeleton, and completes with one failed attempt.
- **Retention:** PruneCase selects one closed case, at least 90 days old and
  not yet erased, with FOR UPDATE SKIP LOCKED. The same batch runs in one
  ordinary transaction, without cleanup SET LOCAL limits or a deletion
  job. Failure restores all observed physical rows and creates no retry
  receipt. The enclosing PruneRetention separately prunes eligible audit
  history first; that standalone pruning is not claimed to roll back with
  PruneCase. The test audit rows are recent and reach the batch scrub.
  Retention processes at most 16 eligible cases per sweep. The successful
  retry redacts only the target; the unrelated case's row versions match.

## Ownership handoff and constraints

Cases owns the exact case-only statements in its PostgreSQL adapter.
App composition passes the two independently sealed values to one Erasure service, with no
general statement, batch or transaction injection. Erasure reads the
validated statements only at ordinals two and four. One SendBatch and result drain,
preceding report scrub and existing caller transaction are unchanged. Preserve the job lock, savepoint/local
timeouts and durable retry separately from ordinary retention's rollback.
No public application or domain contract exposes SQL or a driver. The
bounded gate requires the Cases producer and actual constructor binding,
one validated accessor in the original slot, both cleanup/prune paths
and the original batch shape. It rejects missing, moved, duplicate or
extra statements and wrong contributors. Existing static SQL scanner
still attributes the literal to Cases. Other eraseCase/eraseAccount
operations and ownership exceptions remain unchanged.
