# ASOS-018 — Atomic case assignment

Date: 2026-11-24. Base: b96ee11. Docker Compose used disposable PostgreSQL,
PostGIS and Mailpit with synthetic cases and accounts.

## Backend

- `make test-backend lint sqlc-check contract-check` passed. The contract
  validator checked 115 operations, 66 fixtures and 44 inline examples.
- `make test-integration` passed migrations and the existing authentication,
  region, case and responder suites, plus both assignment suites.
- Twenty authenticated eligible responders competed for one case. One received
  the participant projection. Nineteen received `CASE_ALREADY_ASSIGNED` with
  an error envelope. PostgreSQL recorded one active assignment.
- A claim waiting on the responder profile lock saw the committed suspension
  and failed before writing data. The tests also cover stale versions, pending
  verification, self-claim, bilateral blocks and paused eligibility.
- Claim and release roll back when an outbox insert fails. A successful
  release reopens the case and advances both version and dispatch generation.
  Replay requires the current session and preserves a single transition.
- Active assignment reads continue while the responder is paused. A release
  revokes exact data, private history cursors and phone consent. Replaying an
  old claim after reassignment returns at most the permitted public view.
- A compatible reporter edit commits in the current scope. An incompatible
  move leaves the existing point and assignment intact. Current-assignment
  consent controls phone disclosure. A staff decision releases incompatible
  assignments together and preserves compatible ones. A failed outbox insert
  rolls back the decision and releases.

The first integration run exposed an invalid optional organization name in the
pending application fixture. The corrected fixture and complete suite passed.

## Mobile

- `scripts/with-mobile-env.sh mobile/gradlew -p mobile --offline :composeApp:testAndroidHostTest :androidApp:checkAndroidRuntimeLocks :androidApp:assembleDebug :androidApp:lintDebug`
  passed with 67 tests. Android lint retained the existing target API, backup
  rules and app icon warnings.

- `ANIMAL_SOS_IOS_SIMULATOR=<simulator UDID> make ios-check` passed the debug
  simulator build and 71 tests on iOS 27.2.
- Shared tests cover current-assignee validation, expected version and
  idempotency headers, refresh before retry and clearing private detail.

## Operating limits

The November suite used synthetic data and checked the assignment outbox.
The December rehearsal below also checks worker delivery to the local inbox.

## Android volunteer offers

On 2026-12-10, two synthetic accounts selected both reporting and helping
during Android pilot registration. Each published an ordinary case in the same
region and service radius. The API 36 rehearsal used application source
`8e84892`, local HTTPS, Docker PostGIS and Mailpit. The scenario passed in
Bulgarian and English, each with fresh app data and a new pair of accounts.

- The volunteer opened their own report in My Cases and read its private
  description. The screen offered no claim action.
- After signing in again, each account saw the other account's case and its
  enabled claim action in the complete list of offers. Neither list contained
  the signed-in volunteer's case. One volunteer claimed the other report and
  could then read its private description.
- The volunteer's own case remained open at version 1, with zero assignments
  and zero assignment events. Its author received zero eligibility or assignment
  notices for it. The other eligible account received one opening notice for
  that case. The claimed case had one active assignment to the volunteer and
  one assignment event.
- In the separate Docker `TestCaseAssignmentIntegration` run, an approved
  volunteer directly claiming their own case received HTTP 403 `ACCESS_DENIED`.
  The case state, assignment, event and outbox counts stayed at their
  pre-request values.

The local inbox check covers worker-created records. Physical Android and
delivery through a configured push provider remain pilot gates.

For a repeat run, start a fresh [Android pilot rehearsal](asos-040-android-pilot-case-journey.md#reproduce-locally)
with reporting, the seeded pilot region and worker delivery enabled. Install
the matching instrumentation APK. Use clean app data for each locale.

```sh
adb -s "$emulator_serial" shell am instrument -w \
  -e class 'dev.animalsos.spike.PilotCaseJourneyTest#offersAnotherReportersCaseButExcludesTheVolunteersOwnCase' \
  -e pilotOwnCaseProbe true -e pilotPolicyMailpitPort 18444 \
  dev.animalsos.spike.test/androidx.test.runner.AndroidJUnitRunner
```

Require `OK (1 test)`. Set the psql variables `own` and `peer` to the emitted
`PILOT_OWN_CASE` and `PILOT_PEER_CASE`. Once the worker processes dispatch,
the expected unaligned result is `open|1|0|0|0|1|accepted|1|1`.

```sql
SELECT own.status, own.version,
       (SELECT count(*) FROM public.case_assignments WHERE case_id = own.id),
       (SELECT count(*) FROM public.case_events WHERE case_id = own.id AND type = 'assigned'),
       (SELECT count(*) FROM public.in_app_notifications WHERE case_id = own.id AND recipient_id = own.author_id
        AND type IN ('eligible_case_opened', 'eligible_case_reopened', 'responder_assigned')),
       (SELECT count(*) FROM public.in_app_notifications WHERE case_id = own.id AND recipient_id = peer.author_id
        AND type = 'eligible_case_opened'),
       peer.status,
       (SELECT count(*) FROM public.case_assignments WHERE case_id = peer.id AND responder_id = own.author_id AND ended_at IS NULL),
       (SELECT count(*) FROM public.case_events WHERE case_id = peer.id AND type = 'assigned')
FROM public.cases own JOIN public.cases peer ON peer.id = :'peer'::uuid AND peer.author_id <> own.author_id
WHERE own.id = :'own'::uuid;
```
