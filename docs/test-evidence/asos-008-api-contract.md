# ASOS-008 API contract evidence

Date: 2026-11-07.

## Environment

- Base commit: `cc5aed9fb767d2746550d10f211fdc8387e7ddd8`.
- The validation ran against the ASOS-008 contract changes in a separate worktree.
- macOS 26.7.2 (arm64), Docker Engine 29.8.0, Docker Compose v5.5.1.
- The validator uses a digest-pinned Python 3.13.13 image and pinned dependencies.
  It runs as a non-root user without network access or write access to the contract.

## Result

```sh
make contract-check COMPOSE_PROJECT_NAME=animal-sos-asos008-check
```

Passed. OpenAPI 3.1 validation covered 114 operations. All 66 separate
fixtures and 42 inline examples passed. The checker resolves references,
validates JSON Schema definitions, checks staff session and CSRF declarations,
and requires 409 and 428 responses on versioned operations.

Fixtures cover public field exclusions, coarse and omitted points, a narrowed
release response, GPS confirmation, claim and version conflict shapes, the
If-Match integer boundary, stale assignment chat and area review conflicts,
assignment-bound chat and phone sharing, mobile refresh shapes, staff MFA/CSRF
shapes, complaint-owner reply projection and rejected client-supplied purchase amounts.

## Limits

The fixtures use synthetic data. Product handlers, SQL transactions, concurrent
claims, token rotation, access revocation and provider integration require
runtime tests in the corresponding tasks. This check used no external service
keys. The [API contract](../../contracts/openapi.yaml) and
[access](../adr/0002-api-and-access.md) and
[retry](../adr/0003-idempotency-and-refresh.md) decisions describe expected behavior.
