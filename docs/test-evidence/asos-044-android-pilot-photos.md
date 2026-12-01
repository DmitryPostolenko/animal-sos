# ASOS-044 Android pilot private photos

Date: 2026-12-01. Android 16 (API 36), ARM64 Play system image, fresh emulator,
Android release configuration with a temporary local signer and scoped rehearsal
trust. A separate Docker project ran PostgreSQL/PostGIS, the API, Mailpit,
the local filesystem store and the libvips worker. The worktree was based on
`4b91852`. All data was synthetic.

## Rehearsal

Start with the `stack` array and policy export from the
[local Docker rehearsal](../runbooks/private-pilot.md#local-docker-rehearsal).
Use an unused Compose project. Seed and enable the DEMO region as in the
[case journey](asos-040-android-pilot-case-journey.md). Leave out the receipt
loss overlay. Media is opt-in and its HTTPS port binds to loopback.

```sh
stack+=(-f infra/compose.pilot-photos.yaml --profile media)
"${stack[@]}" up --build --wait api worker mailpit rehearsal-tls media-store media-worker
mkdir -p .local
"${stack[@]}" exec -T rehearsal-tls \
  cat /data/caddy/pki/authorities/local/root.crt > .local/rehearsal-root.crt
"${stack[@]}" cp media-store:/run/media-trust/ca.pem .local/media-root.crt
curl --fail --silent --show-error --cacert .local/media-root.crt \
  --resolve media-store:19443:127.0.0.1 https://media-store:19443/healthz
```

Check the API origin and policy revisions with the command in the private
rehearsal, setting `rehearsal_ca=.local/rehearsal-root.crt`. Prepare a fresh
release source copy with the scoped DNS and CA setup:

```sh
scratch=$(python3 scripts/prepare-pilot-photo-rehearsal.py \
  .local/rehearsal-root.crt .local/media-root.crt)
```

The generated copy maps `api.animalsos.test` and `media-store` to the emulator's
host loopback alias. It uses separate CA entries for the API/Mailpit and media
origins. The regular release build uses its default DNS and trust.

Build the scratch release and instrumentation APKs from the repository root:

```sh
scripts/with-mobile-env.sh "$scratch/gradlew" -p "$scratch" :androidApp:assembleRelease \
  -PanimalSosPilotApiOrigin=https://api.animalsos.test:18443 \
  -PanimalSosPilotPolicyDir="$exported_policies"
scripts/with-mobile-env.sh mobile/gradlew -p mobile :androidApp:assembleDebugAndroidTest
```

Use a temporary local signer for both APKs. Install on an unlocked fresh API 36
Play emulator with English (US) selected and an empty gallery. Clear the app
before the test.

```sh
adb -s "$serial" shell am instrument -w \
  -e class 'dev.animalsos.spike.PilotCaseJourneyTest#picksUploadsAndRevokesAccessToARestrictedPhoto' \
  -e pilotPhotoProbe true -e pilotPolicyMailpitPort 18444 \
  dev.animalsos.spike.test/androidx.test.runner.AndroidJUnitRunner
```

When instrumentation reports `PILOT_PHOTO_AWAITING_APPROVAL`, pass its case
UUID to `psql -v demo_case="$case_id" -v ON_ERROR_STOP=1` in the same disposable
project. Apply this fixture update within 30 seconds. It represents the
moderation outcome for this specific synthetic photo.

```sql
UPDATE public.case_media AS m
SET moderation_state = 'allowed_restricted'
WHERE m.case_id = :'demo_case'::uuid
  AND m.processing_state = 'ready'
  AND m.sensitivity = 'extreme'
  AND m.moderation_state = 'pending'
  AND EXISTS (
    SELECT 1 FROM public.case_assignments a
    WHERE a.case_id = m.case_id AND a.ended_at IS NULL
  )
RETURNING 'approved';
```

Expect exactly one fixture row to change and instrumentation to report
`OK (1 test)`. For the same case, count ready photos and ended assignments.
Join assignment IDs to `mobile_media_grants` and expect zero remaining
assignment grants. Check `mobile_case_media` with the reporter and former
responder, expecting one and zero rows respectively.

Run the backend access and upload tests in a separate disposable media project
using `ANIMAL_SOS_MEDIA_UPLOAD_BASE=https://media-store:8443`,
`ANIMAL_SOS_MEDIA_STORAGE_MODE=local` and `ANIMAL_SOS_REPORTS_ENABLED=true`.
Use the media commands from `scripts/ci-integration.sh` locally. Keep the media
worker stopped for controlled upload and access fixtures, then start it for
`TestMediaWorkerCompose`.

## Results

- Both loopback HTTPS endpoints passed their respective CA checks. The API
  returned all three policy versions from the local export. The default
  private rehearsal kept media off.
- The API 36 probe reported `OK (1 test)`. It selected the generated gallery
  image through the system picker, submitted it through the app and rendered
  the processed image as the reporter. Before the fixture approval the
  responder saw no photo, including immediately after claiming the case.
- The active responder opened the same image after approval. Releasing the
  assignment hid the image and its controls. An unrelated account saw no
  photo on the reopened case. The reporter could still open it.
- PostGIS reported one ready approved photo, one ended assignment and zero
  assignment media grants. The reporter projection returned one photo and
  the former responder's projection returned zero.
- Docker passed `TestMediaUploadIntegration`, `TestMediaAccessIntegration`
  and `TestMediaWorkerCompose`. Backend access checks returned 404 for the
  former responder's stream and a new access request, and verified authorized
  reads before release.
- The photo probe passed again from a fresh release source copy generated by
  the preparation script.
- The scratch release assembly, instrumentation assembly, Compose config,
  `make secret-check` and `git diff --check` passed. No Actions ran.

## Limits

Hosted storage, the physical Android camera and gallery, and Play delivery
remain separate checks. The stream check covers restricted photos and current
assignment grants. Ordinary signed object URLs keep their existing TTL of up
to 60 seconds. Moderation approval was injected into the disposable fixture.
