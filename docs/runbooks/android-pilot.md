# Build Android for the closed pilot

The release build requires an API origin, a map style and an approved policy directory.
It uses normal Android TLS trust. Use a DNS hostname that the intended
devices can reach and a certificate they trust. The setting is the origin
only, for example `https://api.example.org`. Android adds `/api/v1`.
A private HTTPS hostname works when the testers' devices can reach it.

When using the repository's deployment stack, set `ANIMAL_SOS_API_HOST` to
the hostname in the app origin. Caddy serves TLS and forwards `/api/v1` to
the API on the private network. Follow the [deployment runbook](deployment.md)
for DNS, certificates and staging prerequisites. For a private Serve setup,
use the [private pilot runbook](private-pilot.md).

## Inputs for the first distribution

| Input | Owner decision |
| --- | --- |
| HTTPS | Provide the exact API origin, the staging host or hosting choice, and who can update its DNS. Confirm how testers reach the origin and how the staging API sends email codes. For Caddy-managed public TLS, confirm the certificate contact and access to ports 80 and 443. |
| Map | Select a MapTiler street style, a public client key restricted for the pilot and the applicable attribution, usage and alert settings. Confirm what the provider receives in the policy. |
| Policies | Confirm the controller name and postal address, monitored support, privacy and content-reporting contacts, minimum age, effective date, retention and enabled data processors. Approve the Terms, Privacy Notice and Community Rules in all four languages. Provide the public Privacy Notice and account deletion URLs. Check that the draft wording matches the acceptance steps below. |
| Android identity and signing | Approve the permanent application ID and release version. Confirm whether the Play app already exists, who manages Play App Signing and who can use the upload key. For a new Play app, choose Google-managed app signing or an owner-held app signing key before the first upload. Use the matching registered upload key for an existing Play app. |

