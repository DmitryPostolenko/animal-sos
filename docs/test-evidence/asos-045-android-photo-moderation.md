# ASOS-045 — Photo moderation in the operator console

## Local setup

On 2026-12-01 the API, worker, libvips worker, private HTTPS media store,
PostGIS, Mailpit and admin dashboard ran in an isolated Docker Compose project.
The Android 16/API 36 Play ARM64 emulator used the scratch release, scoped
test CAs and local signer from the [photo rehearsal](asos-044-android-pilot-photos.md).
The source base was `1db36ff`.

Follow the setup and APK installation in that rehearsal. For the steps below,
use its Compose `stack` array with the media overlay, enable the DEMO region,
and leave the photo decision to the operator console.

In a fresh project, create a separate synthetic account through email sign-in.
Provision its first staff grant with
`"${stack[@]}" run --rm --no-deps admin-bootstrap --email "$staff_email"`.
Open the operator origin at `http://localhost:18089` in a browser. Sign in
using the staff email code from Mailpit, enroll a local authenticator, and
verify the MFA code. Open **Moderation → Photos**. The tested session used
the initial administrator role.

## Android and browser steps

Use an empty emulator gallery and clean app data at the start. Keep the same
responder signed in and the case assigned throughout the three phases. Each
Android invocation should finish with `OK (1 test)`.

```sh
runner=dev.animalsos.spike.test/androidx.test.runner.AndroidJUnitRunner
suite=dev.animalsos.spike.PilotCaseJourneyTest
adb -s "$serial" shell am instrument -w -e class "$suite#preparesPendingPhotoForStaffModeration" \
  -e pilotModerationPhase pending -e pilotPolicyMailpitPort 18444 "$runner"
```

1. **Pending.** The app uploads a generated photo marked extreme. Its reporter
   opens it. The volunteer claims the case and sees no photo action. Set
   `case_id` and `photo_id` to the emitted `PILOT_MODERATION_CASE` and
   `PILOT_MODERATION_PHOTO` values.
2. **Allow.** Refresh the dashboard photo queue and select the pending row for
   those IDs. Choose **Allow restricted photo access**, select **extreme**, enter
   a synthetic reason and a fresh authenticator code, and confirm. Wait for
   **Restricted photo access saved.** Run the command below with `phase=allowed`.
   The assigned volunteer opens the same processed photo and the test checks
   that the decoded image is displayed.
3. **Block.** Open the same queue row, now marked **allowed restricted**.
   Choose **Block photo**, select **prohibited**, enter a synthetic reason and
   a fresh authenticator code, and confirm. Wait for **Photo blocked.** Run
   the command with `phase=blocked`. The app reopens the accepted case and
   verifies the assignment controls are present while the photo, open action
   and viewer controls are absent.

```sh
adb -s "$serial" shell am instrument -w -e class "$suite#checksAssignedVolunteerAfterStaffDecision" \
  -e pilotModerationPhase "$phase" -e pilotCaseId "$case_id" -e pilotPhotoId "$photo_id" "$runner"
```

## Results

The browser submitted both decisions and received HTTP 200 for each. All three
Android phases passed. A read-only PostGIS check found a live assignment media
grant immediately after the allowed phase. After the block, the same photo
had two staff moderation audit entries, zero mobile media grants and zero rows
in the current volunteer's photo projection. The assignment remained active.

The Docker `TestModerationMediaIntegration` suite also checks the authenticated
byte stream. It reads a processed image under an active grant, blocks the
image through the staff API, then repeats the stream read and requests a new
grant as the same responder. Both requests must return HTTP 404. Run the
media integration fixture with reporting enabled, the isolated internal HTTPS
store and the media worker paused for deterministic fixture processing:

```sh
"${media_compose[@]}" run --rm --no-deps --build -e ASOS_MODERATION_MEDIA=1 media-test \
  go test -count=1 -v ./internal/integration -run '^TestModerationMediaIntegration$'
```

The blocked Android check covers a freshly loaded case. An image already
decoded on an open screen has its own viewer lifetime. Hosted storage and
physical device acceptance remain separate checks.
