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
keys, the trusted archive and the journal copy. Use a dedicated cluster.
Roles and their login state apply across databases. Prepare the owner identities expected by the
archive. The default recovery cluster already has `animalsos_admin`. Ensure
`animalsos_runtime` has no login, memberships, role settings, ownership or
existing sessions. Stop on any unexpected role instead of modifying a shared
cluster. Use the reviewed backup image containing the current restore checks.

The recovery secrets directory is operator-controlled. The recovery-only
database URL must point to the chosen new name and use a separate identity
authorized to replay the journal while the serving role is disabled. The
password file needs entries for the maintenance and target databases.
PostgreSQL reads
`postgres-password`, the archive tool reads the mode-0600 `pgpass` and
`backup-identity` as UID 70, and the worker reads `database-url` and
`deletion-journal` as UID 65532. Mount the journal directory mode 0700 and make
its files readable by UID 65532. Use encrypted or disabled swap and enough
private tmpfs for the encrypted copy and decrypted dump at the same time. The
sample scratch capacity is a local default. Limit PostgreSQL error context on
the recovery instance to avoid logging protected data in failing statements.

```sh
set -euo pipefail
recovery=(docker compose --project-name "$recovery_project" \
  --env-file "$recovery_environment" --file infra/compose.recovery.yaml)
"${recovery[@]}" build archive journal
"${recovery[@]}" up -d --wait postgres
# Once, on the new isolated cluster. Stop if the role already exists.
"${recovery[@]}" run --rm --no-deps archive psql -X -w -v ON_ERROR_STOP=1 \
  -d postgres -c 'CREATE ROLE animalsos_runtime NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS'
"${recovery[@]}" run --rm --no-deps -e "BACKUP_EXPECTED_SHA256=$archive_digest" \
  archive restore "$snapshot_id" "$new_database"
"${recovery[@]}" run --rm --no-deps -e "DELETION_JOURNAL_CHECKPOINT_SHA256=$cutoff_digest" journal
```

The recovery worker's database URL must name the restored database on the
isolated `postgres` host. The restore opens only an independently selected
archive and requires a new database. Before loading it, restore applies
database permissions to that specific target. PUBLIC loses CONNECT and
TEMPORARY. The runtime role receives those two privileges without CREATE.
Object grants must come from the snapshot. The final check rejects missing
access, unexpected writes to the migration ledger and unsafe role attributes.
A data load error rolls back the data transaction. A later policy failure
can leave a populated database. Keep both kinds of failed targets isolated,
record the failure and use a different name for any retry. Investigate backup or cutoff failures
before attempting delivery or exposing recovery traffic.

Replaying the same cutoff twice must preserve cleanup IDs and avoid duplicate
handoffs. Check the affected accounts, assignments, mobile and staff access,
contacts and device bindings. Drain pending privacy and media cleanup. Verify
that unrelated data and required database extensions remain intact.

## Runtime handoff

After replay, cleanup and [object reconciliation](#private-objects), repeat
the archive policy check. It requires the serving role to still have NOLOGIN.

```sh
"${recovery[@]}" run --rm --no-deps archive psql -X -w -v ON_ERROR_STOP=1 \
  --single-transaction -d "$new_database" -f /usr/local/lib/animal-sos-restore/verify.sql
```

1. Keep ingress, SMTP, push and worker delivery disabled. Confirm the target
   database, role owners and expected permissions with the recovery operator.
   Verify the source snapshot includes the required runtime object grants.
   A failed check blocks activation. Do not repair it with blanket grants.
2. Only after explicit cutover approval, use a protected interactive
   administrator session on the dedicated cluster. Set a fresh credential
   with `\password animalsos_runtime` and enable the role with
   `ALTER ROLE animalsos_runtime LOGIN`. Keep credentials out of commands
   and logs. A regular migration does not enable an existing NOLOGIN role.
3. Follow the [deployment checks](deployment.md) for the target volume,
   `ANIMAL_SOS_DATABASE_NAME` and runtime URL. Verify the migration client
   with `SELECT current_database()` before any regular migration. Give the
   API and worker only the restricted runtime connection file for this database. Use distinct application names for the private smoke test.
   Check both readiness endpoints. In the administrator session, compare
   `pg_stat_activity` with the expected two client addresses, service names,
   database and `animalsos_runtime`. A successful administrator probe alone
   is insufficient. Verify the journal mount and cutoff again before opening
   inbound traffic or resuming delivery.
4. On mismatch keep access blocked, stop both serving processes, disable
   login for the isolated runtime role, verify its sessions have ended and
   rotate the test credential. Preserve the recovery record for investigation.
   NOLOGIN does not terminate existing sessions.

The disposable `make test-restore` drill uses a new role and synthetic
credentials. It simulates activation after reconciliation inside its private
network and disables login again. It cannot authorize or perform cutover.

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
