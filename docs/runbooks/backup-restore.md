# Backup and isolated recovery

## Daily backup

Run `backup SNAPSHOT_ID` daily in the pinned PostgreSQL and age tooling image.
Use UTC snapshot IDs, a role with permission to read the complete database,
`PGHOST`, `PGUSER`, `PGDATABASE` and a file-based `PGPASSFILE`. Mount the
independent destination at `/archives` and the age public recipients file at
`/run/secrets/age-recipients`. The image is built from the repository root.

```sh
docker build --platform linux/amd64 -f infra/backup/Dockerfile -t animal-sos-backup .
```

The tool streams a PostgreSQL custom dump into age and atomically publishes a
mode-0600 encrypted archive. Store its emitted start time and SHA-256 in an
independent, write-restricted backup record bound to the source environment and
snapshot ID. Verify that the copy off the primary host opens with the escrowed
identity in a restore drill. Keep the age private key out of the backup job.
The destination must support hard links, file and directory sync, and separate
operator access. Apply independent retention and deletion protection there.

Keep backups for 35 days. After reviewing the independent snapshot inventory,
`prune-backup SNAPSHOT_ID` removes the selected archive after its file age
reaches 35 days. Preserve source timestamps during transfer and confirm age
against the trusted record. Alert when the newest successful independent
backup is older than 24 hours. Track disk and archive capacity without exporting
file contents. Practice recovery at least monthly.

## Freeze and certify the deletion journal

Stop ingress and every database and journal writer, including scheduled tasks
and media workers. Keep the original database available read-only to application
clients during the handoff. Run the following command in the worker image with
its source database connection, key and writable journal mount. The command
mirrors outstanding revocations, compares each source row with the journal,
and emits the authenticated cutoff only on success.

```sh
DELETION_RECOVERY_MODE=true WORKER_DELIVERY_ENABLED=false PUSH_MODE=off SMTP_MODE=off \
  /worker seal-deletion-journal > journal-checkpoint.pending
```

After the command succeeds, promote the pending file to the cutoff artifact.
Copy the journal and the cutoff to independent media while the writers are
stopped. Record the exact cutoff file SHA-256 separately from the journal and
backup files. Keep all acknowledged journal files. The source check matches the
full database journal, and coordinated pruning requires a separate policy.
Keep the journal key in independent key escrow. Keep the SHA-256 records in an
authenticated operator channel with separate write permissions. Old archives
and matching old checkpoints cannot establish the cutoff for a later outage.

If the source is lost before the final cutoff can be verified, ordinary
revocations that were committed but had not been mirrored may be missing.
Keep the recovery environment isolated until completeness is established.
A snapshot and an older authenticated journal alone leave this gate open.

The [candidate rehearsal record](../release/candidate-rehearsal.md) keeps
local, hosted and approved signed evidence separate.

## Restore and verify

Use a new recovery project and an empty, distinct database name. The recovery
Compose file has a private network, no published ports and no API or delivery
service. Copy `infra/recovery.env.example` outside Git and provide paths for
keys, the trusted archive and the journal copy. Prepare any roles referenced by
the source archive, including `animalsos_runtime` for a production snapshot.
Create that role without login on the isolated target before restoring. The
restore preserves objects, ownership and grants. Check the restored roles
and permissions before changing the deployment to use the recovered database.

The recovery secrets directory is operator-controlled. PostgreSQL reads
`postgres-password`, the archive tool reads the mode-0600 `pgpass` and
`backup-identity` as UID 70, and the worker reads `database-url` and
`deletion-journal` as UID 65532. Mount the journal directory mode 0700 and make
its files readable by UID 65532. Use encrypted or disabled swap and enough
private tmpfs for the encrypted copy and decrypted dump at the same time. The
sample scratch capacity is a local default. Limit PostgreSQL error context on
the recovery instance to avoid logging protected data in failing statements.

```sh
recovery=(docker compose --project-name "$recovery_project" \
  --env-file "$recovery_environment" --file infra/compose.recovery.yaml)
"${recovery[@]}" up -d --wait postgres
"${recovery[@]}" run --rm --no-deps -e "BACKUP_EXPECTED_SHA256=$archive_digest" \
  archive restore "$snapshot_id" "$new_database"
"${recovery[@]}" run --rm --no-deps -e "DELETION_JOURNAL_CHECKPOINT_SHA256=$cutoff_digest" journal
```

The recovery worker's database URL must name the restored database on the
isolated `postgres` host. The restore opens only an independently selected
archive and requires a new database. A failing restore rolls back the data
transaction and may leave an empty database. Record the failed target and use
a different empty name for any retry. Investigate backup or cutoff failures
before attempting delivery or exposing recovery traffic.

Replaying the same cutoff twice must preserve cleanup IDs and avoid duplicate
handoffs. Check the affected accounts, assignments, mobile and staff access,
contacts and device bindings. Drain pending privacy and media cleanup. Verify
that unrelated data and required database extensions remain intact. Start any
readiness smoke tests with SMTP and push off and the API behind private access.
Approve readiness, access and storage evidence before reconnecting ingress or
outbound notifications.

Record outage time, the conservative snapshot capture start, and the time the
verified service became ready. Snapshot age at outage is the observed RPO.
Elapsed time from outage to verified readiness is the observed RTO. The pilot
targets are at most 24 hours and four hours respectively.

## Private objects

Keep a separately encrypted, access-controlled copy of the required private
objects and inventory outside the application host and its account. Keep active
and immutably named derivatives with their versions and technical digests.
Exclude quarantine and expired sources. Apply the retention and deletion policy
to the independent copy. A restored database does not recreate object bytes.

Allow object recovery only after database and journal reconciliation. Compare
the current authorized media rows, generations and cleanup records with the
inventory. Skip deleted or expired objects and apply tombstones before exposing
any recovered object. Use a private recovery bucket and keep media disabled
until object access and expiry checks pass. Record separate backup and recovery
proof for R2 before the pilot.
