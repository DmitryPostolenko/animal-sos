# ASOS-028 account deletion and retention

Verified 2026-11-25 and 2026-11-26 using synthetic accounts and disposable
Docker databases and media storage. The full `make test-integration` suite
passed with separate core, media and deletion stacks. The deletion stack
starts with its own rate-limit counters and clones the recovery database
before opening API connections.

- Fresh migration, replay and forced rollback passed for versions 0020 and
  0021. Docker verified Go tests, formatting and vet, generated SQL, OpenAPI
  and shell checks.
- Real PostgreSQL and Mailpit exercised mobile and web proofs, shared send
  limits, expiry, incorrect attempts, concurrent confirmation, immediate
  session revocation and a rollback when the journal is unavailable.
- Staff checks exercised regional job isolation, global role enforcement,
  fresh MFA, a version conflict, idempotent confirmation, audit, and the
  operator handoff for an active assignment. The marked case returned a
  minimal staff projection. The Compose worker anonymized a synthetic
  account accepted through the API.
- The cleanup test exercised retry backoff, concurrent job acquisition,
  closed-case and audit retention boundaries, and physical removal of late
  media writes. It preserved unrelated cases and waited for the associated
  object cleanup records before completing.
- On an isolated copy of an older populated database, two replays preserved
  job IDs and deadlines, applied account, case, contact and access removals,
  and rejected corrupt and inconsistent records.
- The unchanged mobile clients passed 121 shared Android tests, build and
  lint and 125 shared iOS tests and simulator build. The tests exercise
  account deletion, clearing local credentials and drafts, and stale actions.
- The staff and public web builds passed 21 UI tests. A proxy smoke test
  exercised the public page and credential-stripping routes.

Independent backup and journal completeness, measured RPO/RTO, and the
signed-device and policy checks remain pilot gates.
