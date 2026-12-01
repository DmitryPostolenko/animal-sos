# ASOS-041 stale eligibility notification

## Local results

Date 2026-12-01. Base `357344a`. The local services used Docker Compose,
PostgreSQL/PostGIS, Mailpit and synthetic accounts. Android checks used an
API 36 emulator and a scratch pilot release with local TLS trust and DNS.

- `TestNotificationIntegration` passed. A current eligibility notice exposed
  its authorized case link. The opted-in stale response exposed only the
  `accepted`, `in_progress` or `completed` status and notification metadata.
  The legacy response stayed unchanged. A competing claim after assignment
  returned a conflict. The old notice still had no action after release and
  redispatch. Status resolution did not mark it read.
- The API denied the status for a different account, paused responder,
  blocked pair, hidden case or closure older than seven days.
- The Android pilot release probe passed. A single worker-generated notice
  opened a claimable preview while current. The same Android notification
  intent showed `Accepted` after another volunteer claimed and `Completed`
  after that volunteer closed the case. Both late views omitted claim and
  case navigation, exact location and chat. The notice stayed unread.
- `make test-backend`, `make contract-check` and `make sqlc-check` passed in
  Docker. The Android host run passed 32 inbox and HTTP-client tests, and
  `:composeApp:compileKotlinIosSimulatorArm64` passed. A future status value
  renders as unavailable without restoring a case link.

## Reproduce locally

For the Docker API check use a disposable Compose project with reports enabled,
`ANIMAL_SOS_WORKER_DELIVERY_ENABLED=false`, push off and the auth limits from
`scripts/ci-integration.sh`. The test controls delivery in PostGIS. Start the
API and run:

```sh
"${stack[@]}" run --rm --no-deps --build -e ASOS_NOTIFICATIONS=1 case-publication-test \
  go test ./internal/integration -run '^TestNotificationIntegration$' -count=1 -v
```

For the Android check, use the [local case journey setup](asos-040-android-pilot-case-journey.md#reproduce-locally)
with `ANIMAL_SOS_WORKER_DELIVERY_ENABLED=true` so the in-app notice is delivered.
The worker uses push mode `off`. Prepare the same scratch TLS/DNS override and
install the locally signed pilot and test APKs on the dedicated emulator.

```sh
adb -s "$emulator_serial" shell am instrument -w \
  -e class 'dev.animalsos.spike.PilotCaseJourneyTest#staleEligibilityTapShowsAssignedAndClosedWithoutClaiming' \
  -e pilotStaleNoticeProbe true -e pilotPolicyMailpitPort 18444 \
  dev.animalsos.spike.test/androidx.test.runner.AndroidJUnitRunner
```

The probe uses a synthetic Android notification intent with the actual ID
issued by the local worker. Provider registration and external delivery are
separate signed-device checks.
