# Stalled sweep characterization

This is current behavior, not an approved ownership move or a storage split.

## Selection and times

[LockStalledCases](../backend/db/queries/case_response.sql) runs one selection
in the original Delivery `Queue.Work` transaction. It picks accepted or
in-progress, non-hidden cases with a current assignment, an enabled region,
and an active reporter. Restricted visibility is not excluded by this
selector. It does not query candidate availability, a dispatch job, nor a
recipient inbox. A stalled task for the current case, generation and
activity version suppresses selection even after resolution; older versions
or generations do not.

The cutoff uses PostgreSQL `statement_timestamp()` and `<=`, with the
configured urgent threshold for literal `urgent` and standard for everything
else. The runtime config is minute-granular. The adapter passes the windows
as milliseconds; the application derives the task due from the selected
`updated_at` plus its duration, not the current wall clock. The test uses
nondefault windows of 19 and 71 minutes with database-anchored ages on both sides without assuming it
can hold a separate query at an exact statement-time equality.

The order is ascending activity timestamp then UUID, with limit 16.
The selection is `FOR UPDATE OF c SKIP LOCKED FOR SHARE OF r, reporter SKIP LOCKED`.
The real fixture holds each of these three kinds of target row locks in an
independent transaction while the worker completes. It establishes that
each target is skipped and becomes eligible when released; it does not
assert the executor's acquisition order inside the statement or that a
skipped row cannot leave an earlier rowmark held temporarily.

## Effects and rollback

[Outbox.Process](../backend/internal/modules/notifications/internal/application/job/outbox.go)
handles inbox leases first, then joins the sweep error unless its context
was canceled. [Outbox.Stalled](../backend/internal/modules/notifications/internal/application/job/response.go)
uses its own five-second context and one original transaction. It iterates
the selected rows and records the existing [reciprocal signal](operator-signal-handoff.md).
The selector's order and writes are not independent transactions. A stalled
task uses the locked case's current generation/version and adds a staff
event; the conditional inbox write does not run for `stalled`. There is no
sweep lease or acknowledgement, no extra notification job, and no worker
lease retry/backoff for a sweep failure. A later invocation can retry it.

In the [real batch fault](../backend/internal/integration/stalled_sweep_test.go),
a trigger in the second signal sees the first signal's previously completed
statement (physical task and staff event, no inbox) before rejecting it.
The whole sweep rolls back. An unmodified repeat can record both once. This
does not assume sibling writes within one CTE are visible by reading tables
within that same statement. A separate preexisting legitimate API scenario
still demonstrates that renewed assignment activity resolves an old task.

## Possible subsequent boundary

A narrowly typed Cases operation could own the selector and ordered signal
application in the existing callback transaction, receiving only the two
windows and the bound. Delivery would keep polling cadence, the timeout and
joining the error after inbox processing. A design would have to preserve the
one query, clock units, rowmarks, cutoff and order, existing signal CTE,
all-or-nothing batch, and exact result/error contract. Do not add a second
snapshot, relock cases, treat the sweep as an inbox job, expose the SQL driver
through a business interface, or infer independent databases.
