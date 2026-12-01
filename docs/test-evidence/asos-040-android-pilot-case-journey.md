# ASOS-040 Android pilot case journey

## Local results

Date 2026-12-01. Base `63de79f`. Docker Compose, PostGIS, Mailpit and a
single Android API 36 emulator with three synthetic accounts. The scratch
pilot release used test CA trust and a DNS mapping for the rehearsal.

- The reporter retried publication after a lost receipt. An ordinary
  volunteer chose both onboarding intents, claimed the same standard case,
  saw the exact point and retried a chat message after a lost receipt.
- A signed-in unrelated account saw the public case without exact coordinates,
  the description, directions or chat. The reporter read the volunteer's
  message and sent a reply. The volunteer read it before release, after which
  the protected point, directions and chat were absent from that view.
- The reporter closed the case with `assistance_provided`. PostGIS showed one
  case for that reporter, one create receipt, one each of creation, assignment,
  release and completion, and one dispatch job each for creation and release.
  There were two messages from two senders, two message events and two message
  outbox jobs. One assignment ended and no assignment remained active.
- The Docker `TestCaseAssignmentIntegration` and `TestCaseMessagesIntegration`
  suites passed, including HTTP access checks, write retries and release
  revocation. The existing Android policy acceptance and publication test passed
  with the shared Mailpit helper.
- API policy revisions matched the fixture. Tester HTTPS returned 404 for the
  operator, readiness and Mailpit paths and for the old probe health path.
  The default rehearsal Caddy configuration still points directly to its API
  ingress. The previous publication probe remains available in its original mode.

Live HTTPS and access grants, distribution signing and physical-device
acceptance remain open.

## Reproduce locally

Start with the [private pilot rehearsal](../runbooks/private-pilot.md#local-docker-rehearsal)
using synthetic policy revisions, reporting enabled and an unused Compose
project. Append `-f infra/compose.pilot-journey.yaml` to the rehearsal stack.
The fixture forwards to the existing restricted tester ingress and truncates
one committed create or chat receipt per request identity when the payload
carries the probe's synthetic marker. The fixture has no published port.
Keep its synthetic data and CA confined to the disposable environment.

```sh
"${stack[@]}" up --build --wait rehearsal-tls
"${stack[@]}" run --rm seed
"${stack[@]}" exec -T postgres psql -X -v ON_ERROR_STOP=1 -U animalsos -d animalsos \
  -c "UPDATE public.service_regions SET enabled = true WHERE id = '00000000-0000-4000-8000-000000000001'"
```

Verify the policy revisions and prepare the scratch Android release and local
Mailpit trust as in the private pilot rehearsal. Build the instrumentation APK
with `:androidApp:assembleDebugAndroidTest` and sign the two APKs with the same
local test signer. Use clean app data on the dedicated emulator.

```sh
adb -s "$emulator_serial" shell am instrument -w \
  -e class 'dev.animalsos.spike.PilotCaseJourneyTest#publishesClaimsCoordinatesReleasesAndClosesTheSameCase' \
  -e pilotCaseJourneyProbe true -e pilotPolicyMailpitPort 18444 \
  dev.animalsos.spike.test/androidx.test.runner.AndroidJUnitRunner
```

Check for `OK (1 test)`. Use the synthetic case identifier emitted to
instrumentation logcat (`PILOT_JOURNEY_CASE`) to scope the PostGIS checks.
Count cases for that reporter and count creation, assignment, release,
message and completion events for the case. Count the creation dispatch
job joined by its event ID. Count messages and distinct senders and check
that the assignment ended. Query status, outcome and counts only.
