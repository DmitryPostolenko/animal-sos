# ASOS-032 — Deployment configuration and restore drill

Status: Completed. Depends on ASOS-028, ASOS-024 and ASOS-011.

## Purpose / Big Picture

An operator can take an encrypted PostgreSQL backup and restore it on a
separate stack that applies the deletion and revocation journal before serving
traffic. Record measured recovery time and snapshot age on synthetic data.
Prepare the isolated production topology, TLS, configuration and operating
limits for a separately authorized deployment.

## Non-Goals / Out of Scope

Production deployment, provider provisioning, real notifications, publication,
and running against live accounts or existing data volumes require separate
authorization. ASOS-033 covers production-sized load and fault testing.

## Progress

- [x] 2026-11-26: Mapped deployment and recovery requirements to existing services.
- [x] 2026-11-26: Implemented encrypted backup, authenticated journal handoff and isolated restore.
- [x] 2026-11-26: Prepared a credential-free production configuration and verified it locally.
- [x] 2026-11-26: Ran the synthetic recovery drill and measured snapshot age and recovery time.

## Surprises & Discoveries

Ordinary revocations are mirrored asynchronously. An old database snapshot
cannot certify the completeness of later journal records.

## Decision Log

- 2026-11-26: Recovery uses independent copies of the backup, keys and journal.
  Local evidence uses disposable Docker storage and a controlled journal cut.
- 2026-11-26: Require journal completeness evidence and an isolated target
  with delivery disabled before the live checklist can proceed.

## Outcomes & Retrospective

The local drill restored an encrypted PostgreSQL/PostGIS backup, verified and
replayed the independent deletion journal, and restored service readiness with
delivery off. The verified runs measured 2–3 seconds of RPO and 12–16 seconds
of RTO.
The production topology passed isolated local TLS and database-role checks.
Independent hosted storage and live provider acceptance remain release gates.

## Context and Orientation

Specification §16, AC-28 and AC-35 govern this task. The existing worker
replays authenticated deletion and revocation records in ASOS-028. The
development stack runs PostgreSQL/PostGIS, the API, worker and Mailpit.

## Architecture

Separate backup tooling, database runtime and recovery services. Keep the
restore database off public networks, and recover into an empty database with
API, SMTP and push delivery offline. Key material stays outside Git. Provider
configuration remains explicit.

## Plan of Work

1. Add encrypted database backup and restore commands with negative checks.
2. Verify the independent journal against the final stopped-writer cutoff.
3. Prepare deployment settings and document storage, restore and operating limits.
4. Exercise backup and recovery in isolated local Docker projects.

## Concrete Steps

Build the backup tooling in Docker. Restore a synthetic PostgreSQL backup on
an independently named target with no published ports. Reapply the journal,
verify the restored rows and access state, and measure database readiness and
replay time.

## Validation and Acceptance

Verify encrypted archives, corrupted input, an empty restore target, PostGIS
readiness, preserved unrelated data, erased accounts and cases, denied old
access, idempotent journal replay and outbound isolation. Record RPO and RTO in
[Restore drill evidence](../../test-evidence/restore-drill.md).

## Risks and Mitigations

Validate the journal set before replay. Keep the target detached until its
recovery report is approved. Separate the remote-store deployment gate from
local Docker evidence. The operator runbook covers stale or missing journals
and the independent retention of backup keys and media.

## Idempotence and Recovery

Archive writes publish only after successful encryption. Restore into an empty
and isolated database. Replaying an authenticated journal twice must preserve
cleanup job IDs and avoid duplicate coordination and access changes.

## Interfaces and Dependencies

PostgreSQL/PostGIS tools, Docker Compose, the existing Go deletion worker,
TLS reverse proxy and file-mounted configuration. No provider credentials are
required for the local drill.

## Artifacts and Notes

The implementation plan identifies the production Compose, backup tooling,
operator runbook and restore evidence paths.
