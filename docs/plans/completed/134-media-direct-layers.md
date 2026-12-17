# ExecPlan 134: Give Rescue.Media direct layers and explicit database wiring

Status: Completed

## Purpose / Big Picture

Remove Media's second internal tree. Keep attachment authority, object
processing, access and erasure behavior unchanged (ADR 0014; ASOS-025,
ASOS-026, ASOS-027 and the existing TrackMedia registration).

## Non-Goals / Out of Scope

No schema, SQL, API, policy, wire, media retention or deployment changes.
Do not access a real bucket, contact providers or start a pilot.

## Progress

- [x] 2026-12-17: Locate Media bindings, private storage and TrackMedia pins.
- [x] 2026-12-17: Characterize #157: 74 local passes, no skips.
- [x] 2026-12-17: Move layers, isolate assembly and update ownership guards.
- [x] 2026-12-17: Match all 74 live checks, including nine integration suites.
- [x] 2026-12-17: Verify both replay directions, wire bytes, race and restore.

## Surprises & Discoveries

Both the original cross-owner UPDATE and its constructor are pinned by
path and function. The Compose image-processing check names the old path.
The deadline test decoded a completion into its producer's command result.
It failed with HTTP 202 after moving the JSON tags. Instead of reintroducing
that coupling, compare the actual response with pre-move bytes, including
the same field order, names and values.

## Decision Log

- 2026-12-17: Keep PostgreSQL binding separate from object storage. Media
  still owns its transaction participants and Rescue is the business
  context for attachments. Keep the signed upload and private stream
  contracts, and do not introduce a new transaction.

## Outcomes & Retrospective

Media no longer has a nested internal directory. Rescue assembles mobile
routes; Media's root composes five operation ports plus separate worker
ports. The PostgreSQL wiring owns concrete bindings. Workload and storage
selection stay in the app. Only Cases and Staff retain legacy layers;
neither changes here.

## Context and Orientation

See [Media](../../../backend/internal/modules/media),
[Rescue](../../../backend/internal/modules/rescue/wiring/postgres/mobile_media.go)
and [TrackMedia](../../erasure-track-media-boundary.md).
Baseline 37ca023 (#157). The Staff moderation and Erasure caller
transactions stay with the callers. No new ASOS prerequisites.

## Architecture

Place domain, application, transport and infrastructure alongside the
existing contract. Bind PostgreSQL through explicit wiring. Root services
receive typed operations rather than a pool. Restrict access to the
tracking contribution to trusted adapter assembly. Move only completion
and access response tags into HTTP. Keep the original reservation input
field names, order and digest. Keep registration conditional on a store.

## Plan of Work

Run the existing isolated media profile before and after. Update direct
layout, import inventory, entry point and staged operation checks. Retain
the same locks, scope, lease fences, rechecks and external I/O boundaries.

## Concrete Steps

From backend, run `go test -count=1 ./internal/architecture ./internal/app
./internal/modules/media/... ./internal/modules/deletion/... ./internal/integration`
and repeat with `-race` on the first four targets. From the repository root,
run the Media and Erasure sections of `scripts/ci-integration.sh` on isolated
networks, including the opted-in TrackMedia, journal replay and cleanup
checks. Run `make test-restore` on private source and destination networks.
Run `git diff --check` and gate the exact committed revision separately with
`make pr-check`.

## Validation and Acceptance

The local HTTPS upload, private reads, moderation, worker, deletion and
journal checks must pass without skips. TrackMedia must retain the same
pinned declarations. Reject misplaced layers and sibling implementation
imports. Exercise portable assembly without a database.

## Risks and Mitigations

Moving a package can weaken its compiler fence or miss a fixture. Enforce
negative import tests and run the real Compose media-test entry point.
Verify no permission, SQL, API or signing changes.

## Idempotence and Recovery

Keep the current replay and object keys and existing atomic cleanup.
Revert without a data migration or replacement uploads if needed.

## Interfaces and Dependencies

Use existing work units, worker ports, object contract and transaction
bindings. No new external dependency or alternative persistence engine.

## Artifacts and Notes

- Disposable snapshots of #157 and the staged implementation on macOS
  with Go 1.27.1, Docker, local PostGIS, Mailpit, synthetic TLS, private
  disk and libvips. Native tests passed; the race run included real HTTP
  handlers and the architecture guards. The portable root has no pgx or
  database/sql dependency. All 12 TrackMedia hashes are unchanged.
- The default media-test image and the nine live suites matched by name
  (74 tests and subtests on each snapshot, no skips). The restore drill
  verified two private derivatives, excluded six ineligible derivatives,
  replayed the journal and passed cleanup and API readiness.
- An isolated two-API comparison reused the same PostGIS, local object
  store and synthetic configuration. Reserve a JPEG and repeat the same
  key on the other API. Upload, complete and compare the same-key response
  before and after processing. Both upgrade and rollback preserved those
  bytes with one reservation and one attachment. A grant issued by either
  build allowed the other to stream and stopped working at release.
- The same HTTP golden assertions passed on both implementations for
  completion, signed retrieval and authorized streaming. No real provider,
  device, pilot or hosted behavior is claimed. Exact commit checks and PR
  review remain separate integration gates.
