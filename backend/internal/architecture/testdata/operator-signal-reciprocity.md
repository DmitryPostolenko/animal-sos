# Rescue and Delivery: operator signal reciprocity

Delivery owns the inbox. Its only agreed static write from a Rescue path
in this cohort is the reporter inbox INSERT below, inside the original
atomic operator signal statement. Rescue owns task/event and orchestrates
this single SQL adapter call through the existing Cases transaction binding.
The branch is conditional on no_candidates/no_response, for the locked
case's reporter only. Stalled does not write an inbox row.

<!-- operator-signal-reciprocity:start -->
| Go file | Scope | SQL source | Use | Table | Verb | SHA-256 | Count | Reason | Retire with | Behavioral evidence |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| `internal/modules/cases/internal/infrastructure/postgres/outbox_signal.go` | `OutboxDelivery.Signal` | `db/queries/case_response.sql:RecordOperatorSignal` | `call` | `in_app_notifications` | `INSERT` | `3f6a3ffa145cb12a63681be9de05980f093287915de183c97164e869bfd0d4ba` | `1` | Preserve one statement, recipient selection, statement time and rollback. | A separately approved design with equivalent snapshot, lock, clock, failure and deduplication evidence. | [Operator response and contention](../../integration/operator_response_test.go) |
<!-- operator-signal-reciprocity:end -->

This gate rejects statically identifiable INSERT/UPDATE/DELETE of the
inbox in Cases, Messaging and Media, including generated receivers and
inline writable CTEs, and any other caller of RecordOperatorSignal in
compiled production Go packages. It also pins the full canonical SQL
and actual generated SQL/executor. It is not a global inbox writer audit:
other Delivery, Erasure and Moderation mutations, runtime SQL construction,
database triggers, cascades, grants, migrations, unsupported SQL verbs and
non-default build tags are outside this cohort. Those limits do not grant
permissions for new writers.
