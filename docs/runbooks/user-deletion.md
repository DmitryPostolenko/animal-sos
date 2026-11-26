# Deletion and recovery journal

The requested-at and cleanup due timestamps are visible in the regional staff
queue. Account and case jobs use the same processing states. The worker
retries failed jobs and waits for private media cleanup before recording
completion. Check the cleanup worker and object-store access if a job remains
in processing. Inspect the job by its safe identifier.

## Restore an isolated database

Follow the [backup and isolated recovery runbook](backup-restore.md) to
seal a final cutoff and verify the independent journal before replay. The
worker requires the selected cutoff digest, explicit recovery mode and
SMTP and push disabled.
Check revocations and let the privacy and media cleanup workers drain pending
jobs before reopening inbound traffic or delivery. The restored DB and the
journal have independent lifecycles. Protect the journal directory and key.
Retain a durable journal copy that covers the full age of every retained
snapshot. Evict stale device bindings during reconciliation and require a
fresh registration when the same binding was later reused.

An authenticated intent is durable before the request transaction commits. When the
outcome of a commit is unknown, a verified retry uses the same journal record
and receipt. Recovery honors the durable intent. Legacy revocations are
replayed only when represented by authenticated records or already present in
the restored DB. Ordinary revocations are mirrored by the worker. A recovery
drill must establish journal completeness before opening traffic. When the
latest committed revocations cannot be certified, keep the target isolated.
