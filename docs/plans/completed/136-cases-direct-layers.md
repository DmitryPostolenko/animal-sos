# ExecPlan 136: Give Rescue.Cases direct layers and explicit PostgreSQL wiring

Status: Completed

## Purpose / Big Picture

Remove the last nested internal tree under the backend modules. Keep Cases
the owner of SOS state, assignment, release, deadlines, event records and
the case side of delivery and erasure. Use ADR 0014's existing Rescue
composition, without extracting a service.

## Non-Goals / Out of Scope

No schema, SQL, API, permissions, locks, timeouts, retention, pilot or
deployment changes. No new media, messaging, Staff, Erasure or Delivery
decisions. Do not read or use real users, infrastructure or objects.

## Progress

- [x] 2026-12-17: Verify #159 and map Rescue's existing caller and SQL pins.
- [x] 2026-12-17: Run the original local suite: 327 passes and 11 OpenAPI responses.
- [x] 2026-12-17: Move Cases, retain all pins and verify the import graph.
- [x] 2026-12-17: Match all 327 named checks and 11 OpenAPI response validations.
- [x] 2026-12-17: Verify mixed-version replay, five fingerprints, race and recovery.

## Surprises & Discoveries

Case publication, updates, assignments and observations use durable
fingerprints. Public list distance and authorized private list positions
use existing authenticated cursor formats. Both require byte compatibility.

The original aggregate Compose script hit a shared synthetic IP limit.
Leave dedicated authentication at its original defaults; apply the same
larger shared-IP cap only for the reporting fixtures in both snapshots.
The Mac reconnected during another run. Restart the affected disposable
stacks without changing either production tree.

## Decision Log

- 2026-12-17: Preserve SQL, caller-owned transactions, role checks and
  application rules. Bind existing work units at a PostgreSQL entry point;
  use the existing Rescue registration and conversations binders. Keep
  the formats that are stored or signed in narrow, private codec leaves.

## Outcomes & Retrospective

Cases composes a driver-free API root. The explicit PostgreSQL entry
point receives existing runtime contracts. Rescue still mounts the same
mobile routes and chat binding, while Staff, Delivery and Erasure use the
same caller-owned transaction. There are no longer nested module
`internal` directories. This does not imply separate databases or rollout.

## Context and Orientation

Base 075aa58 (#159), ADR 0013 and 0014, Cases operation map, exact Rescue
operator-signal, response and Erasure contribution registrations.

## Architecture

Place the existing layers alongside the contract. The portable route root
receives typed ports. PostgreSQL wiring owns pool, adapter and bound
transaction composition. No module requires a second internal directory.

## Plan of Work

Use the existing PostgreSQL/PostGIS, API, Staff and worker fixtures before
and after the move. Keep the original statement and function digests. Use
transport DTOs for existing response shapes; use typed codec conversions
for existing persisted fingerprints and cursors.

## Concrete Steps

Run scripts/ci-integration.sh in disposable local stacks. Run focused
native and race checks, immutable generations and import gates. Compare
both versions of the same requests and cursor streams over synthetic
state. Run git diff --check and make pr-check on the committed candidate.

## Validation and Acceptance

Verify public versus authorized projection, claim contention, lock order,
replay, deadline, chat/release/block, event/outbox commit and rollback,
Moderation and Erasure integration. Reject drivers and foreign adapters in
portable code. Exact worker and Erasure registration pins remain checked.

## Risks and Mitigations

Path-only edits can loosen a compiler fence or lose a pin. Keep negative
import/serialization checks, retain hash values, and verify the actual
adapter graph. Check that absent, explicit null and nonempty values retain
their original command encoding.

## Idempotence and Recovery

Upgrade and rollback can decode current receipts and cursors without a new
database, data rewrite, or second transaction.

## Interfaces and Dependencies

Use existing typing, database, query, signing and storage dependencies.
Introduce no new clock, retry policy, cache or global interface.

## Artifacts and Notes

- macOS Go 1.27.1 and isolated Docker using the repository's pinned tools,
  disposable PostGIS, Mailpit and a local HTTPS object store. Both baseline
  and candidate passed the same 327 tests and subtests without skips.
  The 11 original live OpenAPI response checks passed in each run.
- The two API revisions shared only one temporary fixture state. Publish,
  edit with explicit null, attach an observation, claim and release on the
  first revision. The other returned the same bytes for the same keys
  without another case or observation. Public list, reported-list,
  duplicate-distance and private history cursors kept their position and
  visibility in either direction. These checks were repeated with the old
  and new revisions swapped.
- Five v1 command payload digests matched #159. Application and transport
  checks exercised typed in-memory ports, scoped response shapes, point
  precision and field omission. The portable module has no driver,
  generated SQL or transaction package in its transitive dependencies.
- The native race checks and live assignment contention, authorization,
  moderation, rollback, operator leases and deadlines, notifications,
  media scope and deletion checks passed. The full synthetic restore
  recovered two allowed derivatives, excluded six ineligible derivatives,
  and verified the journal, cleanup and API readiness.
- The domain and adapter function bodies, schema and generated SQL and
  published contracts are unchanged. The transaction, reciprocal-write
  and contribution pin values are unchanged; only owner paths moved.
- The exact committed revision and PR review are separate merge gates.
  This evidence does not imply real accounts, provider, device or pilot proof.
