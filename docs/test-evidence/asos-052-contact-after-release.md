# Contact consent after an Android volunteer replacement

On 12 December 2026 two independent Android API 36 emulators used the local
Docker API, PostGIS and Mailpit. The checkout started at `faf8148`. The
ASOS-052 changes cover the responder tab, instrumentation and coordination
script. The backend, consent API and assignment policy are unchanged.

## Account switch regression

The reporter kept one session. Both volunteers used the other device in
sequence. The first run stopped at `responder_region_picker` because both the
registration dialog and the underlying tab had a region selector. After
scoping the test to the active dialog, the second profile was saved, yet
`assignment_claim` timed out. The case was open with no active assignment.

The responder tab was loading the new account before its service area had
been saved. Saving registration while already on that tab did not re-enter
the screen. The tab now waits for the new profile setup dialog to close
before loading the profile and eligible cases. Existing volunteer profiles
are outside this condition. The replacement saw and claimed the case
without a manual refresh or a tab change.

## Observed assignment transitions

The first volunteer saw the number only after the reporter shared it.
The reporter then typed a different number without submitting it. Once
the editor was ready, the volunteer released the case. Their screen lost
the phone, private details, directions, chat and release control.

The replacement had the private point, writable chat and release control,
with no number. On the reporter's device the unsent edit was gone. Opening
the editor showed an empty phone field and a disabled share button. The
stored number could still be removed by the reporter. Only after the
reporter entered and shared it again did it appear on the replacement's
open screen.

A read-only observer recorded these states for the same case in PostGIS.

| Version | Event | Dispatch generation | Active assignments | Number stored | Sharing grants |
| --- | --- | --- | --- | --- | --- |
| 1 | Created | 1 | 0 | No | 0 |
| 2 | First claim | 1 | 1 | No | 0 |
| 3 | First consent | 1 | 1 | Yes | 1 |
| 4 | Released | 2 | 0 | Yes | 0 |
| 5 | Replacement claim | 2 | 1 | Yes | 0 |
| 6 | New consent | 2 | 1 | Yes | 1 |

Two distinct responders held the two assignments. The ended assignment
had no contact grant. There were six ordered events, two `case_assigned`
jobs and one each of `case_assignment_released` and `evaluate_case_dispatch`
for the release. These are internal jobs. No external delivery was tested.

## Reproduction

Use the [two-emulator setup](asos-051-live-contact.md#reproduction) with a
fresh database and fresh app storage. After installing both APKs and before
tearing down the project, run the replacement scenario in place of the
default command.

```bash
scripts/with-mobile-env.sh python3 scripts/android-live-contact.py "$reporter" "$volunteer" --replacement
```

The runner checks the case and sender of each signal. Expect `PUBLISHED`,
`CLAIMED`, `VISIBLE`, `EDITING` and `REPLACED`, then a passing result for each
device. Separate synthetic runner checks rejected the wrong role, a different
case and missing phases.

Both roles passed on the replacement run. On a fresh stack, both also passed
the default live withdrawal path after the shared test changes. The offline
Gradle tasks `:androidApp:assembleDebug`, `:androidApp:assembleDebugAndroidTest`,
`:composeApp:testAndroidHostTest` (154 passed, none skipped), `:androidApp:lintDebug`
and `:composeApp:compileKotlinIosSimulatorArm64` passed.

The Android checks used synthetic accounts and local email. The iOS check
was compilation only. Repeat AC-10 on a physical pilot build with staged
participants before accepting the release gate.
