# ASOS-013 — Case publication

Date: 2026-11-24. Base: 37774bb. The tests use synthetic inputs, isolated
Docker Compose services, PostgreSQL/PostGIS and Mailpit.

## Verification

- The contract check validates the API and wire fixtures, including the UGC
  version and publication responses. The SQL generation check confirms the
  committed bindings match the migration and queries.
- Backend tests cover strict input, normalized commands and private projection.
  Lint, the secret scan and the dependency scan passed.
- The Compose integration check exercises migration replay and rollback and
  runs the identity, staff and regional suites. It checks that enabled
  coverage alone cannot enable publication when the report flag is off.
- The publication suite creates reports without photos through authenticated
  HTTP requests. It exercises stale document versions, location validation,
  the rolling limit, replay after a lost response and disabled coverage,
  concurrent retries, and reuse of the draft ID after the HTTP key expires.
- The suite checks missing or inaccessible related cases, removes newly
  inaccessible related IDs from replay, and denies replay after the session
  or account is revoked.
- Database checks confirm a single case, location, private details row, event
  and pending outbox job. An injected outbox insert error leaves all six
  tables, including the idempotency table, unchanged. Sensitive cases omit
  the public point. The outbox references the event and carries no report text
  or exact location.

## Operating limits

Reporting is opt-in through ANIMAL_SOS_REPORTS_ENABLED and requires eligible
coverage. Preserve the case-create HMAC key with its database volume so
existing draft digests remain usable after restart or restore. The worker
prunes expired HTTP key records. Dispatch delivery, browsing and mobile
publication are separate milestones.
