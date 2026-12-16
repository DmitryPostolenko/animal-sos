# Erasure intake: TrackMedia ownership boundary

## Exact registered mixed site

| Binding | Statement source | Writes | Disposition |
| --- | --- | --- | --- |
| Erasure PostgreSQL Store.TrackMedia, original intake transaction, one Exec | backend/internal/modules/deletion/internal/infrastructure/postgres/request_sql.go, trackObjects | Erasure: INSERT deletion_job_objects. Rescue.Media: UPDATE media_object_cleanup. | Mixed; keep both effects in one PostgreSQL statement. Resolve jointly before moving runtime. |

Raw SQL SHA-256:
dc585498b03c95bb91344d325cf4a57b195d353bfc437e581740d532629be5e6.
The bounded architecture regression test pins the actual two declarations, not
comments or unrelated write sites. This is not a general media writer guard,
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

## Next implementable change, subject to approval

Keep this an explicitly joint transaction-local operation. Erasure should
remain the workflow initiator and own tracking and its returned link set.
Rescue.Media should own the cleanup leg, including its exact join and time
rule. A future slice can use a narrowly typed infrastructure-only Media
contribution at the original Erasure adapter: neither domain nor application
contract exposes SQL, a transaction or a generic hook. Require exactly one
assembled statement and one execution, with byte-identical final SQL and
bindings; pin the actual producer, contribution and final composed call,
and register the limited joint exception on both sides. If the only
implementable change is a different whole-statement owner or a generic
append callback, keep the registered operation unchanged.

Do not issue a lookup, INSERT and UPDATE as sequential calls merely because
they use one transaction. PostgreSQL statement snapshots can differ and the
second statement can see rows the writable CTE could not; reconstructing an
UPDATE set from all links would expedite ON CONFLICT rows. Multiple calls
also change the clock point, lock/statement boundaries and failure order.
Do not replace this with asynchronous cleanup scheduling or owner-specific
databases without a separate design and authorization.

Before a runtime handoff, rerun this suite unchanged and add real
two-session conflict/snapshot evidence with controlled PostgreSQL blockers.
Prove no cross-target inference, no extra actor/driver access, one pinned
execution for both call sites and recovery, and no change to durable journal
ordering. Retire only this exact registration when replacement constraints
are executable. No implementation approval is implied by this document.
