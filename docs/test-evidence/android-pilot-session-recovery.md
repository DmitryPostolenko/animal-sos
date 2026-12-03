# Android cold start with a saved reporter session

On December 3, 2026 an Android 16 / API 36 emulator ran the locally signed
pilot release against Docker, PostGIS and Mailpit. The baseline was
`ab10325`. The synthetic reporter had one published case and a separate
unsent draft with a unique description.

| Step | Observed on the pilot build |
|---|---|
| Cold launch offline | Report SOS showed the sign-in service unavailable message and offered **Try again**. The draft text, editor and publish action were unavailable. |
| Retry while still offline | The recovery action remained available. Help opened and returned to the report form. The English and Bulgarian messages and retry controls were exercised. |
| Restore connectivity and tap **Try again** | The existing session reopened the form. Its Details tab contained the original draft description and local-save status. My cases opened the original case ID. No email code was requested. |
| Inspect the Docker database | The reporter still had one published case. The original case had the same two outbox rows. |

The baseline release kept showing the draft-loading message after session
verification failed. Recovery required opening **Session help**. The report
form now displays the same error as Session help and offers its retry action
directly. The server must confirm the account before the app opens the draft.

A separate test build simulated a read failure in the Android pilot session
store. The form reported that secure session storage was unavailable. Retrying
kept the draft closed. Reinstalling the normal pilot build with its app data
intact restored the original draft.

## Repeat on a dedicated emulator

1. Use the [Android pilot configuration](asos-038-android-pilot-configuration.md)
   with the private local HTTPS API and Mailpit. Sign in as a synthetic reporter.
   Publish one synthetic case and note its case ID. Open a new draft, enter a
   distinctive synthetic description under **Details**, and wait for the
   local-save confirmation. Leave the draft unsent.
2. Confirm that the emulator can reach the rehearsal TLS listener and record
   its original airplane-mode and Wi-Fi settings. Disable the emulator's
   connectivity. Confirm two consecutive failures of
   `adb -s "$serial" shell toybox nc -z -w 1 10.0.2.2 18443` while the host
   can still fetch the Docker API configuration over trusted local HTTPS.
3. Force-stop the app on that emulator without clearing its data. Launch
   `dev.animalsos.spike/.MainActivity`. Observe the report form, tap its
   retry action while offline, then open Help and return. Restore the
   original radio settings, including if the check fails.
4. Confirm the emulator TCP probe succeeds. Tap **Try again** from Report
   SOS and compare the draft description and the reporter's case ID with the
   values from step 1. Compare the reporter's case count and the original
   case's outbox count before and after the rehearsal.

For the regression test, deliberately hold the HTTPS request open so the busy
state can be observed. Install the matching instrumentation APK and keep the
reporter signed in. Start with working emulator connectivity and a healthy,
dedicated Docker rehearsal. The subshell pauses its internal proxy while the
Android client times out, then restores it even if the test fails.

```bash
(
  set -e
  proxy_id=$("${stack[@]}" ps --status running -q proxy)
  test -n "$proxy_id"
  test "$(docker inspect -f '{{.State.Paused}}' "$proxy_id")" = false
  trap 'docker unpause "$proxy_id" >/dev/null' EXIT
  trap 'exit 1' HUP INT TERM
  docker pause "$proxy_id" >/dev/null
  adb -s "$serial" shell am force-stop dev.animalsos.spike
  adb -s "$serial" shell am instrument -w \
    -e class 'dev.animalsos.spike.PilotCaseJourneyTest#disablesReportRetryWhileAccountVerificationIsPending' \
    -e pilotSessionTimeoutProbe true \
    dev.animalsos.spike.test/androidx.test.runner.AndroidJUnitRunner
)
```

Require `OK (1 test)`. The retry control must be disabled during the request
and enabled again after timeout. The owner editor must remain unavailable.

The scoped DNS and test CA apply only to this local build. Physical-device
accessibility and recovery against tester-reachable HTTPS remain open.
