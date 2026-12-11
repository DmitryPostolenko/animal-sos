# ASOS-024 — Operator response and queues

Date 2026-11-25. The checks used disposable Docker Compose projects, PostGIS,
Mailpit and synthetic accounts and contacts. The branch starts at 95d50b1.

## Server and staff

- `make lint test-backend sqlc-check contract-check` passed for the initial
  candidate. The final timeline change was rechecked with backend lint, Go
  tests and OpenAPI validation.
- Eight focused PostGIS scenarios passed. They covered no candidates with an
  ineligible volunteer present, urgent and standard deadlines, a volunteer
  pausing before the deadline, a claim before the deadline, and an assigned
  case resuming activity. The reporter receives an in-app notice for a missed
  response or absent candidates.
- Staff tests covered filtering before pagination, staff-only timeline events,
  CSRF, fresh MFA, exact job identity, retry replay, audit and grant revocation.
  Push retries preserved the original expiry and refused a rotated binding,
  blocked pair or expired delivery. An expired lease appeared as retrying.
- The first combined integration run paired the newly added timeline
  assertion with an API container built before the timeline change. The
  focused run rebuilt the API and passed the complete operator suite.
- The next run reached the worker smoke after the new fixtures consumed the
  shared test verification budget. The expanded synthetic case phase now
  allows 200 attempts per IP. The default auth and regional checks run first.
- The final `make test-integration` passed end to end, including the
  active Compose worker smoke and the original migration and product suites.
- `make secret-check dependency-check` passed with no source leaks or
  high or critical dependency findings.

## Client checks

- `make admin-check` passed TypeScript, the production build and 10 UI tests.
  The added test verified the task-to-case navigation, reason, CSRF, fresh MFA,
  idempotency and visible requeue rejection.
- `make mobile-check` passed 104 Android host tests, runtime locks, the debug
  build and lint. `make ios-check` passed 108 shared tests and an unsigned
  iOS 27.2 simulator build.
- Client tests exercised region and response-state decoding, contact
  pagination, expiration, retry after network failure and a session change
  during lookup. Existing Docker regional contact tests verified the server's
  current and expired classifications.

## Operating limits

The worker defaults to 15 minutes for urgent reports and 60 minutes for other
reports. The settings in `.env.example` apply to the local worker. They control
internal signals. The existing lifecycle determines whether anyone accepted
the case. Local tests used synthetic contacts and in-app signals. Real contact
verification and pilot staffing remain open.

## When the only specialist is suspended

On the Android API 36 emulator, the reporter kept the accepted case open
while a regional moderator suspended the assigned wildlife specialist. The
worker's first search had found exactly one candidate. The second search
found none. There were no replacement offers.

| Stage | Observed result |
| --- | --- |
| Before suspension | The reporter saw **Accepted**, a chat input and **Request cancellation**. The case had one active assignment and the operator queue was empty. |
| After suspension | Without a tap or refresh the same detail showed **Open** and **No eligible responders were found.** The verified contacts section said the region had no currently verified contacts. Chat input disappeared. **Complete case** and **Cancel case** became available. |
| Reporter inbox | The reporter received one assignment-ended notice and one no-candidates notice. Opening the latter returned to the same open case. |
| Operator queue | The regional moderator saw two open tasks for this case and dispatch generation 2, **assignment handoff** and **no candidates**. Both linked to the case. The case detail offered manual assignment. An attempt to assign the suspended specialist with a reason and fresh MFA returned HTTP 403. |
| After the operator resolved **no candidates** | The dashboard showed that task as resolved and the handoff as open. The API, PostgreSQL and a refresh on Android still showed the same open case, version 3 on the server, with zero active assignments. No additional notification or assignment was created. |

The initial release notice attributed the change to the responder. The mobile
inbox now describes the end of the assignment without attributing a decision
to either participant. The English and Bulgarian labels were both checked on
the emulator against the same persisted notification.

In the baseline, a refused manual assignment showed only a staff-permissions
message. The updated dashboard asks staff to check both the responder’s
eligibility and their own assignment permissions. Chrome confirmed the new
message on the rejected assignment. The separate MFA rejection retained the
generic staff-access message in the admin test.

The full Android test passed in English on both runs. The Docker admin
checks passed typechecking, the production build, all 24 tests and Biome lint.

### Rehearsal setup

The December 11, 2026 rehearsal used a local HTTPS Android release, an API 36
emulator, and Docker services for the API, worker, PostgreSQL/PostGIS, Mailpit
and staff dashboard. Both the baseline on `1bf9aca` and the candidate run
started with a fresh database and an empty synthetic regional directory.
Physical devices, real contacts and external notifications were outside the run.

1. Enrol one available wildlife specialist in range. Approve the application
   and its service area in the regional dashboard before publishing the report.
2. Publish an injured-bird case from a different account. Wait for the first
   dispatch to find the specialist, then have that volunteer accept the case.
   Keep the case ID for the reporter and staff checks.
3. Leave the case assigned and the volunteer approved. Start the Android
   check below to coordinate the suspension with the reporter’s open screen.

### Repeat the Android and dashboard check

Use the [local pilot APK and matching test APK](asos-040-android-pilot-case-journey.md#reproduce-locally)
with an empty app session on the API 36 emulator, the synthetic reporter
`demo-handoff-owner@example.invalid` and the case ID from step 2. Start the test
before the moderator suspends the specialist.

```sh
adb -s "$serial" shell am instrument -w \
  -e class 'dev.animalsos.spike.PilotCaseJourneyTest#reportsNoCandidatesToTheAuthorAfterSpecialistSuspension' \
  -e pilotNoReplacement true -e pilotCaseId "$case_id" -e pilotPolicyMailpitPort 18444 \
  dev.animalsos.spike.test/androidx.test.runner.AndroidJUnitRunner
```

- At `PILOT_AUTHOR_WATCHING`, suspend the specialist through the dashboard
  from **Responder verification** with a fresh authenticator code.
  Leave the reporter's case detail open.
- At `PILOT_AUTHOR_REOPENED`, read the reporter's in-app notifications. For this single-release fixture, filter
  `GET /api/v1/notifications` by the case ID and the two types
  `responder_released` and `no_candidates` in the returned items. In another terminal, copy the
  two notification IDs to the emulator in that order (`local_fixture_dir` is
  a local temporary directory). The test opens the
  second notification and checks its destination.

```sh
directory=/sdcard/Android/data/dev.animalsos.spike/files
notices="$directory/author-notices-$case_id"
printf '%s\n' "$released_notice_id" "$no_candidates_notice_id" > "$local_fixture_dir/notices"
adb -s "$serial" push "$local_fixture_dir/notices" "$notices.tmp"
adb -s "$serial" shell mv "$notices.tmp" "$notices"
```

- At `PILOT_AUTHOR_OBSERVED`, filter the regional operator queue by the case's
  region and inspect both open tasks. Open the case and try **Assign responder**
  with the suspended specialist's ID, an operational reason and fresh MFA.
  Resolve just the **no candidates** task with a reason. Reload the dashboard
  and verify the **assignment handoff** is still open for the same case.
- Signal the reporter's test to refresh the case. Require
  `PILOT_AUTHOR_AFTER_RESOLUTION` and `OK (1 test)`.

```sh
adb -s "$serial" shell touch "$directory/operator-observed-$case_id"
```
