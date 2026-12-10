# ASOS-021 — Participant blocking

Date 2026-11-25. The candidate was tested from base f5c5902 with Docker
PostgreSQL/PostGIS and Mailpit and synthetic accounts.

## Backend and API

- `make lint test-backend sqlc-check contract-check` passed. The OpenAPI
  checker validated 115 operations, 66 fixtures and 44 inline examples.
- `make test-integration` passed with migration 0012 and six block scenarios.
  The suite also reran mobile and staff authentication and all earlier case,
  responder and chat integration tests.
- Tests verified a scoped and directional edge, replay after an edge is removed
  or recreated, a safe projection of affected cases, multiple active assignments,
  and continued access for other potential responders. Unblocking left released
  assignments ended. A blocked participant lost the old private data and chat.
- Concurrent mobile claim, reciprocal block and message send scenarios passed.
  Pending and leased jobs from the pair became superseded. The operator outbox
  failure probe rolled back releases, the block, the receipt and delivery changes.
- Early full-suite attempts hit the email-verification cap shared by the synthetic
  case accounts. The final Compose case phase sets its own send and verification
  budgets to 160. The separate auth and regional phase uses the existing defaults.
- `make shell-check`, `make secret-check` and `make dependency-check` passed.

## Mobile

- `make mobile-check` passed 86 Android host tests, runtime locks, debug
  assembly and lint. Lint reported 14 warnings and one baseline suppression.
- `make ios-check` passed the unsigned iOS 27.2 simulator build and 90 tests.
  Kotlin/Native emitted nonfatal debug-symbol warnings.
- Shared tests cover counterpart proofs, block/unblock retries, the safe result
  projection and clearing loaded private case, assignment and chat state.
  The initial mobile test caught a response decoder that expected `items`
  instead of `affected_cases`. The final runs exercised the corrected field.

## Operating limits

The mobile action offers a current-account undo for the latest successful
block. Native interaction on physical devices, actual notification delivery
and the media pipeline have separate pilot checks.

## Android reporter blocks an assigned volunteer

On 2026-12-10, the paired scenario passed in Bulgarian and English on two
API 36 emulators. Both ran the scoped release from application source
`552135c` against local HTTPS, Mailpit and PostGIS. Each run used two fresh
accounts and a new case. The volunteer kept the assignment open throughout.

The reporter sent a chat message and received the volunteer's reply before
confirming the block. On the volunteer's original assignment screen, the same
case ID then showed the open status. The private description, exact point,
chat history and composer disappeared. Directions, release and claim actions
were absent from that screen.

The Docker suites `TestBlockPairIntegration` and `TestOperatorResponseIntegration`
passed all six blocking scenarios and eight operator scenarios. They cover
read and send denial for the former assignee, the atomic release and handoff,
and the staff queue's regional scope.

PostgreSQL recorded one assignment ended by the block and zero active
assignments on each case. Each release produced one processed
`operator_case_blocked` marker, one new dispatch job and one open
`assignment_handoff` task for that region and dispatch generation. A synthetic
regional moderator authenticated with email and TOTP. The staff API returned
HTTP 200 and both open tasks, matching the case and task IDs recorded for the
two blocks. Human acknowledgement and a physical-device run remain pilot
acceptance items.

The first attempt exhausted the reporter’s wait while preparing the second
account and its assignment. The paired run now starts the reporter's blocking step after the volunteer has
opened the assigned case. The app under test was the same in both runs.

### Reproduce on two emulators

Use a disposable [local pilot stack](../runbooks/private-pilot.md#local-docker-rehearsal)
with reporting enabled, a seeded and enabled pilot region, Mailpit and the
worker. Install the same [scoped Android rehearsal build](asos-040-android-pilot-case-journey.md#reproduce-locally)
and matching instrumentation APK on both emulators. Start with fresh app
data on both devices for each run. Set `reporter` and `volunteer` to their
respective adb serials and define this helper in both terminals.

```sh
probe() {
  serial=$1
  method=$2
  shift 2
  adb -s "$serial" shell am instrument -w \
    -e class "dev.animalsos.spike.PilotCaseJourneyTest#$method" \
    -e pilotBlockProbe true -e pilotPolicyMailpitPort 18444 "$@" \
    dev.animalsos.spike.test/androidx.test.runner.AndroidJUnitRunner
}
```

1. On the reporter emulator, run `probe "$reporter" publishesACaseForTheParticipantBlock`.
   Copy the emitted `PILOT_BLOCK_CASE` into `case_id` in both terminals.
2. In the volunteer terminal, run
   `probe "$volunteer" blockedVolunteerLosesPrivateChatOnTheOpenAssignment -e pilotBlockCase "$case_id"`.
   Leave this test running with its case open.
3. When the volunteer prints `PILOT_BLOCK_VOLUNTEER_READY` for that case,
   use the original reporter emulator and its saved session to run
   `probe "$reporter" reporterBlocksTheVolunteerAfterExchangingMessages -e pilotBlockCase "$case_id"`.

Require `OK (1 test)` for all three invocations. Query the regional staff
queue with an authenticated regional moderator using
`GET /api/v1/admin/operator-tasks?region_id={region_id}&kind=assignment_handoff&state=open`.
Match the returned case ID to `PILOT_BLOCK_CASE`.

This read-only query links the staff task to the release. Pass the published
case ID as the psql variable `case_id` and compare the returned task ID to the
staff response. Each run returned one row with case status `open` and
`handoff_open` true.

```sql
SELECT c.status, t.id AS task_id, t.resolved_at IS NULL AS handoff_open
FROM public.cases c
JOIN public.case_assignments a ON a.case_id = c.id AND a.end_reason = 'participant_block'
JOIN public.case_events e ON e.case_id = c.id AND e.assignment_id = a.id
    AND e.type = 'assignment_released' AND e.actor_id = c.author_id
JOIN public.outbox_jobs j ON j.event_id = e.id AND j.kind = 'evaluate_case_dispatch'
JOIN public.operator_tasks t ON t.case_id = c.id AND t.region_id = c.region_id
    AND t.dispatch_generation = j.dispatch_generation AND t.kind = 'assignment_handoff'
WHERE c.id = :'case_id'::uuid;
```
