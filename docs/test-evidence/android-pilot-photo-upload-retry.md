# Android gallery upload retry

On December 3, 2026 the AC-18 rehearsal ran on an Android 16 / API 36 ARM64
emulator. Both the baseline (`02d5afe`) and the corrected pilot release used
a local test signer and the scoped rehearsal DNS and CA setup. Docker ran the API, PostGIS,
Mailpit, private media store and libvips worker.

A reporter published a synthetic case and selected a JPEG from the system
gallery. The temporary TLS receiver read the first byte of the PUT body and
closed the connection before returning an HTTP response. Android displayed
**Try again** on the open case with no photo to view. Once the real store was
healthy, the reporter tapped **Try again** on the same screen. The app kept the
original selection and displayed the processed image. The synthetic gallery
entry had already been removed after selection.

| Observation on the same case | After failure | After retry |
|---|---|---|
| Case status | Open | Open |
| Upload reservations | 1 | 1, same ID |
| Attachments | 0 | 1 |
| Ready attachments linked to the reservation, with processed and preview objects recorded | 0 | 1 |
| Completion records | 0 | 1 |

This measures a client-visible interruption before acknowledgement at a local
receiver. The real store handled the successful retry. The worker's corrupt
image and metadata checks are recorded in [ASOS-025](asos-025-private-upload.md).
The hosted R2 and physical handset rehearsal remains open.

## Photo read after retry

On one baseline run the retry attached the photo and the API granted read
access, but no stream request followed and the viewer timed out. A diagnostic
copy with the client clock two seconds behind reproduced the rejection. The
client calculated 61.234 seconds remaining on a server grant limited to 60.

The corrected client derives the read window from the HTTPS grant response's
`Date` and `expires_at`. It allows for HTTP date precision and counts time
spent on the request and download against a monotonic deadline. The existing
device-clock bound applies when the server omits `Date`. The server continues
to authorize each read. The interrupted-upload scenario passed with the
two-second offset and with the ordinary device clock in the corrected release.
The focused Android host run passed 33 tests and the iOS simulator passed seven
shared photo tests. A separate driver-failure check restored the real store
and verified its local HTTPS health endpoint.

## Repeat locally

1. Prepare the disposable [Android photo rehearsal](asos-044-android-pilot-photos.md)
   through APK installation, with reporting enabled, the synthetic region active,
   an empty emulator gallery and clean app data. Keep the real store running.
   Use the current instrumentation APK with the same local signer as the pilot
   release. Use the documented API and Mailpit ports (18443 and 18444).
2. In the same Bash shell, keep the Compose command in the `stack` array.
   Put Android SDK platform-tools on `PATH` and set `serial` to that dedicated
   emulator. If the media port differs from 19443, export
   `ANIMAL_SOS_PILOT_MEDIA_TLS_PORT` with the configured value.
3. Run the probe against this disposable project only. It temporarily replaces
   the published store listener and uses a case-specific signal to release the
   Android retry after checking the failed state in PostGIS.

```sh
scripts/check-pilot-photo-retry.sh "$serial" .local/media-root.crt "${stack[@]}"
```

A passing run prints the receiver’s first-byte observation,
`OK (1 test)` from Android and the same-reservation result from PostGIS.
The receiver logs a byte-count observation only. The probe restores the
original store container and verifies HTTPS before allowing the retry.
