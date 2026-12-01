# Closed Android pilot local checks

Date: 2026-11-30. Runtime source: `c37f79d`. macOS ARM64, Docker Compose
5.7.1, Android API 36 emulator, bundletool 1.18.3 and Android build tools
37.0.0. All data, HTTPS names, policy texts and signing identities in these
checks are synthetic.

## HTTPS and public entry points

- The pinned Caddy image reported `Valid configuration` for the repository
  Caddyfile with synthetic environment values and container networking disabled.
- A disposable Docker stack ran the same site and proxy routes with Caddy's
  internal CA. A client trusting that CA reached `GET /api/v1/config` over
  HTTPS and read all three expected policy revisions. The default client
  rejected the test CA. HTTP redirected with `308`.
- The API host returned `404` for the root and both the exact and nested
  admin API paths. The web host served `/account-deletion` without an
  account session over HTTPS and returned `Cache-Control: no-store`.
- [ASOS-038](asos-038-android-pilot-configuration.md) covers the previously
  verified release HTTPS trust failure, Mailpit sign-in, authenticated policy
  renewal and publication. The positive app probe used scoped local DNS and
  trust inputs. Public certificate issuance and reachable pilot DNS remain
  staging checks.

## Android artifact and updates

- `jarsigner -verify` and `bundletool validate` passed for the locally signed
  synthetic AAB. Bundletool generated an API 36 device-targeted APK set.
  Android installed four splits under the development application ID.
- The release ran in airplane mode at 200% font scale on the emulator. The
  installed app read bundled Community Rules, switched language and saved a
  draft. A higher version code with the same signing certificate and HTTPS
  origin installed over it, showed the revised rules and restored the draft.
- Android rejected a build with a different signing certificate with
  `INSTALL_FAILED_UPDATE_INCOMPATIBLE`. A further update with the original
  signing certificate and a different HTTPS origin opened a fresh draft.
- Bundletool also generated a set for a synthetic API 28 device specification.
  The base APK declared minimum API 28 and target API 36. See the later
  [Android 9 runtime check](asos-043-android-api28-pilot.md).

To repeat the installation probe, use the release bundle procedure in the
[Android runbook](../runbooks/android-pilot.md). Use an isolated API 36
emulator with networking off and system font scale 2.0. Build the first
bundle with a synthetic policy directory. Set the Russian rules text to
`Synthetic Community Rules validation fixture (ru).` followed by a newline.
For the next two bundles, increase the version code, bump the rules revision
and use `Synthetic updated Community Rules validation fixture (ru).` followed
by a newline. Change the HTTPS origin only for the third bundle. Use bundletool to generate and install
the matching APK sets and sign the test APK with the same local signer. Run
`PilotPoliciesTest#offlineReleaseReadsPoliciesAndKeepsDraftAcrossUpdates`
with `pilotOfflineStage` set to `write`, `restore` or `isolated` respectively.
Keep the installed application data for both updates. Repeat the update
attempt with an unrelated APK signer to check signature rejection.

## Docker integration and recovery

- `make test-integration` passed on PostgreSQL/PostGIS and Mailpit, including
  ordinary and specialized claim rules, concurrent assignment, access
  revocation, local private media, moderation and account deletion.
- `make test-pilot-failures` passed all eight phases, including SMTP, worker
  and database loss and recovery and operation with providers disabled.
- `make test-restore` passed encrypted restoration and journal replay. The
  observed recovery point and recovery time were 18 and 27 seconds.
- `make dependency-check` reported zero high or critical findings in the
  project dependency manifests and locks. `make secret-check` reported no
  leaks. GitHub Actions was not used.

## Remaining pilot gates

The [Android runbook](../runbooks/android-pilot.md#inputs-for-the-first-distribution)
lists the HTTPS, policy and signing decisions needed from the owner. Record
the approved package and policy versions, public URLs, runtime providers,
exact signed build, Play-delivered installation and physical device results
before closing the applicable [M0 gates](../release/m0-checklist.md).
