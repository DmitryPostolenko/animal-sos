# ASOS-078 — Candidate manifest and isolated recovery

Status: Blocked

## Purpose / Big Picture

Identify exactly which artifacts were tested and start those images without a
rebuild. Show separately whether a clean environment can recover database
state, private objects and revocations without the source host.

## Non-Goals / Out of Scope

This change can use prebuilt local images and synthetic data. It does not
produce or sign a release APK, publish any image, deploy anywhere, access
production resources, or run M0 acceptance on phones (ASOS-079).
An unsigned rehearsal fixture must not be classified as a signed candidate.

## Progress

- [x] (2026-12-14) Verified ASOS-077 is merged at `8023069857b88bab8e533f4522f81d8e1836d053`.
- [x] (2026-12-14) Verified a local fixture manifest binding source, image identities, configuration, migration and APK bytes.
- [x] (2026-12-14) Verified startup of the exact prebuilt local images without build or pull.
- [x] (2026-12-14) Passed independent database, journal and private-object recovery after source removal.
- [ ] Verify an actual approved signed APK and candidate configuration/artifacts together.

## Surprises & Discoveries

A PostgreSQL backup does not capture private object bytes. Separate recovery
evidence is needed, along with an authenticated cutoff for the journal.
The current release procedure includes a build; it does not establish
that the artifacts tested are the artifacts a later deployment will start.

## Decision Log

- (2026-12-14) A local image ID and a registry digest have different portability.
  Do not identify a tested release by a mutable tag. Bind exact source and input
  identity, and keep synthetic and actual signed evidence distinguishable.
- (2026-12-14) Require trusted external archive and journal evidence before
  letting a recovered service expose private content. An old matching copy is
  not proof of current completeness. Keep actual release authorization separate.

## Outcomes & Retrospective

Ten offline manifest tests passed. An independent clean source rehearsal then
started the API, worker and admin with the selected prebuilt images and pinned
dependencies. Compose reported ready. All seven actual service image IDs and
23 applied migration digests matched before the disposable project was removed.
A changed fixture, dirty runtime input, mismatched identity or signed claim
cannot pass the local manifest check.

The [independent fixture manifest](../../test-evidence/asos-078-local-candidate.json) SHA-256 was
`fd4b79ac7d2e49670e157f04772185e402358cda6962948e0b634145ae411c94`.
Configuration SHA-256 was
`3c8bee2d78087ac24d0f827469a41a492386bf778e403dffc37c975ea62bb1d9`.
The source was `8023069857b88bab8e533f4522f81d8e1836d053`; it has the same
runtime inputs as the image validation commit
`b665944903ebe854757b84af425cd081fec8ee34`. The APK byte fixture was not
built, signed or installed. Three isolated local object recovery runs passed.
The original database, journal and object volumes were unavailable to the
recovery environment. Each run restored two eligible derivative fixtures and kept six
expired, deleted or blocked derivatives absent. It rejected 11 invalid
evidence scenarios, including an unknown cutoff, a partial journal,
a superseded checkpoint and a previously valid object inventory paired
with the wrong cutoff. It also verified repeated replay, cleanup, and
API readiness only after reconciliation. The observed local RPO was six
seconds; RTO ranged from 16 to 20 seconds. These are not hosted targets.

The local tooling and rehearsal are evidenced; ASOS-078 remains open for an
owner-approved signed build and the corresponding candidate and environment.
A hosted prove-out of private-object recovery, provider access and the separate
ASOS-079 device journey have not run.

## Context and Orientation

The dev Compose configuration and integration runner build and exercise the API,
worker and admin. The [isolated recovery runbook](../../runbooks/backup-restore.md)
restores PostgreSQL and reconciles the deletion journal. The backup script does
not store object bytes; active derivatives and tombstones have separate scope.
ASOS-077 detects migration drift before applying pending SQL.

## Architecture

Keep the manifest free of credentials and raw payloads. Bind content digests
and configuration revision rather than operational secret values. Make
rehearsal run in a disposable environment with no public ports, provider
traffic, source-host dependency or build/pull fallback.

## Plan of Work

1. Add manifest tooling and identity validation with clear local and signed
   candidate boundaries.
2. Start the listed prebuilt local images, verify runtime identities and
   migration version, and record reproducible evidence without rebuilding.
3. Use a synthetic archive and an independent journal/checkpoint and private
   object copy. Recover only currently eligible content; reject missing,
   corrupt or uncertain evidence without opening access.
4. Keep any remaining actual signed-candidate gate open and name what would
   satisfy it.

## Concrete Steps

Use a fresh isolated branch from verified main. Run the manifest fixtures,
the local no-build rehearsal, the repository's isolated recovery checks and
the server PR suite. Use only disposable containers/volumes and no published
ports. Track any harness-only networking override separately.

## Validation and Acceptance

- A manifest binds source, exact already-built images, migration bytes/version,
  configuration revision, and APK digest plus version identity.
- A local rehearsal does not create, pull or rebuild runtime artifacts; mismatched
  bytes, missing image references and misclassified rehearsal evidence fail closed.
- Recovery uses independent data, object and revocation evidence with the source
  unavailable. Missing/stale/unverifiable journal evidence leaves access closed.
- A synthetic test cannot satisfy immutable signed release candidate evidence.
  Physical acceptance is tracked separately in ASOS-079.

## Risks and Mitigations

Do not promote synthetic artifacts or take opaque digests as proof of signing.
Preserve read-only controls and credentials during verification. Separate
migration artifacts and source timestamps from provider secrets and PII.

## Idempotence and Recovery

Rehearsals use disposable projects and tear down only resources that they
created. Replaying a confirmed journal must not duplicate effects. Report
limits rather than reusing an untrusted or old archive to reopen access.

## Interfaces and Dependencies

Existing Compose, release runtime images, PostgreSQL/PostGIS, backup and journal
tooling, plus a verified candidate APK when authorized. No provider dependency
for local proofs.

## Artifacts and Notes

See the [candidate rehearsal runbook](../../release/candidate-rehearsal.md) for
exact inputs and the separate signed-candidate and device gates.
