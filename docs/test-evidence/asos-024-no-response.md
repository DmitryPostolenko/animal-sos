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

## Assigning a specialist who becomes available later

On December 11, 2026, an API 36 emulator and the regional staff dashboard used
the same wildlife case through suspension, a period without candidates and a
manual assignment. The API, worker, PostgreSQL/PostGIS and Mailpit ran in Docker.

| Stage | Reporter on Android | Regional operator |
| --- | --- | --- |
| The first specialist was suspended | The case was open with no candidates. The regional contact directory was empty and chat had no input. | The queue contained separate no-candidates and assignment-handoff tasks. Resolving the first left the handoff open. |
| A different specialist received wildlife approval for the area | The open detail changed to **Waiting for a responder to accept** on its next successful refresh. Chat was still read-only. | The case was still open at version 3. One specialist was eligible and there was no active assignment. |
| The moderator assigned that specialist | The same open screen changed to **Accepted**. The waiting notice and contact panel disappeared. Chat became writable and the reporter could request cancellation. | **Open case** on the handoff led to **Assign responder**. The moderator entered the eligible responder ID, a reason and fresh MFA. The server confirmed the assignment. The original handoff appeared under **resolved** after reload. |

The assignment form took the responder's exact ID. After a full dashboard
reload, **Assigned to** identified the new volunteer by display name and ID.
PostgreSQL showed one active assignment, a different ID from the one ended by
suspension. Only the no-candidates task had a manual resolution in the audit.
The handoff closed on assignment. The reporter received a second, distinct
assignment notification. Opening it on Android returned to the same case and
the new conversation. The replacement could read the reporter's message.
The suspended volunteer's chat request returned HTTP 404.

### Status before assignment

On the baseline (`6ee81b2`), approval made the new specialist eligible to take
the case. The reporter's API and Android screen still showed the outcome of
the earlier dispatch, **No eligible responders were found**.

The participant read now uses current availability for an open case after its
dispatch wave has been evaluated. The original no-candidates notification
and operator record remain as history. In the rehearsal the case stayed in
dispatch generation 2. A change in eligibility alone sent no new offer and
created no assignment.

In a separate Docker project with controlled worker delivery, the late-candidate
test failed on the baseline API and passed after the change. The reporter's
detail and list agreed, and pausing the last candidate restored the
no-candidates state. The operator-response, case-view and assignment-policy
integration suites passed, along with Go lint, sqlc generation checks and
OpenAPI validation. The complete Android and dashboard sequence then passed on a
fresh database with the corrected API throughout. The device checks used local
HTTPS and in-app delivery.

### Repeat the check

