# Erasure intake: TrackMedia ownership boundary

## Exact registered mixed site

| Binding | Statement source | Writes | Disposition |
| --- | --- | --- | --- |
| Erasure PostgreSQL Store.TrackMedia, original intake transaction, one Exec | backend/internal/modules/deletion/infrastructure/postgres/request_sql.go, trackObjects | Erasure: INSERT deletion_job_objects. Rescue.Media: UPDATE media_object_cleanup. | Joint. Erasure supplies the tracked-key INSERT; Rescue.Media supplies the exact registry UPDATE leg. |

The Erasure adapter concatenates its fixed prefix and the immutable Media
UPDATE supplied by the [Media PostgreSQL adapter](../backend/internal/modules/media/infrastructure/postgres/erasure_tracking.go)
via [trusted wiring](../backend/internal/modules/media/wiring/postgres/erasure_tracking.go). The final executed SQL has the same raw SHA-256 as the original:
dc585498b03c95bb91344d325cf4a57b195d353bfc437e581740d532629be5e6.
The actual source and binding declarations are pinned, and the caller test
captures one Exec with exactly those assembled bytes and the original
typed UUID arguments. A missing or different Media leg fails before Exec.
No application or domain contract receives SQL, a driver or a callback. This is not a general media writer guard,
nor a new entry in the three-table Rescue guard or operator-signal reciprocal
registration.

## Current state and concrete invariants

- The transaction already created the deletion job. Exactly one nullable
  target UUID is populated by the existing application call: case intake uses
  case ID and NULL owner, account intake owner ID and NULL case. The table job
  constraint supplies the target XOR; the helper uses OR, not a second
  authorization check. Account intake includes the departing user's media
  on other people's cases; case intake is not limited to the reporter's
  media. The original authorization, case/account locks, fencing and
  journal order remain upstream or downstream as before.
- On the statement's snapshot the distinct candidate set is the union of
  cleanup registry keys, upload quarantine keys, and attachment source,
  processed and preview keys plus processed/preview keys derived from a
  stored lease token, with no lease-expiry filter. NULL attachment keys are discarded. Some keys occur
  in all three source relations. Ordinary intake can fence attachments
  and leases before TrackMedia runs, so the direct bound-Store probe
  tests what the actual statement does if passed a still-live input, not
  a claim that the key survives every normal intake.
- The INSERT conflict key is (job_id, object_key). Only rows returned by
  INSERT ... ON CONFLICT DO NOTHING RETURNING object_key feed the UPDATE.
  An already-linked row preserves the cleanup row and physical version,
  even if its future deadline is reset between TrackMedia calls. A new
  link without a registry row does not create one. An existing registry row for a newly linked key gets the earlier of its
  current deadline and clock_timestamp() at update execution; its write window stays unchanged. An already-expired
  deadline keeps its value. Registry scope controls candidate discovery;
  the final UPDATE joins solely by key, so a key selected independently
  through an upload/attachment/lease still updates a matching registry
  row even if its owner/case metadata would not select it on its own.
- Normal case and account intake run tracking before the main database
  journal record, then write the authenticated filesystem journal. The
  scoped pre-record fault observes both real writes, then rollback restores
  physical registry row/version and removes job, links and record without
  a durable file. Retry commits once; repeated intake returns the existing
  receipt instead of retiming the registry. This proves the pre-file boundary,
  not that a file already written can be transactionally rolled back.
- Serializable recovery replays the same intake for each original target
  on the recovered database; neither path reads an object provider.
  The case and account probes require their own restored links and rule
  out cross-attribution. Existing receipt replay and authorization remain.

## Concurrent behavior verified with PostgreSQL blockers

Normal intake uses its original transaction and existing account/case locks.
Within tracking, key discovery and the tracked INSERT share the statement
snapshot, and newly returned keys drive the registry UPDATE. No per-key lock
order is promised for the union. The cleanup worker claims one due row with
FOR UPDATE SKIP LOCKED and commits before calling its object adapter. Its
separate Release conditionally deletes the row or writes the follow-up
sweep deadline and clears the token in one execution.

On dedicated PostGIS, the actual local cleanup worker's Release was paused
inside a scoped AFTER DELETE/UPDATE trigger while holding the changed row.
Separate PostgreSQL sessions reported the exact worker/advisory and
tracker/worker blocker chains; no sleep establishes ordering. On commit:

- Worker delete: the tracker's pre-commit snapshot still supplied the object
  key; exactly one job link survived, and no registry row was re-created.
- Worker reschedule: exactly one link survived. Tracking expedited the
  updated row using the post-release clock, preserving the cleared token,
  write window and sweep deadline.

Two separate bound TrackMedia transactions on the same job and key also
overlapped under a confirmed blocker. If the first committed, the second
did not rewrite the registry tuple. If the first rolled back, the second
inserted and expedited the only surviving key. These probes isolate a
statement-level collision; they do not assert that two authorized intake
requests for one target pass existing locks and the receipt check together.
Offline serializable recovery is verified independently, without concurrent
workers. No new outcomes for arbitrary Serializable races are promised.

## Joint-operation boundary

This is a narrowly registered exception: the two owners supply their own
static legs of the same database statement, and Erasure executes it on the
existing bound transaction. Both effects remain atomic; existing failure
and pre-file journal order are unchanged. The registration does not imply
global Media write enforcement or that either module can use a separate
database yet. Sequential SELECT/INSERT/UPDATE, a generic append callback,
and asynchronous scheduling change real snapshot, conflict, lock or clock
behavior shown here; they are not replacement implementations.
