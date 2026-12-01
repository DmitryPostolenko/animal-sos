# ASOS-043 Android 9 pilot runtime

## Local results

Date 2026-12-01. Base `391527d`. The host was macOS ARM64. Android Emulator
37.3.10 ran the official AOSP ARM64 API 28 system package, revision 2. Device
properties reported Android 9, API 28 and `arm64-v8a` after boot.

- Bundletool 1.18.3 validated the release AAB, captured the running emulator's
  device specification and generated the matching signed APK set. Android
  installed `base.apk` and the ARM64, English and xxhdpi splits. The artifact
  used synthetic policy files and a local test signer.
- The installed AAB splits rejected the local Caddy test certificate with
  default Android trust. Both native location tests passed on those splits.
  The system denial left manual coordinate confirmation available. The system
  grant and synthetic GPS fix populated a point that required confirmation.
- The separate scratch release used the local CA and DNS override for the
  Docker rehearsal. The Android 9 case journey passed through Mailpit sign-in,
  publication, an ordinary claim, two-way chat, a separate account's public
  view, access removal on release and the reporter's closing outcome.
- Truncated create and chat receipts produced explicit retries with no
  duplicates. The scoped PostGIS query showed `completed` and
  `assistance_provided`, one case and create receipt, one creation, assignment,
  release and completion event each, and two messages from two senders. One
  assignment ended and none remained active. Creation and release each queued
  one dispatch and the two messages queued two message jobs.

This covers the local Android minimum runtime. Physical Android 9 and GPS
hardware, Play-delivered installation, production HTTPS and configured
provider acceptance remain separate pilot gates.

## Reproduce locally

On an ARM64 host, install the official `system-images;android-28;default;arm64-v8a`
image. Create a dedicated AOSP AVD. Verify `ro.build.version.sdk=28`,
`ro.product.cpu.abi=arm64-v8a` and `sys.boot_completed=1` on its own serial.

Use the [Android pilot build](../runbooks/android-pilot.md#assemble-and-inspect)
with synthetic policies and `https://api.animalsos.test:18443`. Run
`:androidApp:bundleRelease` and `:androidApp:assembleDebugAndroidTest`.
Validate the AAB and use bundletool with the connected emulator's real spec.

```sh
bundletool validate --bundle="$pilot_aab"
bundletool get-device-spec --device-id="$emulator_serial" --output="$device_spec"
bundletool build-apks --bundle="$pilot_aab" --output="$pilot_apks" \
  --device-spec="$device_spec" --aapt2="$aapt2" --ks="$local_test_keystore" \
  --ks-key-alias="$local_test_alias"
bundletool install-apks --apks="$pilot_apks" --device-id="$emulator_serial"
```

Sign the instrumentation APK with the same temporary local signer. Start the
[private pilot rehearsal](../runbooks/private-pilot.md#local-docker-rehearsal).
Run `PilotPoliciesTest#releaseTrustRejectsTheLocalCertificate` with
`pilotPolicyProbe=untrusted` against the standard release. Run the two
[Android location scenarios](asos-042-android-pilot-location.md#reproduce-locally)
on that release, using the system denial and grant controls. Reset app data
on the dedicated emulator between probes.

Prepare the [case journey](asos-040-android-pilot-case-journey.md#reproduce-locally)
with the scratch DNS and local CA overrides, the isolated receipt-loss overlay
and enabled synthetic region. Build and install the scratch release signed
by the same local signer. Preserve the release manifest's permission entries
when adding test trust. Run the case journey on the API 28 serial and check
its scoped PostGIS counts. Keep the fixture CA and signer local.
