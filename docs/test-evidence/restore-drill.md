# ASOS-032 — Backup and recovery evidence

On 2026-11-26, `make test-restore` passed on local Docker Engine 29.9.3
with PostgreSQL 18, PostGIS 3.6 and age 1.3.2. The drill used disposable
synthetic records, separate Docker volumes for the archive, keys and journal,
and separate internal networks for the source and recovery stacks. It exposed
no host ports and used no external provider credentials.

| Measurement | Observed | Test target |
| --- | ---: | ---: |
| RPO, from backup start to simulated source loss | 3 s | ≤24 h |
| RTO, from simulated source loss to recovered API and worker readiness | 16 s | ≤4 h |

RTO includes the negative controls, journal replay and cleanup. The harness
prepares the images and test binary before timing begins. The measured snapshot
age and recovery time apply to this small synthetic dataset. A repeat confirmed
the exact rejection messages and measured 2 seconds of RPO and 12 seconds of
RTO.

## Checks

- An encrypted archive from the source restored into a fresh PostGIS database.
  The harness confirmed a record created after the backup was absent after restore.
- The source refused to certify a journal missing a mirrored record. Recovery
  refused an unexpected archive digest, the wrong age key, an occupied target,
  an incomplete journal and an unexpected checkpoint digest.
- Replay and physical cleanup removed a deleted account and case, kept revoked
  mobile and staff sessions and device registrations unusable, and preserved
  unrelated control data. Repeated replay preserved the same cleanup jobs.
- Recovery mode refused to serve traffic. The API and worker reached readiness
  in the isolated stack after verification with email and push disabled.
- The production Compose topology was exercised separately with synthetic local
  TLS and file-mounted secrets. The gateway redirected HTTP to HTTPS and kept
  internal health and metrics off the public routes. The runtime database role
  could write application data and was denied DDL and migration-table writes.
  The optional provider overlays also rendered with placeholder settings.

The local `make test-integration` suite also passed with PostgreSQL/PostGIS
and Mailpit. Backend unit tests, Go lint, the OpenAPI contract check, shell and
workflow lint, and the secret scan passed in Docker.

## Remaining release evidence

A hosted recovery drill must verify independent storage, key custody, remote
object inventory and reconciliation, and recovery at representative data size.
Public TLS issuance and live SMTP, push and R2 require separate acceptance.
See the [backup and recovery runbook](../runbooks/backup-restore.md) and
[deployment runbook](../runbooks/deployment.md).
