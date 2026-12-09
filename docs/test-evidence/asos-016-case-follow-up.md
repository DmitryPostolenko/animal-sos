# ASOS-016 — Case follow-up

Date: 2026-11-24. Base: 063bc18. Checks use the feature branch and synthetic
data in disposable Docker Compose with PostgreSQL, PostGIS and Mailpit.

## Backend and contract

- `make test-backend contract-check lint sqlc-check` passed. The contract
  validator checked 115 operations, 66 wire fixtures and 44 inline examples.
- `make test-integration` passed, including fresh and replayed migrations,
  mobile and staff authentication, regional coverage, read-only publication,
  case creation, views and the new follow-up suite.
- The duplicate suite checks the 299 m and 301 m boundaries, public versus
  exact coordinates, observation age, pagination, filter-bound cursors and
  current public visibility. A separate submission creates an independent case.
- Following is unique under competing requests. Unfollow removes only the
  authenticated caller's relation and returns the same result for an absent
  relation and an inaccessible case.
- The observation suite checks private reporter history, safe read projections,
  idempotent receipts, conflict on changed input, and current session, region and
  case visibility on replay. An injected failure when writing the retry record
  rolls back the observation, private event and follow together.

The initial geography fixture call failed because PostGIS exposed two overloads.
The final fixture casts the distance and bearing to double precision. All
integration scenarios pass with that fixture.

## Mobile

- `scripts/with-mobile-env.sh mobile/gradlew -p mobile --offline :composeApp:testAndroidHostTest :androidApp:checkAndroidRuntimeLocks :androidApp:assembleDebug :androidApp:lintDebug`
  passed with 56 tests. Android lint reported the existing target API, backup
  rules and app icon warnings.
- `ANIMAL_SOS_IOS_SIMULATOR=<simulator UDID> make ios-check` passed the debug
  simulator build and 60 tests on an iOS 27.2 simulator.
- Shared tests cover approximate lookup input, candidate allowlists, account and
  draft changes, and retrying an uncertain observation with the same command.
  HTTP tests check the required status and safe response fields.

## Operating limits

The server compares the public point to the mobile client's approximate center.
A matching situation can fall outside the hint radius. Follow-up uses the
current signed-in account. Mobile holds the observation retry in memory during
the current session. Backend idempotency keys are valid for 24 hours.

The November checks covered HTTP, database behavior and shared mobile logic.
The Android rehearsal below adds native interaction. Physical-device acceptance
and delivery through a configured notification provider remain open.

## Android witness observation

On December 9, 2026, an Android API 36 emulator ran a locally signed pilot
build from `877a4f5` against Docker, PostGIS and Mailpit over local HTTPS.
Bulgarian and English runs each started with fresh app data and three new
synthetic accounts.

1. The reporter published a case and opened its private description and exact
   location. In a separate draft, the witness confirmed a nearby point, selected
   the original case from the duplicate suggestions and submitted a note. The
   app confirmed both the saved observation and the public update subscription.
2. The volunteer claimed the case and sent a chat message. After signing in
   again, the witness opened the same public case and saw the assignment event.
   The screen withheld the chat, the message, the reporter's email, private
   description, exact point, directions and private observation text.
3. The reporter signed in again and read the witness note in the case history
   and the volunteer's message in the chat. In each run, the database contained
   one observation, one follow from that observation, one participant-only
   event and one observation receipt. The witness had published zero cases
   and held zero assignments. The active volunteer had sent one message.

The separate Docker assignment-consent test checks phone sharing. After a
witness posted an observation, the reporter shared a synthetic phone number
with the current assignee. An authenticated read returned the number to that
assignee and withheld it from the witness.

Use the [Android pilot rehearsal](asos-040-android-pilot-case-journey.md#reproduce-locally)
with reporting enabled, an enabled seeded region and the matching instrumentation
APK. Start with clean app data on a dedicated emulator for each locale.

```sh
adb -s "$emulator_serial" shell am instrument -w \
  -e class 'dev.animalsos.spike.PilotCaseJourneyTest#addsAWitnessObservationFromADuplicateSuggestion' \
  -e pilotWitnessProbe true -e pilotPolicyMailpitPort 18444 \
  dev.animalsos.spike.test/androidx.test.runner.AndroidJUnitRunner
```

Require `OK (1 test)`. Pass the emitted `PILOT_WITNESS_CASE` as the psql
variable `case_id` on the rehearsal database. Both runs returned
`accepted|1|observation|1|1|1|0|0|1` in unaligned output.

```sql
SELECT c.status,
       (SELECT count(*) FROM public.case_observations WHERE case_id = c.id),
       f.source,
       (SELECT count(*) FROM public.case_follows WHERE case_id = c.id AND user_id = o.author_id),
       (SELECT count(*) FROM public.case_events e WHERE e.case_id = c.id AND e.id = o.event_id
        AND e.type = 'observations_added' AND e.visibility_class = 'participant' AND e.safe_payload = '{}'::jsonb),
       (SELECT count(*) FROM public.idempotency_records WHERE case_id = c.id AND observation_id = o.id),
       (SELECT count(*) FROM public.cases WHERE author_id = o.author_id),
       (SELECT count(*) FROM public.case_assignments WHERE case_id = c.id AND responder_id = o.author_id),
       (SELECT count(*) FROM public.case_messages m JOIN public.case_assignments a ON a.id = m.assignment_id
        WHERE m.case_id = c.id AND a.case_id = c.id AND a.ended_at IS NULL AND m.sender_id = a.responder_id
        AND m.sender_id <> o.author_id)
FROM public.cases c
JOIN public.case_observations o ON o.case_id = c.id AND o.author_id <> c.author_id
JOIN public.case_follows f ON f.case_id = c.id AND f.user_id = o.author_id
WHERE c.id = :'case_id'::uuid;
```
