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

## Android publication conflict

The closed-pilot Android client freezes a report before sending it. To
exercise a changed retry, the local rehearsal changes a synthetic description
in transit for one attempt. The app continues to send its saved command.
This distinguishes the API's conflict response from an ordinary lost receipt.

The Android host test `DraftPublicationTest` covers both
`IDEMPOTENCY_KEY_REUSED` and `CLIENT_REQUEST_ID_REUSED`. With each response,
the controller kept the original pending command and withheld confirmation.
An attempted edit did not change the retry. Replaying the original command
with a successful response confirmed the case. All ten publication tests
passed with zero skipped.

The API 36 release rehearsal ran both phases of
`PilotCaseJourneyTest#keepsTheOriginalReportWhenAPublicationRetryConflicts`.
The first POST committed (201), but the test bridge truncated the receipt.
Android kept the description read-only and offered a retry. On the second POST,
the bridge kept the same key and changed only the synthetic description.
The real API returned 409 with `IDEMPOTENCY_KEY_REUSED`. Android directed the
reporter to My cases, where the original open case still had its original text.

After a force-stop, a new process restored the pending draft. One explicit
retry of the unchanged command returned 201 with the original case ID.
My cases contained one entry, and Report opened a new editable, empty draft.
All three database snapshots showed one case at version 1, one create receipt,
one creation event and one dispatch job. The original description survived.

To reproduce, use the [Android TLS rehearsal](asos-044-android-pilot-photos.md#rehearsal)
with the [receipt-loss setup](asos-040-android-pilot-case-journey.md#reproduce-locally).
Append `-f infra/compose.pilot-publication-conflict.yaml` after the journey
overlay and start from an empty database. Onboard
`demo-publication-conflict@example.invalid` as a reporter through local
Mailpit. Run the method with `pilotPublicationConflictPhase=submit` and the
rehearsal Mailpit port. At `PILOT_PUBLICATION_LOST_RECEIPT`, read the single
case ID from the fixture database and push a file containing that UUID to
`/sdcard/Android/data/dev.animalsos.spike/files/publication-original-id`.
After the submit phase passes, launch the app, force-stop it, then run the
method with `pilotPublicationConflictPhase=recover` and `pilotCaseId` set to
the original UUID. Both phases must report one passing test.

The separate Docker integration test in
[case creation](../../backend/internal/integration/case_creation_test.go)
also replayed the original after a conflict while its HTTP key was still
valid and checked the stored publication. The staged distribution build
still requires its own regression run.
