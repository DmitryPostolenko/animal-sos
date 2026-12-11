# ASOS-023 — Device push and notification links

Date 2026-11-25. Local checks used disposable PostGIS and Mailpit, synthetic
device tokens and a recording transport.

## Server

- `make lint test-backend sqlc-check contract-check shell-check` passed.
  The OpenAPI check covered 116 operations, 66 fixtures and 44 inline examples.
- `make test-integration` passed against the Compose API and worker.
  The device suite covered current-installation checks, ownership, token
  encryption, stable binding IDs, rotation, logout and logout-all, and
  revocation on a provider's unregistered result. A stale result did not
  disable a replacement token.
- The recording transport captured only safe data and identifiers. Tests
  covered late delivery after visibility, block, expiry or preference changes.
  Notification detail rechecks current access when a recipient opens a link.
- Adapter tests used a local HTTP endpoint for Firebase payload construction and
  response handling. No real Firebase or APNs request was sent.
- `make secret-check dependency-check` passed with no source leaks or high or
  critical dependency findings.

## Mobile

- `make mobile-check` passed 101 Android host tests, runtime dependency
  locks, debug assembly and lint. Three native instrumentation tests passed on
  Android API 36. They covered the unconfigured adapter, Firebase auto-init and
  parsing a typed activity intent once.
- `make ios-check` passed an unsigned build and 105 shared tests on the iOS
  27.2 simulator. Two hosted XCTest cases confirmed configuration-free startup
  and typed notification IDs. The installed Firebase SDK emitted deprecation
  warnings for the registration-token methods used by its current mode.

Shared tests exercise registration, token refresh, retry, opt-out and
session changes. Inbox tests distinguish foreground refresh from a user tap,
require a typed notification ID, and recheck authorization before navigating.

## Operating limits

Local Compose defaults to push mode `off`. `recording` uses synthetic delivery.
A configured environment selects `fcm` and supplies a Firebase project and
Google application credentials to the worker. The API and worker use the same
separate key for device tokens. Server provider acceptance does not mark an
inbox item read. A previously accepted push may arrive after access changes.

Signed Android and iOS tests with authorized Firebase/APNs configuration must
still cover real registration and delivery in foreground, background and cold
start, as well as denied permission and provider token rotation.

## Android inbox with notifications denied

On December 11, 2026, an Android API 36 emulator ran a locally signed pilot
release without Firebase configuration. The API, PostGIS, Mailpit and worker
ran in Docker. Worker push mode was off.

In Android Settings, the tester enabled **All Animal SOS notifications** for
the installed app, signed in an ordinary volunteer, then disabled the system
switch. The release test checked both the `POST_NOTIFICATIONS` permission and
`NotificationManager.areNotificationsEnabled()` in each state. The empty
inbox remained accessible and showed **Push is unavailable in this build**.
There was no push enable or disable action.

While the volunteer had that inbox open with notifications denied, another
account published an ordinary case in range. The worker created one
`eligible_case_opened` entry. The volunteer tapped **Refresh** and saw one
unread **New case you may be able to help with**. Opening it led to the
current case with **Accept case** available. Returning to the inbox showed
the entry was still unread. **Mark as read** acknowledged that entry.
After a force-stop and a new application process, the volunteer was still
signed in. The permission was still denied, the same notice was read and
it opened the same available offer. The API and database retained the
original read timestamp. All three instrumentation phases passed.

The case stayed open at version 1, with no assignment. The dispatch job ran
once. There were zero device bindings, outbound push jobs, attempts or
successful pushes.

### Invalid token on the local worker

In a separate Docker fixture, a local transport returned `UNREGISTERED`
for a synthetic token. The worker marked the job failed, disabled the binding
and queued no push for the next notification. Both inbox entries stayed
unread. Explicitly marking the original entry read returned HTTP 204 and
left the newer entry unread. The full device push integration suite passed.

The real OS permission switch was exercised on the unconfigured APK.
The configured adapter's permission prompt and live provider delivery remain
pilot checks. A separate Android host test drove the denied callback and
confirmed that the shared controller posted no token. The three
`PushConfigurationTest` instrumentation checks passed on the same release.

### Repeat the denied-notification check

Use one API 33+ emulator, a [local pilot release and matching instrumentation
APK](asos-040-android-pilot-case-journey.md#reproduce-locally), Mailpit and a
Docker worker with push off. Start with fresh app data. Enrol
`demo-denied-volunteer@example.invalid` as an available ordinary volunteer in
the synthetic region. Start with an empty inbox and no push binding.

```sh
probe() {
  phase=$1
  shift
  adb -s "$serial" shell am instrument -w \
    -e class 'dev.animalsos.spike.PilotCaseJourneyTest#keepsTheEligibilityInboxAvailableWhenSystemNotificationsAreDenied' \
    -e pilotDeniedPushPhase "$phase" -e pilotPolicyMailpitPort 18444 "$@" \
    dev.animalsos.spike.test/androidx.test.runner.AndroidJUnitRunner
}
```

1. In Android Settings, enable notifications for the installed app and run
   `probe allowed`. Then disable notifications in Settings and run
   `probe receive` without clearing the signed-in account.
2. At `PILOT_DENIED_EMPTY`, publish a matching ordinary case from a different
   account. Wait for the worker to create the volunteer's in-app entry. Write
   the case ID and its exact notification ID on two separate lines and pass
   them to the running test by renaming the completed file on the device.

```sh
directory=/sdcard/Android/data/dev.animalsos.spike/files
printf '%s\n' "$case_id" "$notice_id" > "$local_fixture_dir/denied-inbox-ids"
adb -s "$serial" push "$local_fixture_dir/denied-inbox-ids" "$directory/denied-inbox-ids.tmp"
adb -s "$serial" shell mv "$directory/denied-inbox-ids.tmp" "$directory/denied-inbox-ids"
```

3. After the read acknowledgement, force-stop the app without clearing its
   data. Run `probe restart -e pilotCaseId "$case_id" -e pilotNoticeId "$notice_id"`.
   Verify the permission state and live notice on the device and the persisted
   read timestamp and delivery counts in PostgreSQL. Require `OK (1 test)`
   in all three phases.
