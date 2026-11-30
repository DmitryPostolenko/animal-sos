# ASOS-038 — Android pilot HTTPS and policies

Date: 2026-11-30. Base: `513175e`. The checks use synthetic policy text,
synthetic reporting data, local PostgreSQL/PostGIS and Mailpit, and an
Android API 36 emulator.

## Build and contracts

- `make test-backend`, `make backend-lint` and `make test-mobile-auth`
  passed in Docker. The authenticated policy renewal test verifies that
  stale versions and unexpected inputs are rejected, acceptance is stored
  once, and the bearer session remains usable.
- `make contract-check` validated 118 operations, 67 fixtures and 45 inline
  examples. `make ios-check` passed the shared simulator build and tests.
  `make secret-check` reported no leaks.
- Android host tests, dependency locks, Debug lint and Release lint passed.
  Tests cover publication with current versions and draft preservation when
  the packaged versions differ from the API.
- Release asset generation rejected a missing origin, an HTTP origin, an
  origin with a path, a missing policy directory and unresolved placeholders.
  The signed test APK passed `apksigner verify`. The APK contains the 12
  expected texts and an HTTPS origin, and its manifest forbids cleartext.
  `:androidApp:bundleRelease` also produced an AAB with all 12 texts.

## HTTPS verification

The unchanged, locally signed release APK rejected the local certificate on
the emulator with an untrusted-anchor handshake failure. The local TLS gateway
forwarded to the Docker API and served a certificate for the configured DNS
name. A trusted command-line connection received the expected configuration,
and both untrusted and wrong-host connections failed.

The functional emulator probe used a copy of the release with a test-only
name resolution override and trust restricted to the local certificate
authority and test hostname. It opened the four language editions, verified
email via Mailpit, completed onboarding, recorded current identity documents
through the signed-in endpoint and published a case after Community Rules
acceptance. The API returned `204` for renewal and `201` for case creation.
The artifact inspected above uses the default Android trust store.

## Pilot acceptance

The local artifact uses synthetic documents, a test hostname and a temporary
signer. Use the [Android pilot runbook](../runbooks/android-pilot.md) to build
the distribution artifact. Evidence from the intended endpoint, authorized
signer and physical pilot devices remains open in the
[M0 checklist](../release/m0-checklist.md).
