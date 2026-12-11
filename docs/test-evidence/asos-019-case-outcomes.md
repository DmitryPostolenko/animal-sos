# ASOS-019 — Case outcomes and coordination

Date: 2026-11-24. Base: 8011474. Server validation used disposable Docker
Compose with synthetic PostgreSQL, PostGIS and Mailpit data.

## Backend and staff console

- `make test-backend lint sqlc-check contract-check admin-check` passed.
  Contract validation checked 115 operations, 66 fixtures and 44 inline
  examples. The staff console passed typecheck, production build and eight tests.
- `make test-integration` passed the full suite, including previous authentication,
  regional coverage, case views, responder verification and concurrent claims.
- The lifecycle integration covers reporter completion and cancellation of open
  cases, assignee progress and completion, and a review receipt for an assigned
  cancellation or terminal reopen request. Queueing a review leaves the case
  version and assignment intact. Milestones are unique per assignment and type.
- Completion ends the active grant and records a concrete outcome. For seven
  days the closing assignee may see the summary and one safe closing event,
  subject to the current session and block policy. A former released assignee
  has no such grant. The original completion replay fails after reopening.
  The accepted list pages current assignments and permitted terminal summaries
  together. Regression checks cover the closed-field allowlist, block and expiry
  filtering, and cursor scope.
- Staff checks cover regional access and current MFA, explicit replacement with
  two assignment-linked events and no intermediate dispatch, reopening and
  version checks on both sides of a duplicate merge. Merge retains both
  histories. An injected target outbox failure rolls back both sides.

The first lifecycle probe exposed a reopening test assertion that counted the
staff-only request event and the actual reopening as one write. The revised
test checks them separately. The full suite also reached the shared IP send
quota during the final synthetic responder checks. The test script uses a
separate 120-send budget for the disposable case phase and preserves the
default budget in the authentication checks.

## Mobile

- `make mobile-check` passed 72 Android host tests, runtime dependency locks,
  debug assembly and lint. Lint retained baseline warnings and reported available
  dependency updates for unchanged settings.
- `make ios-check` passed the unsigned simulator build and 76 tests on iOS
  27.2. Kotlin/Native reported nonfatal debug-symbol linker warnings.
- Shared tests cover expected version headers, safe and private history parsing,
  receipt retry and removal of private fields after closure. The reporter detail
  retains the completion note, clears it when refreshed after reopening, and
  rejects the private payload on the anonymous path.

## Source checks

- `make secret-check dependency-check` passed locally in Docker. Gitleaks found
  no leaks in the source snapshot. Trivy reported no high or critical findings
  across the five dependency manifests and lockfiles.

## Operating limits

All inputs were synthetic and external provider keys were unnecessary. Manual
native UI interaction and physical-device checks have separate evidence.
Messaging, media and notification delivery are separate milestones.

## Stale progress on Android

An Android API 36 release and a regional moderator in Chrome used one ordinary
case with two available volunteers. Both qualified through signup and neither
had applied for specialist verification. Docker ran the API, worker,
PostgreSQL/PostGIS, Mailpit and a local HTTPS proxy. The proxy held only the
selected case's mobile progress requests while the moderator used the regular
staff endpoint.

### Regional replacement of an ordinary volunteer

On the baseline, the moderator could record **Specialist requested**. Replacing
the responder with another eligible ordinary volunteer returned HTTP 404.
The assignment code looked for candidates in the specialist application
queue, which excludes volunteers who have never applied. The case remained
in progress with its original assignment.

Candidate locking now uses the active account and the moderator's regional
scope. The existing case eligibility check runs in the same transaction.
The specialist review queue still includes only submitted applications.

### Device and database observations

The full run on the corrected API used a fresh database and the same Android
release. Both ordinary profiles still had verification status `not_applied`.

