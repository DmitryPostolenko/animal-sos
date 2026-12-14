# Animal SOS: module-first backend layers and replaceable adapters

Status: Accepted (module-first; initial geo and public configuration slice)

## Intent

Keep one Go backend and one modular monolith. A developer should start with
a capability and immediately find the policy, use case, storage adapter or
HTTP endpoint. Do not let PostgreSQL, SQLC or Redis define an application's
interfaces. Keep current behavior, APIs and deployment. The physical pilot,
signing, staging and production are outside this work.

## Approaches

1. **Modules first, layers inside:** one backend-level `internal`; direct
   `application`, `domain`, `infrastructure`, and `transport` inside each
   capability where meaningful. Keep canonical cross-module contracts and
   enforce private package ownership in architecture checks after removing
   the nested Go import fence. Use the reference template's inward ports and
   adapter composition rather than copying its global directory tree.
2. **Global layers first:** closer to the template's path ordering, but
   harder to read and work on a capability as a unit. The owner explicitly
   chose module-first.
3. **Only rename folders:** improves navigation but leaves HTTP schemas in
   application, backend-specific constructors and persistence policy intact.

## Target shape

```text
backend/
  cmd/
  internal/
    app/                         # composition and process wiring
    modules/
      geo/
        contract/                # other modules may use stable operations/values
        application/query/       # data/side-effect ports owned by the consumer
        domain/                  # only if it owns real policy
        infrastructure/
          postgres/              # pgx, sqlc, PostGIS and driver error mapping
          cache/                 # optional read-repository decorator, if needed
        transport/http/          # HTTP input and output DTOs, errors, headers
      publicconfig/
        application/query/
        transport/http/
      cases/
        contract/
        application/{command,query}/
        domain/
        infrastructure/postgres/
        transport/http/
    platform/                    # technical components without module policy
    generated/sqlc/              # only DB adapters import generated queries
```

A module's composition root can assemble its internals. Other capabilities
use that owner's contract, not its application implementation or storage.
Only central wiring, or an explicitly declared driver-specific assembly
package reached from it, can choose drivers. A path move is not a reason to
introduce an empty domain, extra base repository, or general driver factory.

## Database and cache boundary

The local reference keeps a read repository contract in application and
binds a SQL implementation with a Redis cache-aside decorator of the same
contract. Copy this dependency direction, not the implementation or a new
framework. For a bounded directory query, inject a pure-Go port; implement it
with Postgres in existing runtime composition and exercise a separate fake
adapter through the same read path. A cache, if configured later, wraps an
eligible read port without a different API. Do not make Redis required or
cache live coverage toggles, permission/revocation, outbox, drafts, or expiring
contact eligibility by default. Define freshness and invalidation before
enabling any real cache.

Alternative adapters are possible at the port boundary, not automatically
compatible on write paths. PostgreSQL/PostGIS is the only supported durable
runtime here. An alternative must demonstrate spatial and transaction
semantics including lock order, single-winner claims, visibility and
idempotency, committed denials, and atomic audits and outbox writes. Keep
the existing shared Unit of Work; do not make separate transactions or
a portable-but-weaker lowest-common-denominator API.

## First integration slice

1. Migrate `publicconfig` and the related `geo` code to direct module layers.
   Replace duplicated facade/alias where it does not serve a boundary;
   separate the HTTP response projection from the query. Keep published
   route shape, nil/empty handling, status/error mapping, no-store and fresh
   coverage. For geo public query construction, inject narrow dependencies;
   do not introduce an extra production cache or database.
2. Before removing any nested import fence, enforce positive and negative
   import tests. Allow legacy layout only for the explicit untouched modules.
   Reject unknown layouts, a foreign module's implementation, transport to
   driver even via a helper, and caches reaching authorized commands. Keep
   route, operation, and reachability checks; do not reduce coverage to pass.
3. In a subsequent slice make replacement assignment policy (statuses,
   released and assigned events, notice intent) application/domain-owned;
   implement atomic SQL and generated IDs in infrastructure only. Keep the
   staff command on the same transaction and preserve replay digest format,
   grant revocation, one revision, outbox rollback and no intermediate dispatch.
   Then apply the proven pattern to remaining modules; remove the explicit
   legacy allowlist as migrations finish.

## Validation and exclusions

Baseline on repository main `4595760`: complete offline Go suite, isolated
PostGIS assignment/lifecycle scenarios, and 11 real OpenAPI responses passed.
Require the same gates after each meaningful move; add SQL-free injection,
dedicated wire mapping, architecture rejections, and parity for the current
PostgreSQL adapter. No migrations, public schema changes, mobile work,
actual alternate database rollout, active cache, real provider or staging.
