# Deletion and recovery journal

The requested-at and cleanup due timestamps are visible in the regional staff
queue. Account and case jobs use the same processing states. The worker
retries failed jobs and waits for private media cleanup before recording
completion. Check the cleanup worker and object-store access if a job remains
in processing. Inspect the job by its safe identifier.

## Restore an isolated database

Keep the API and delivery workers offline. Use a separate recovery project and
a recovered PostgreSQL instance. Mount the authenticated journal and its
separate key in the recovery worker. Set the documented Compose variables for
the local copy. The recovery binary runs only with explicit recovery mode and
delivery disabled.

```sh
docker compose --project-name "$recovery_project" --file infra/compose.dev.yaml \
  run --rm --no-deps -e DELETION_RECOVERY_MODE=true \
  -e WORKER_DELIVERY_ENABLED=false -e PUSH_MODE=off worker replay-deletion-journal
```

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
drill must establish journal completeness and outbound isolation before
opening traffic, including recovery from between mirrors. See ASOS-032 for
the independent backup and measured restoration drill.