| Operation | Android and staff dashboard | Committed case state |
| --- | --- | --- |
| The first responder submits **On the way** and loses the response | Android reported a connection problem and offered **Retry original action**. The timeline already showed the milestone. Retry succeeded and the button disappeared. | Version 3, one departed event, one linked outbox job and one progress receipt. Retry used the same request body, version and idempotency key. |
| The responder submits **Arrived at the scene** while staff records **Specialist requested** | The device received HTTP 409 `VERSION_CONFLICT`, asked the responder to review the latest status and displayed the staff milestone. Private chat and navigation were still available. | The staff update advanced the case to version 4. The original assignment stayed active. The stale request added no event, outbox job or receipt. |
| The responder submits **Arrived at the scene** from the updated case while staff selects **Replace responder** | Chrome showed the new primary after reload. Android received HTTP 403 `ACCESS_DENIED` and displayed **Access to this case has changed**. The open screen lost the private landmark, exact location, chat and progress controls. The case disappeared from the former responder's accepted list and opened as public from Nearby. | Version 5, one active replacement assignment. The old responder's request added no milestone, outbox job or receipt. |
| The replacement submits **Arrived at the scene** through their authenticated API session | The API returned the case in progress. | Version 6. The only arrival event and its outbox job belonged to the replacement assignment. |

Android instrumentation passed in English. The final database contained two
assignment records, three distinct progress events and corresponding outbox
jobs, and two mobile progress receipts. The two staff writes were audited.

### Repeat the progress race

1. Follow the [local Android release setup](asos-040-android-pilot-case-journey.md#reproduce-locally).
   Append `infra/compose.pilot-journey.yaml` and then
   `infra/compose.pilot-progress.yaml` to the Compose files for this run.
   Start on a fresh database. The regional dashboard uses the regular
   loopback operator endpoint. Only the local mobile HTTPS endpoint passes
   through the rehearsal proxy.
2. Enable the synthetic region, enrol two available ordinary volunteers in
   range and publish a standard injured-dog case with the observation
   `visible_injury`, description `DEMO progress concurrency` and private
   landmark `DEMO progress landmark`. Have `demo-progress-first@example.invalid`
   claim it. Record the case ID and the second responder's ID. Arm the probe
   before starting the Android test. In the commands below, `stack` is the
   Compose command array for this project.

```sh
printf '%s\n' "$case_id" |
  "${stack[@]}" exec -T receipt-probe sh -c 'cat > /signals/case-id'
```

3. The first successful **Departed** response will be truncated after the API
   commits it. On retry, the probe records `/signals/departed-replayed` only
   if the request body, expected version and idempotency key are identical.
4. Prepare the operator's progress form and a fresh MFA code before the device
   submits **Arrived**. The probe creates `/signals/held-conflict` when that
   request reaches it. Save **Specialist requested** and create
   `/signals/release-conflict` inside the probe container. For the second
   **Arrived** attempt, prepare **Replace responder** with the second volunteer's
   ID. Wait for `/signals/held-replacement`, save the replacement and create
   `/signals/release-replacement`. Each hold expires after 12 seconds. A
   timeout invalidates that attempt.

Run the instrumentation on the dedicated emulator and issue its device signals
from another terminal. Wait for each named database or staff outcome before
sending the corresponding signal.

```sh
adb -s "$serial" shell am instrument -w \
  -e class 'dev.animalsos.spike.PilotCaseJourneyTest#retriesLostProgressAndReconcilesConflictsOnTheSameCase' \
  -e pilotProgressConflict true -e pilotCaseId "$case_id" \
  -e pilotPolicyMailpitPort 18444 \
  dev.animalsos.spike.test/androidx.test.runner.AndroidJUnitRunner
```

| After this observation | Create under `/sdcard/Android/data/dev.animalsos.spike/files/` |
| --- | --- |
| Android offers Retry and PostgreSQL has one departed event | `progress-retry-$case_id` |
| The replay marker exists and the operator's progress form is ready | `progress-conflict-$case_id` |
| The authorized conflict is confirmed and the replacement form is ready | `progress-replacement-$case_id` |

Use `adb -s "$serial" shell touch "$directory/$signal"` for each signal.
Read `/signals/result-conflict` and `/signals/result-replacement` inside the
probe. Once Android reports `PILOT_PROGRESS_OBSERVED` and `OK (1 test)`,
use the replacement's ordinary session to submit **Arrived** and verify the
assignment ID on the resulting event.
