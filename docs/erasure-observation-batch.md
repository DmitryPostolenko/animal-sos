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
still attributes the literal to Cases. Other eraseCase operations remain unchanged.

## Account cleanup: departing sender's outbox

ExecPlan 114 binds only the third statement in the account batch. The worker
locks the inactive account and exhausts its authored cases before entering
eraseAccount. Journal recovery restores intake and pending work; neither it
nor the ordinary retention sweep directly calls eraseAccount.

Report text and report audit reasons are scrubbed before the batch, using
the account UUID and a NULL case UUID. With that same typed account UUID:

1. Scrub the actor's and affected user/message/staff audit reasons. This
   statement does not look up outbox jobs.
2. Delete inbox rows for the account or its sent message event IDs.
3. Delete outbox jobs for those sent message event IDs. This is not a
   case-wide or event-actor match.
4. Advance the affected chat revisions.
5. Later statements still delete the messages (slot 8), redact case events
   (slot 10), and finish deleting private account data.

The real synthetic witness fails slot 4 only after report and message audit
redaction, inbox deletion, and removal of the departing sender's job.
The other sender's job on the same case and a non-message job for the same
event actor still exist; the target message and event still exist. The
savepoint restores physical rows and tuple versions, while the outer
transaction records the original five-second retry. Retry retains the
redacted event skeleton and third-party case, and leaves the unrelated
job and sender untouched. The original one SendBatch/Close and savepoint
remain; no new operation is added to a public business interface.