An authorized signer supplies a local signing location and alias through the
approved credentials channel. Use the upload key to sign the AAB. Google
Play uses its app signing key to sign the APKs it delivers. Use a higher
`versionCode` for each subsequent Play build.
[Android signing documentation](https://developer.android.com/studio/publish/app-signing)

Host the Privacy Notice at the [approved public origin](user-deletion.md#public-web-entry)
and confirm the deletion page works
without an app or existing session. Verify the published URLs and the final
artifact before adding testers.
[Google Play user data requirements](https://support.google.com/googleplay/android-developer/answer/10144311)

## Policy input

Place UTF-8 plain text in an owner-approved directory outside tracked source.
Use `en`, `bg`, `uk` and `ru` for the four text editions. Each language
directory contains `terms.txt`, `privacy.txt` and `community-rules.txt`.
The root `versions.properties` defines the current revisions.

```properties
terms=terms-v1
privacy=privacy-v1
communityRules=community-rules-v1
```

Assign a new revision when the corresponding text package changes. Set
`ANIMAL_SOS_TERMS_VERSION`, `ANIMAL_SOS_PRIVACY_VERSION` and
`ANIMAL_SOS_UGC_VERSION` on the intended backend to the matching values.
Check those values at `GET /api/v1/config` before distribution.
The build rejects absent inputs, invalid revision names, development
revisions and unresolved template placeholders. Owner approval of the text
and public policy URLs is a release input.

The policy exporter accepts four approved Markdown files named by language.
Keep the three localized document headings in template order and a version
line after each heading. It retains headings, basic tables, links and plain
content. Use a new output directory. The Android build and the API read the
same three revision IDs.

```sh
python3 scripts/pilot-policies.py export "$approved_editions" "$exported_policies"
curl --fail --silent --show-error "$pilot_origin/api/v1/config" |
  python3 scripts/pilot-policies.py verify "$exported_policies"
```

## Field map

Supply the Gradle project property `animalSosPilotMapStyle` through the local
environment variable `ORG_GRADLE_PROJECT_animalSosPilotMapStyle`. Its value
must have the form `https://api.maptiler.com/maps/<style-id>/style.json?key=<public-client-key>`.
Use the provider's public client key for this environment only. The URL ships
in the APK. Keep management credentials, signed URLs and server keys out of
the build. Avoid printing the configuration asset or including the URL in
command lines, logs or review evidence.

A missing input, HTTP, a different provider host or the local rehearsal
option fails asset generation for a field origin. The build checks syntax.
Confirm the approved style, required attribution, account limits and actual
street coverage on the signed artifact.

## Assemble and inspect

```sh
scripts/with-mobile-env.sh mobile/gradlew -p mobile :androidApp:assembleRelease \
  -PanimalSosPilotApiOrigin=https://api.example.org \
  -PanimalSosPilotPolicyDir=/absolute/path/to/approved-policies
```

The release APK is unsigned. Apply the authorized pilot signer with the
Android SDK tools and verify the artifact with `apksigner verify`. The
package uses the current application ID `dev.animalsos.spike`. Confirm the
store package identity and signing plan before Play registration. To produce
the corresponding Android App Bundle, use the same inputs with
`:androidApp:bundleRelease`.

Release builds use R8 for code and resource optimization. For each candidate,
retain the exact bundle checksum and its matching
`mobile/androidApp/build/outputs/mapping/release/mapping.txt` privately before
another build overwrites it. Use that mapping to retrace crashes. Check the
bundle with `android --no-metrics analyze --analysis=optimization --format=json <bundle.aab>`.
Confirm R8 is enabled and exercise the optimized APK, including a cold start,
offline draft recovery and cached public data after an update. Debug tests alone
cannot verify the optimized code.

Check that the manifest denies cleartext traffic and has Internet permission,
the config asset has the intended HTTPS origin, style and revisions, and all
12 text files are present. Check the street map and visible MapTiler and
OpenStreetMap credits in Nearby and in the report picker. Verify panning,
zooming, placing a pin, denied location permission, manual coordinates,
network loss and recovery. The public list and regional contacts must stay
accessible during a map outage.

Use two synthetic cases in the same public cell and one in a different area.
Tap the numbered pin and open each case separately. Move the map and choose
**Search this area**. Apply **Filter cases** by animal, status and situation,
then load another page. The pins use only the visible list's approximate
points. A case with no public point stays list-only. **Clear area filter**
keeps the other filters. **Clear case filters** keeps the selected area.

In a report, the current location action requests foreground permission for one GPS fix.
Review and confirm the proposed point. Manual coordinates remain available
when permission or a fix is unavailable. The development emulator target
retains its separate map and auth behavior.

## Keyless map rehearsal

Only `https://api.animalsos.test:18443` accepts and requires
`-PanimalSosPilotMapStyle=rehearsal`. The [scratch-copy helper](../../scripts/prepare-pilot-photo-rehearsal.py)
sets this property in its disposable copy. Follow the [local HTTPS rehearsal](../test-evidence/asos-044-android-pilot-photos.md#rehearsal)
with synthetic policies. Nearby loads a controlled HTTPS style URI through
MapLibre's in-process resource provider. It returns the labeled grid without
a network request. The report picker retains the manual and GPS rehearsal
path. Repeat with [the malformed fixture](../test-evidence/p0-map.md#android-map-failure-with-a-draft)
to check list and draft access when the loader fails.

For a stand-alone marker check, install the debug APK and instrumentation APK
on a dedicated English or Bulgarian emulator. Run the test in its own process.

```sh
adb -s "$ANDROID_SERIAL" shell am instrument -w \
  -e class dev.animalsos.spike.PublicMapTest -e pilotPublicMapProbe true \
  dev.animalsos.spike.test/androidx.test.runner.AndroidJUnitRunner
```

The test taps a pair of coincident public points and selects a separate marker.
This checks the local style and marker callbacks. Hosted tiles, real outage
behavior, signing and physical-device checks remain separate.

## Policy changes

The configured origin scopes Android session, installation and draft storage.
Changing it starts a separate local account and draft context. Editing a
policy requires a new matching build plus the backend's revised configuration.

Users read all bundled documents from Help. Sign-in presents the Terms and
Privacy Notice. The report form presents the Community Rules before first
publication. When a current account needs an updated Terms and Privacy
acceptance, it opens Profile, reviews the documents and confirms the
versions while retaining its session and draft. A mismatch between packaged
and server revisions leaves new posting disabled and the draft available.

Test with synthetic documents and a temporary signer in an isolated local
environment. Use the configured release artifact and physical devices for
pilot acceptance. [Local Android evidence](../test-evidence/android-pilot-local-readiness.md)
· [M0 checklist](../release/m0-checklist.md)
