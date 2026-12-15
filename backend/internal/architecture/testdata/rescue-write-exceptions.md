# Rescue writer exceptions

This ledger is temporary, not permission to add a caller or change its SQL.
Remove the entry when the write moves behind the owning Rescue operation.
Paths are relative to `backend/`. The use must remain a direct call or
direct static argument to the listed executor; an extracted variable or
method value does not inherit the exception. The hash covers the whole normalized SQL
text, not just the leg touching the guarded table. An occurrence is a static
source use, not a runtime execution count.

<!-- rescue-write-exceptions:start -->
| Go file | Scope | SQL source | Use | Table | Verb | SHA-256 | Count | Reason | Retire with | Behavioral evidence |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| `internal/modules/notifications/internal/infrastructure/postgres/response.go` | `Delivery.Signal` | `db/queries/case_response.sql:RecordOperatorSignal` | `call` | `operator_tasks` | `INSERT` | `3f6a3ffa145cb12a63681be9de05980f093287915de183c97164e869bfd0d4ba` | `1` | One atomic CTE deduplicates the operator task and creates its case event and conditional reporter inbox. | Bind a Rescue task/event operation and a Delivery inbox operation to the original transaction, preserving deduplication and rollback. | [TestOperatorResponseIntegration](../../integration/operator_response_test.go) |
| `internal/modules/deletion/internal/infrastructure/postgres/request_sql.go` | `closeTasks` | `inline` | `argument:Exec` | `operator_tasks` | `INSERT` | `95b683c331dea84548d8fd214ef93a3c0ff2988b4f938c9936cbd4fda5a43009` | `1` | Deletion intake records the operator review in the same transaction as the deletion marker and access revocation. | Route review-task intake through Rescue; keep task conflict handling and the intake rollback contract. | [TestStaffDeletionIntegration](../../integration/deletion_staff_test.go), [TestDeletionCleanupIntegration](../../integration/deletion_cleanup_test.go) |
| `internal/modules/deletion/internal/infrastructure/postgres/request_sql.go` | `cancelDeliveries` | `inline` | `argument:Exec` | `outbox_jobs` | `UPDATE` | `6395ff8374756fc7842d6b01c15430b7dfe2b9c3b26a8af1d9c212c6d2faf1b0` | `1` | Deletion intake supersedes outstanding work for the target case before later cleanup. | Use a Rescue operation with the same lease invalidation and intake rollback; assert outstanding job states and fences directly. | [TestStaffDeletionIntegration](../../integration/deletion_staff_test.go) (intake/access behavior) |
| `internal/modules/deletion/internal/infrastructure/postgres/cleanup_sql.go` | `eraseCase` | `inline` | `argument:runErasure` | `outbox_jobs` | `DELETE` | `1eb9976b8a24681e56eb6f3ed7c043b20bc5dc985d125f9dab07254fd0c1286f` | `1` | The case-erasure batch deletes job references but retains the redacted case event skeleton. | Move case-job cleanup to Rescue in the batch transaction; add a direct case-job-only deletion and rollback assertion. | [TestDeletionCleanupIntegration](../../integration/deletion_cleanup_test.go) (cleanup/rollback) |
| `internal/modules/deletion/internal/infrastructure/postgres/cleanup_sql.go` | `eraseCase` | `inline` | `argument:runErasure` | `case_response_observations` | `DELETE` | `0ddcb7ff61cddd8d9f267b9c7dc895ad722b9ed7818268d7546b95f33e30fdda` | `1` | Erasure removes the observation while retaining the anonymous case record. | Use Rescue's cleanup contract; directly assert observation removal and rollback with the case row retained. | [TestDeletionCleanupIntegration](../../integration/deletion_cleanup_test.go) (case retention/cleanup) |
| `internal/modules/deletion/internal/infrastructure/postgres/cleanup_sql.go` | `eraseAccount` | `inline` | `argument:runErasure` | `outbox_jobs` | `DELETE` | `5090ff4628cfc25d321e372d545419e2875250de0ad64786c4a8c57cc587bf19` | `1` | Account erasure removes jobs tied to the account's sent case messages while their event IDs can still be selected. | Use Rescue's sender-scoped cleanup before deleting messages; assert target and unrelated jobs directly. | [TestDeletionCleanupIntegration](../../integration/deletion_cleanup_test.go) (account/other-sender boundary) |
<!-- rescue-write-exceptions:end -->

## Outside this guard

- Canonical migration fixes and backfills are not Go call sites. Migration
  0013 normalizes old outbox rows; 0019 backfills tasks and closes old job
  records. The case trigger from 0015, updated in 0019, retires tasks on
  a case change. Review those SQL effects separately when a slice moves.
- The outbox has a cascading FK to case events. Tasks and response
  observations cascade from cases. The guard does not simulate triggers,
  cascades, migration SQL, stored routines, or database privilege boundaries.
- Existing scoped Staff task/job reads, reports shown to operators, worker
  readiness and fenced reads remain governed by their existing access
  rules. SELECT and SELECT FOR UPDATE alone do not count as writes.
- The guard watches INSERT, UPDATE and DELETE at identifiable static Go
  write sites and in named sqlc queries, including writable CTEs. It recognizes
  unqualified and `public`-qualified targets, and checks that canonical
  mutators use their exported Go method name. It does
  not parse arbitrary SQL, MERGE, TRUNCATE, COPY, DDL or dynamic strings,
  infer interface dispatch or runtime SQL construction, instrument database
  execution, or evaluate other build tags. A folded const use counts at
  each use; a non-const variable initialized with a SQL literal is counted
  at that literal, not traced through subsequent data flow. Do not use
  those limits to add a foreign write.
- The linked Erasure tests characterize the current workflow. Where they
  do not assert the individual target table, add a physical row and
  rollback assertion with the retirement slice.
