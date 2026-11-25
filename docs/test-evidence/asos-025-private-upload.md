# ASOS-025 — Private photo upload and verified derivatives

Date 2026-11-25. The branch starts at 347e133. Local checks used Docker, a
disposable PostGIS and Mailpit stack, a project TLS CA and synthetic images.

## Decoder and storage

- Built the decoder on the pinned Debian Trixie image with libvips 8.16.1.
  The focused Docker tests verified real JPEG and PNG decoding, correct
  orientation and removal of EXIF, GPS and comments from both output files.
  They covered corrupt and truncated inputs, signature and type mismatches,
  image limits, 2048 and 320 pixel renditions, the 2 MiB output target and
  classification of an infrastructure failure.
- The decoder runs in its own media worker. The Compose worker uses one CPU,
  512 MiB RAM, 64 PIDs, a read-only root and capped temporary storage. Tests
  used a non-root image processor with its own bounded decode time.
- Local storage tests covered TLS, exact signed type and size, expiry,
  immutable competing writes and cleanup. The R2 adapter tests used a
  synthetic TLS endpoint and verified the SDK signature, conditional
  create-only writes, bounded reads and deletion.
  See [R2 conditional writes](https://developers.cloudflare.com/r2/api/s3/conditional-operations/).

## API and lifecycle

- The local TLS workflow checked ownership, distinct upload reservations,
  the fourth-slot rejection, exact signed headers, incomplete and expired
  uploads and replay of a completed session. Concurrent completions
  returned the same media ID.
- Replacing the quarantine bytes after completion left both final
  renditions unchanged. The public case projection omitted media and the
  reporter received only private status metadata. The signed PUT provided
  no file retrieval.
- Corruption and deletion during normalization left the source case usable.
  The independent cleanup task removed the accepted source after deletion.
  The final schema also invalidates pending results when media authority
  is revoked.
- The focused Compose smoke exercised the running decoder worker through
  the signed PUT and product API, with the output returning ready.
- The combined Docker run passed the earlier product suites and the active
  inbox worker smoke. Its first media run expected a tombstone after case
  visibility was revoked. The implementation records a failed job and clears
  its lease. The corrected media suite passed on a fresh Compose project and
  confirmed that restoring visibility cannot publish either late derivative.
- The follow-up Docker run verified read-only behavior with local storage
  still configured. New and unused reservations and new attachment requests
  returned SERVICE_READ_ONLY. An authorized replay returned the existing media
  state without adding any reservations or attachment jobs.
- Go tests, lint, ShellCheck, SQLC and OpenAPI validation passed in Docker.
  The secret and high or critical dependency scans passed.

## Retention and provider limits

The signed upload window is 10 minutes. Cleanup first checks quarantine one
minute after expiry and rechecks for uploads that completed late. The accepted
source has a maximum 24-hour deadline and ordinarily expires on successful or
failed processing. Final and preview objects stay private and immutable.

The local profile is explicit and production provider credentials were absent.
A real R2 test bucket must still verify the presigned upload, conditional
write behavior, authorization, cleanup and lifecycle policy. Quarantine and
accepted-source lifecycle rules provide a provider-side cleanup backstop.
Mobile photo selection and authorized media retrieval belong to ASOS-026.