1. Use the [local Android release and matching instrumentation APK](asos-040-android-pilot-case-journey.md#reproduce-locally)
   and the [single-specialist setup](#when-the-only-specialist-is-suspended).
   Publish from `demo-handoff-owner@example.invalid`, have the first specialist
   claim the case, then suspend that specialist. Wait for the worker to record
   no candidates. Keep the reopened case ID.
2. Start the reporter test in an empty app session. At `PILOT_LATE_WATCHING`,
   record the two regional task IDs and resolve only **no candidates** with
   a reason. Enrol an available second specialist in range and approve their
   wildlife capability and service area through the dashboard.

```sh
adb -s "$serial" shell am instrument -w \
  -e class 'dev.animalsos.spike.PilotCaseJourneyTest#authorSeesLateSpecialistApprovalAndStaffAssignmentOnTheOpenCase' \
  -e pilotLateSpecialist true -e pilotCaseId "$case_id" -e pilotPolicyMailpitPort 18444 \
  dev.animalsos.spike.test/androidx.test.runner.AndroidJUnitRunner
```

3. At `PILOT_LATE_WAITING`, open the case from the original handoff and assign
   the second specialist. Refresh the dashboard and look up both task IDs.
4. At `PILOT_LATE_CHAT_SENT`, find the reporter's new `responder_assigned`
   notification for the second assignment. The case ID also occurs in the first
   assignment's notice. Use the new ID. Write it atomically from another terminal
   so the Android test can open that specific notification.

```sh
directory=/sdcard/Android/data/dev.animalsos.spike/files
notice="$directory/new-assignment-notice-$case_id"
printf '%s\n' "$assigned_notice_id" > "$local_fixture_dir/assigned-notice"
adb -s "$serial" push "$local_fixture_dir/assigned-notice" "$notice.tmp"
adb -s "$serial" shell mv "$notice.tmp" "$notice"
```

Require `PILOT_LATE_OBSERVED` and `OK (1 test)`.

## An urgent case reaches the response deadline

On December 11, 2026, a reporter on Android API 36 and a regional moderator
in Chrome followed the same urgent case. The API, worker, PostgreSQL/PostGIS
and Mailpit ran in Docker. The configured urgent response window was 15 minutes.

The case was published at 12:57:01.321 UTC. One available, approved wildlife
specialist received the offer and left it unanswered. The reporter's inbox was
empty. The open case showed **Waiting for a responder to accept** and explained
that messaging becomes available after assignment. The regional queue contained
neither a no-response task nor a no-candidates task for the case.

PostgreSQL still showed no task 0.475 seconds before the deadline. At
13:12:01.947 UTC, 0.626 seconds after it, the worker created one regional
**no response** task. The reporter's **No response yet** inbox entry followed
at 13:12:01.953 UTC. There was still one eligible specialist and no assignment.

- **Reporter.** The case stayed open on screen. Its waiting text and read-only
  chat stayed visible. Opening Notifications showed **No response yet**
  without tapping Refresh. Opening that specific entry returned to the same
  case with the same waiting state. The English device test passed.
- **Operator.** The task appeared in the regional queue. **Open case** led to
  the original, unassigned case. The operator resolved the task with a reason.
  After reloading, the dashboard showed the same task under resolved and the
  same case still open. PostgreSQL confirmed one audited resolution, one
  no-response event and one reporter notice. Case version and dispatch
  generation both stayed at 1. The assignment and no-candidates counts stayed
  at zero.

This rehearsal covered local in-app delivery. Regional staff coverage,
tester-reachable HTTPS and push delivery require pilot verification.

### Repeat the urgent deadline check

1. Start a fresh Docker pilot stack with the default urgent response window
   and an Android release configured for its local HTTPS endpoint. Use the
   [rehearsal setup](asos-040-android-pilot-case-journey.md#reproduce-locally).
2. Have one available volunteer apply to handle wildlife in the test region.
   Approve the capability and service area through the staff dashboard. Publish
   an urgent bird case inside that area as `demo-handoff-owner@example.invalid`.
   Leave the offer unanswered. Record the case ID. For that case, read
   `floor(extract(epoch FROM due_at) * 1000)::bigint` from
   `case_response_observations` as `deadline_epoch_ms`.
3. Start the Android instrumentation with clean app data before the deadline.
   At `PILOT_URGENT_WATCHING`, the reporter has signed in and opened the
   case. In the regional dashboard, check that there is no open no-response
   task for that case. Leave both sessions running.

```sh
adb -s "$serial" shell am instrument -w \
  -e class 'dev.animalsos.spike.PilotCaseJourneyTest#notifiesTheAuthorWhenAnUrgentCaseRemainsUnclaimed' \
  -e pilotUrgentNoResponse true -e pilotCaseId "$case_id" \
  -e pilotDeadlineEpochMs "$deadline_epoch_ms" -e pilotPolicyMailpitPort 18444 \
  dev.animalsos.spike.test/androidx.test.runner.AndroidJUnitRunner
```

4. Let the real worker process the deadline. Find the
   reporter's `no_response` notification ID and pass it to the test. Use
   a temporary file and rename it on the device after the transfer.

```sh
directory=/sdcard/Android/data/dev.animalsos.spike/files
notice="$directory/urgent-no-response-$case_id"
printf '%s\n' "$notice_id" > "$local_fixture_dir/no-response-id"
adb -s "$serial" push "$local_fixture_dir/no-response-id" "$notice.tmp"
adb -s "$serial" shell mv "$notice.tmp" "$notice"
```

5. Require `PILOT_URGENT_OBSERVED` and `OK (1 test)`. In the
   dashboard, follow the no-response task to its case, then resolve that
   task with a reason. Reload the queue and confirm the original task is
   resolved. Verify the case status and the assignment, task and notification
   counts in the disposable database.
