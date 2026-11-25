# ASOS-022 — Outbox and in-app notifications

Date 2026-11-25. The candidate used base 51c3fd8, a disposable PostgreSQL/PostGIS
database and Mailpit with synthetic accounts.

## Server and worker

- `make lint test-backend sqlc-check contract-check` passed. OpenAPI validation
  covered 115 operations, 66 fixtures and 44 inline examples.
- `make test-integration` passed the original suite, the controlled inbox and
  lease scenarios, and the smoke test through the running Compose worker.
- The controlled cases verified recipient isolation, equal-timestamp pagination,
  stable read acknowledgements, and link removal after a prior grant expires.
  Delayed chat never reached a blocked or replacement assignee.
- PostgreSQL lease checks covered concurrent claiming with SKIP LOCKED,
  expiration, the old lease token, replay after committed delivery, and the
  attempt limit. A simulated write failure rolled back inbox insertion and left
  the job eligible for backoff and retry. Exhausted jobs remained recorded.
- A separate Docker database upgraded from migration 0012 with seeded legacy
  outbox rows. Migration 0013 associated only unambiguous legacy grants, fenced
  a leased row, and kept the latest eligible dispatch generation while
  superseding the earlier dispatch.
- `make secret-check dependency-check` passed with no source leaks or
  high/critical dependency findings.

## Mobile

- `make mobile-check` passed 95 Android host tests, runtime locks, debug
  assembly and lint. Lint recorded 14 existing warnings and one suppression.
- `make ios-check` passed an unsigned iOS 27.2 simulator build and 99 tests.
  Kotlin/Native logged nonfatal debug-symbol and SQLite linker warnings.
- Shared tests covered account changes, stale case access, page retry, mark-read,
  and API DTO parsing and navigation. An initial Android attempt overlapped a
  focused Gradle run in the same worktree and failed writing the test results.
  The standalone check passed with the same source.
- Mobile regressions verify accepting an eligible case from the inbox with its
  displayed version, refusing stale views and duplicate taps, and reusing the
  same request after navigation during an ambiguous result.

## Operating limits

The worker delivers to the in-app inbox. Provider push, device validation,
operator escalation and requeue controls are separate pilot milestones.
