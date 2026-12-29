# Staging and production configuration

Use Docker Compose 2.33.1 or later for per-network gateway priorities. Give
staging and production different project names, private ingress subnets,
DNS names, databases, key files, provider accounts and storage. Keep the
environment file outside Git and use `infra/production.env.example` as its
schema. [Docker Compose provider and network settings](https://docs.docker.com/reference/compose-file/services/#gw_priority)

Provision dedicated `/data` and deletion-journal directories as UID 65532
with mode 0700. Keep the journal on independently durable storage and escrow
its key separately. Place the files named under `secrets` in the configured
secrets directory and grant the corresponding service user access. API and
worker run as UID 65532. PostgreSQL and its migration client use UID 70 once
PostgreSQL has initialized. Keep each key and each database password separate.
Use a URL-safe, randomly generated lowercase hexadecimal runtime password to
match the migration client requirement and the password in `database-url`.

Use a PostgreSQL database URL with `animalsos_runtime`, the application
database name (default `animalsos`) and host `postgres`. After a restore
set `ANIMAL_SOS_DATABASE_NAME` to the verified target. This configures
initialization, the health probe and the migration client together. A change
does not move the database, rename an existing volume or edit `database-url`.
Before running migrations, verify the mounted data volume, database name in
the runtime URL and connected database for the migration role against the
[recovery record](backup-restore.md#runtime-handoff). Stop on any mismatch.
The database network stays private. PostgreSQL accepts
client authentication using SCRAM. Caddy is the only service that publishes
ports. Configure the actual DNS records and inbound IPv4 ports 80 and 443
before authorizing public ACME. Publish IPv6 DNS only after testing IPv6 ingress.
The admin hostname is the staff API origin. Keep the trusted private proxy
addresses tied to the dedicated ingress subnet.

## Controlled release

Record immutable artifact identity and review [candidate rehearsal evidence](../release/candidate-rehearsal.md)
before approving a release. The Compose commands below are the existing
build-based provisioning workflow; they do not prove deployment of the
previously tested artifact without a rebuild.

Once deployment is authorized, review the recovery readiness and provider
checklist with the operator. The base manifest keeps reporting, SMTP, push
and private media off. Built-in inbox and worker processing use the local
PostgreSQL outbox. Optional SMTP TLS, FCM, R2 and geocoding overlays are independent.
Attach only authorized overlays and give each service the provider file mounts
listed in its Compose file. Start with real approved public policy versions.
Confirm the public config and operational scope before enabling reporting.

Before migration 0026, drain old API writers. An older API can create
more pending handoffs after reconciliation. Apply the migration and start
both processes with the same `ANIMAL_SOS_URGENT_NO_RESPONSE_MINUTES` and
`ANIMAL_SOS_STANDARD_NO_RESPONSE_MINUTES` (defaults 15 and 60, range
1–1440, urgent no greater than standard). Restart both after a change.
Existing scheduled deadlines remain unchanged.

Check counts by kind and status in `outbox_jobs` for `case_cancel_requested`
and `case_reopen_requested`. A completed handoff can have a queued human
review. Check `case_review_requests.state` and the regional staff queue for
that decision. Migration 0026 changes only untouched pending handoffs
linked unambiguously to their original event and review. Investigate any
remaining pending rows against those records and the audit log. They remain
visible to aggregate lag monitoring. Preserve ambiguous evidence and prepare
a reviewed forward correction if needed. Never clear the review queue or
bulk-complete jobs to silence the alert.

The [public deletion site](user-deletion.md#public-web-entry) is an
optional overlay. It is absent from both the base deployment and the
private pilot.

For migration 0025, deploy the API and worker with the new inbox views
before exposing staff outreach. Use a client that opts into operator prompts
and supports replies. Older lists exclude these items. Verify one synthetic
prompt and participant reply, zero push jobs for that prompt and denied
access after task resolution. If a rollback is needed, pause staff writes
and retain the migrated schema and evidence until a compatible forward fix.
Do not run an old inbox service against a partially upgraded database.

For the first upgrade to migration 0024, drain incoming traffic and stop old
API and worker instances before migration. Keep traffic paused until the new
API, worker and staff UI are in place. Earlier versions cannot enforce the
assignment hold or record the cause of an interrupted dispatch. Check that
an open hold rejects manual resolution, inspect previously superseded jobs
with staff and verify scope before returning traffic. Do not blanket-requeue
historical skips. If cutover fails, keep the service offline for a forward
fix or restore the complete verified pre-upgrade snapshot and matching
binaries before accepting any new writes. Do not roll back only the API.

```sh
stack=(docker compose --project-name "$deployment_project" \
  --env-file "$deployment_environment" --file infra/compose.prod.yaml)
"${stack[@]}" up -d --wait postgres
"${stack[@]}" run --rm migrate
"${stack[@]}" up -d --build --wait
```

The migration job runs separately from serving processes and provisions the
runtime role with application-table permissions. The database administrator
owns migrations and schema changes. A repeat migration preserves the already
configured runtime-role password. Coordinate actual database role rotation
with the mounted credentials and service restarts. Compare migration integrity
before enabling a release. A digest mismatch or missing applied version is a
stop condition: retain the database and independent backup, identify the exact
SQL from the applied release artifact, and resolve the discrepancy before
retrying. Do not edit the ledger to make a failed check pass.

Entries applied before digest recording are legacy-unverified, not proof that
the current files match. Record that state with the release evidence. To attest
an older version, compare against independently retained evidence of the exact
applied SQL and have the operator approve an explicit reconciliation; routine
migration runs do not backfill historical digests from the checkout.

After adopting the integrity ledger, keep the new migration runner for
subsequent database changes. The previous runner cannot record a digest
for a pending version. An application rollback should retain the database
and use a known compatible image/configuration; do not use the rollback
to rewrite migration history.

Grant the initial staff role once to the authorized existing account with
the `admin-bootstrap` tools service. Verify readiness and public read-only
state after recovery or release. Preserve the independent journal and archive on rollback.

## Operation and telemetry

Use the backend JSON records for latency and error rate by route template,
request ID correlation, database pool usage, outbox lag and unfinished work.
The worker reports aggregates for failed or retrying outbox jobs, retained push
attempts, media failures and the oldest unassigned dispatch. These are internal
logs. Limit access and preserve the data-retention policy in any log collector.
Correlate outages using technical IDs and status codes. Keep request bodies,
query strings, credentials, signed URLs and raw provider errors out of logs.
Track the backup age, disk capacity and provider costs with operator-only
monitoring. Alert when the independent backup is more than 24 hours old.

Review [backup and isolated recovery](backup-restore.md) before reattaching
traffic after an outage. Use the [service incident runbook](provider-failure.md)
for degradation and alert thresholds and [credential rotation](key-rotation.md)
for planned changes or exposure. Repeat the local pilot profile on the intended
host before using its measurements for capacity decisions.

## Capacity and retention

Compose sets `ANIMAL_SOS_API_DB_POOL_CAP` to four by default. This is a
per-API-process ceiling, with any lower connection-string maximum preserved.
Keep pool minimums within the ceiling. Budget separately for workers, migrations
and other API replicas. Check pool waits, timeouts, database CPU and p95
latencies on the deployment host before changing the ceiling. Compare both
profiles described in [ASOS-048](../test-evidence/asos-048-pilot-readiness.md).

The worker processes at most 16 overdue cases per scheduled retention pass.
Monitor `retention_cases_due` and `oldest_retention_overdue_seconds` with the
worker heartbeat. Investigate a rising count or a lag above five minutes during
the rehearsal. Check locks, worker availability and private object cleanup.
Agree the operational alert threshold against the approved retention window
before staging. Explicit account and case deletions use their own queue.
