# ASOS-044 — Android pilot private photos

Status: Completed

## Purpose / Big Picture

Exercise Android's native photo library, the local HTTPS upload and processing
pipeline, and participant access before and after releasing a case assignment.

## Non-Goals / Out of Scope

Physical camera and gallery acceptance, hosted storage, Play delivery, external
provider keys, Actions runs and changes to the media policy.

## Progress

- [x] 2026-12-01: Reviewed the pilot and private media checks.
- [x] 2026-12-01: Passed the Android journey and Docker media checks.
- [x] 2026-12-01: Recorded the test inputs, outcomes and remaining acceptance checks.
- [x] 2026-12-01: Automated the scoped trust setup and repeated the emulator check.

## Surprises & Discoveries

The private ingress rehearsal leaves media off by default. Local media storage
uses an independent HTTPS listener and trust root. The API 36 Play system
image launches the Compose-based system picker and exposes the item through
its accessibility description.

## Decision Log

- 2026-12-01: Add an opt-in media overlay so the default rehearsal keeps its
  current behavior. Use a synthetic restricted image to verify current grants
  on the authenticated byte stream.

## Outcomes & Retrospective

Android selected and uploaded the synthetic photo. The reporter and assigned
responder rendered the processed image under their respective grants. After
release, the reporter retained the photo and the former responder lost it.
The same case had zero assignment media grants in PostGIS. Docker also
verified denial of existing and newly requested participant access.

The physical gallery and camera, hosted storage and Play stay separate gates.

## Context and Orientation

ASOS-025/026 own upload, processing and access. ASOS-038/040 own pilot settings
and the Android rehearsal. This plan exercises the Android scope of AC-18–21.

## Architecture

The native picker returns a file to Android. The reporter app reserves an
upload, sends it to the private HTTPS store and completes it. The Docker worker
creates renditions. The active participant opens a restricted photo through the
API. Releasing the assignment removes the participant projection and stream
authorization. The owner retains access under the existing policy.

## Plan of Work

Compose the two local HTTPS origins. Add an opt-in Android journey that selects
a synthetic file in the native UI, attaches it, reveals it and checks what an
unrelated account and a former responder can see. Check server denials through
the existing Docker integration tests.

## Concrete Steps

Apply the `infra/compose.pilot-photos.yaml` overlay after the private
rehearsal overlays and start the media profile. Create the scratch Android
source with `scripts/prepare-pilot-photo-rehearsal.py` and build pilot
settings and instrumentation locally. Run the new photo journey in `PilotCaseJourneyTest`
and the media integration suite.

## Validation and Acceptance

The app renders the processed image before release. The unrelated account and
released responder have no restricted photo control or image. Docker rejects
previous and new participant access after release. Record limits and commands.

## Risks and Mitigations

Use a fresh dedicated emulator and Compose project, private TLS, and generated
pixels. Keep credentials, raw media, stream data and signed URLs out of logs.

## Idempotence and Recovery

The probe starts with clean emulator app state and uniquely named synthetic
accounts. Remove the generated gallery entry and stop the isolated Docker
project when finished.

## Interfaces and Dependencies

Existing reserve, upload, completion, media access and stream endpoints, native
photo library, private ingress, Mailpit, PostgreSQL and the decoder worker.

## Artifacts and Notes

See the [Android pilot photo evidence](../../test-evidence/asos-044-android-pilot-photos.md).
