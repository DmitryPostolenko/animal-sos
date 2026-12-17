# ExecPlan 139: Let Geo own region policy inputs

Status: Completed

## Purpose / Big Picture

Give Geo the existing numeric rules of regional public-point precision and
maximum responder radius. Staff keeps request decoding, idempotency, scope and
audit, and calls a pure Geo value before creating the original receipt.

## Non-Goals / Out of Scope

No new geocoder, region entity lifecycle, provider/cache, access changes,
database change, storage behavior, SQL, PostGIS geometry, wire field changes,
deployment or pilot. Do not move validation after authorization or rewrite
legacy staff receipts.

## Progress

- [x] 2026-12-17: Trace the original numeric rules, digest, update semantics and database backstop.
- [x] 2026-12-17: Capture baseline behavior and delegate numeric normalization to Geo.
- [x] 2026-12-17: Prove old/new command parity, paired live coverage and race checks.

## Surprises & Discoveries

Staff HTTP currently validates and defaults both scalars. The Geo region
command owns polygon shape but deliberately forwards an omitted policy at
that level. The HTTP command hashes pointers after create defaults and preserves
nil on update; the lower adapter's insert and patch treat nil differently.

## Decision Log

- 2026-12-17: Keep the public wire structure and hashing point. Use a
  pure Geo contract value like the existing geometry values; no callback,
  new import direction, transaction dependency or second normalization layer.
- 2026-12-17: Preserve the existing lower-level behavior. PostgreSQL
  constraints and topology checks remain separate from input normalization.

## Outcomes & Retrospective

The original Staff HMAC digests were captured on #162. Candidate tests
match those values exactly for omitted/explicit create defaults and for three
different patch shapes. Both revisions reject null, no-op updates and invalid
bounds early; both preserve the inclusive lower/upper limits and authorization
order. Geo Coverage uses the same inclusive absolute radius predicate as
before for both proximity and responder-area checks.

The compiled API/Admin/PostGIS regional suite ran against base and candidate
with identical 17 named passes and no skips. An omitted-default create and
explicit-default replay using the same key returned the same region; patching
only the schedule retained both policy scalars. The existing region scope,
geometry validity, public projection, contacts, audit, Geo rate and timeout
scenarios also passed. The current lower Geo Save/SQL/PostGIS paths have no
diff. Native focused and real race-detector checks passed; exact commit
validation and review are separate merge gates.

## Context and Orientation

Staff inputs are read in `backend/internal/modules/staff/transport/http/regions.go`.
`directory.go` builds the original v1 request digest with the same command type.
Geo-owned `application/command/region.go` and `infrastructure/postgres/staff/regions.go`
continue forwarding policy as before; both columns also have database checks.
The pure value will live with the existing Geo `contract` values.

## Architecture

Only pure scalar bounds and defaulting move. Create with omission normalizes
to the same payload as explicit defaults. On patch, omitted values are nil
until serialization and storage; explicit values remain explicit. The
upstream checks for stray fields, null, empty patch, geometry coordinates,
key and auth retain the existing order.

## Plan of Work

Freeze original request digests, range edges, patch shape and existing real
staff create/replay. Expose Geo-owned inputs and let Staff call them in the
same slot before hashing.

## Concrete Steps

Capture fixture digests from the base. Add pure value tests and an invalid
request precedence check. Run the same isolated RegionalCoverage suite
against both revisions with an omitted-default create followed by explicit
defaults using the same caller and key.

## Validation and Acceptance

Compare exact legacy receipt digests, explicit/omitted patch fields and the
current authorization/error path. Verify inclusive edges, null/no-op behavior,
default replay and no change to persisted grid or radius on an unrelated
patch. Compare paired live outputs, run focused Go race and the ordinary
make pr-check on the exact commit.

## Risks and Mitigations

Defaulting after the digest would break deployed replay. Defaulting a patch
could overwrite existing coverage. Keeping the Staff wire and Geo storage
unchanged preserves both. Never treat this pure input as an authorization
decision or an integration with a provider.

## Idempotence and Recovery

The request format, namespaces, default values and storage are unchanged.
Revert this one source refactor without data or receipt changes.

## Interfaces and Dependencies

Staff builds a Geo numeric input from its existing scalar pointers and keeps
the normalized values in the same command. Geo coverage may reuse the
identical pure absolute radius predicate. No runtime dependencies are added.

## Artifacts and Notes

Validation uses only synthetic isolated snapshots and local services. No
deployed API, paid provider or live pilot is involved.
