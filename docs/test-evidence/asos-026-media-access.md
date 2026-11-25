# ASOS-026 authorized photo access

Verified on 2026-11-25 with synthetic images and local test accounts.

## Docker

- `make test-integration` ran against disposable PostGIS, Mailpit and private
  HTTPS storage. The isolated media profile also ran the libvips worker.
- `TestMediaAccessIntegration` covered an unrelated account, eligible
  responder, current and released assignee, owner deletion, expired grants,
  staff MFA, foreign region, denied staff access to hidden, blocked or prohibited
  content, and a one-time staff grant with separate access and read audit records. The fixture fetched a real local HTTPS derivative
  and verified the no-store response. `TestMediaUploadIntegration` and
  `TestMediaWorkerCompose` covered the preceding upload and processing flow.
- The OpenAPI and generated SQL were checked in Docker. The staff UI check
  passed 11 tests, including explicit photo access and fresh MFA. The local
  dependency and secret scans reported no blocking findings.

## Android and iOS

- `make mobile-check` passed 111 Android shared tests, debug assembly,
  lint and dependency locks. Four native tests passed on the API 36 emulator,
  including launching the system picker and cancelling it.
- `make ios-check` passed 115 simulator shared tests and the unsigned app
  build. Two hosted native tests passed, covering HEIC orientation and metadata
  removal, picker cancellation and permission declarations.
- Common tests cover upload retries, explicit reveal, grant expiry and
  clearing private content when the viewer or session changes.

## Limits

The Android system camera adapter returns a bounded thumbnail. Physical camera
capture, permission prompts on signed devices and hosted R2 were outside these
checks. Smartphone-to-storage acceptance requires an authorized HTTPS endpoint.
The local service's certificate is trusted by the Docker test fixture.

Ordinary eligible derivatives can be fetched through an HTTPS link for up to
60 seconds after issue. An authorized stream checks the current grant again
after retrieving bytes from storage. A staff original is available only while
the verified source object is still retained. Normal successful processing
expires that source. Staff review decisions and the moderation queue are
tracked in ASOS-027.
