# Build Android for the closed pilot

The release build requires an API origin and an approved policy directory.
It uses normal Android TLS trust. Use a DNS hostname that the intended
devices can reach and a certificate they trust. The setting is the origin
only, for example `https://api.example.org`. Android adds `/api/v1`.
A private HTTPS hostname works when the testers' devices can reach it.

When using the repository's deployment stack, set `ANIMAL_SOS_API_HOST` to
the hostname in the app origin. Caddy serves TLS and forwards `/api/v1` to
the API on the private network. Follow the [deployment runbook](deployment.md)
for DNS, certificates and staging prerequisites.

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

Check that the manifest denies cleartext traffic and has Internet permission,
the config asset has the intended HTTPS origin and revisions, and all 12
text files are present. The release shows manual location and a nearby list.
The development emulator target retains its separate map and auth behavior.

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
pilot acceptance. [M0 checklist](../release/m0-checklist.md)
