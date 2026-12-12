# Consent withdrawal on an open Android assignment

On 12 December 2026 two API 36 emulators ran debug APKs from `3f1b57c` plus
the ASOS-051 instrumentation changes. They used separate app storage, a
disposable Docker API, PostGIS and Mailpit. The probe never signs out or
refreshes the volunteer's detail after the claim.

## Observations

The reporter published an ordinary case. The volunteer registered, claimed
that case and saw private assignment controls without a phone number. The
reporter then shared a synthetic number. Once the volunteer had scrolled the
number into view, the reporter used the removal action. The number disappeared
from the still-open detail. At each checkpoint the same case reference,
private point, writable chat and release control were present together.

| Database checkpoint | Case version | Active assignments | Sharing enabled | Number stored |
| --- | --- | --- | --- | --- |
| Published | 1 | 0 | No | No |
| Shared after claim | 3 | 1 | Yes | Yes |
| Withdrawn | 4 | 1 | No | No |

Read-only checks found one assignment in total and four events in order
(`created`, `assigned`, `case_updated`, `case_updated`). The final case was
still accepted. Consent removal did not release the volunteer. This exercises
the local AC-21 privacy boundary. The UI refresh is asynchronous. The test
allows up to 60 seconds for a change and makes no instantaneous delivery claim.

## Reproduction

Use two clean, disposable English or Bulgarian emulators with the Android SDK
platform tools on the path. Keep the development API and Mailpit ports free.
Start an unused Compose project. A local network override is fine if the Docker
address pool is exhausted. Do not direct the seed or cleanup at a shared stack.

```bash
export ANIMAL_SOS_REPORTS_ENABLED=true ANIMAL_SOS_WORKER_DELIVERY_ENABLED=false ANIMAL_SOS_PUSH_MODE=off
dc=(docker compose -p "live-contact-$$" -f infra/compose.dev.yaml)
"${dc[@]}" up --build --wait api
"${dc[@]}" run --rm seed
"${dc[@]}" exec -T postgres psql -X -U animalsos -d animalsos -v ON_ERROR_STOP=1 \
  -c "UPDATE public.service_regions SET enabled=true WHERE id='00000000-0000-4000-8000-000000000001' AND name='DEMO Region' AND NOT enabled"
scripts/with-mobile-env.sh mobile/gradlew -p mobile --offline \
  :androidApp:assembleDebug :androidApp:assembleDebugAndroidTest
reporter=emulator-5594
volunteer=emulator-5592
for serial in "$reporter" "$volunteer"; do
  adb -s "$serial" install -r mobile/androidApp/build/outputs/apk/debug/androidApp-debug.apk
  adb -s "$serial" install -r mobile/androidApp/build/outputs/apk/androidTest/debug/androidApp-debug-androidTest.apk
done
scripts/with-mobile-env.sh python3 scripts/android-live-contact.py "$reporter" "$volunteer"
"${dc[@]}" down --volumes
```

Replace the example serials with those of the dedicated emulators.
The [runner](../../scripts/android-live-contact.py) waits for publication,
claim and visibility in that order. It checks that all signals refer to the
same case and passes only empty receipt files to the reporter. The two
[Android tests](../../mobile/androidApp/src/androidTest/kotlin/dev/animalsos/spike/PilotCaseJourneyTest.kt) use the same method with different
roles. Both returned a successful instrumentation status. The runner also
rejected identical serials and a non-emulator argument.

## Server check

On another fresh Compose API with reports enabled, this focused test passed
inside Docker. It covers mismatched assignments, witness exclusion, consent
withdrawal and a replay after a replacement claim.

```bash
dc=(docker compose -p "contact-policy-$$" -f infra/compose.dev.yaml)
"${dc[@]}" up --build --wait api
"${dc[@]}" run --rm --no-deps --build case-publication-test \
  go test ./internal/integration -count=1 -v \
  -run '^TestCaseAssignmentPolicyIntegration$/^reporter_edits_and_consent_use_the_current_assignment$'
"${dc[@]}" down --volumes
```

No real contacts, notifications or hosted services were used. Physical
distribution builds and scoped access on staging remain open.
