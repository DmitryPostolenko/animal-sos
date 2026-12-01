# ASOS-046 — Blocking a photo while a volunteer is viewing it

## Setup and synchronization

Use the [staff photo moderation rehearsal](asos-045-android-photo-moderation.md)
to start the Docker services, install the locally trusted release and test APKs,
enroll the synthetic staff account and run the pending Android phase. Approve
the photo as **extreme** from **Moderation → Photos**. Keep the same volunteer
signed in. Prepare the **Block photo** form for that photo with **prohibited**,
a reason and fresh MFA. Leave the confirmation button untouched.

After the setup instrumentation finishes, launch the release app normally on
the English API 36 emulator. As the assigned volunteer, open **My cases → Cases
I accepted**, select the case and verify its ID. Tap **I understand. Open
photo** and keep the case ID, **Assigned to you** heading and decoded image on screen. The observer reads the native
accessibility tree from a separate process on the host. It sends no Android
input and keeps the tree in memory.

Use the case and photo IDs from the pending phase. Put the Android SDK's `adb` on
`PATH` and choose a new host directory for the dashboard confirmation.

```sh
signal_dir=$(mktemp -d)
python3 scripts/observe-pilot-photo.py "$serial" "$case_id" "$photo_id" "$signal_dir"
```

When the observer prints `PILOT_VIEWER_OPEN` with that ID, confirm the block
in the browser. After **Photo blocked.** appears, use a second terminal with
the same directory and ID to create the empty marker.

```sh
touch "$signal_dir/$photo_id.blocked"
```

The observation starts its monotonic clock when it detects the marker. It
reads successive accessibility snapshots for at least 65 seconds and
checks that the image stays absent once it disappears. The reported interval
runs from the start of the last snapshot that contained the image to the end
of the first snapshot without it. Verify the same case ID and active
assignment remain on screen after the observation.

## Observations

On 2026-12-01 two independent runs used an Android 16/API 36 ARM64 Play
emulator, release sources at `8a47d8b`, the ASOS-044 local HTTPS overrides and
a test signer. Each used a fresh Docker project with the API, PostGIS, worker,
media worker, store, Mailpit and staff console. Both pending instrumentation
runs passed. The volunteer then used the normally launched app. In each run
the dashboard approved access and later blocked the open photo, with HTTP 200
for both decisions.

| Local run | Last visible snapshot started | First absent snapshot ended | First server case-detail read after block |
|---|---:|---:|---:|
| First case | 4.00 s | 8.00 s | 6.66 s |
| Second case | 6.58 s | 10.63 s | 9.64 s |

The photo was still visible just after confirmation. It disappeared without
user input and stayed absent in all remaining samples of each 65 s observation.
The same case ID and **Assigned to you** remained visible. At the end there
was no image, **Close photo** control or action to open it again.

The host measured image visibility from receipt of the browser confirmation
marker. In the first run, the API logged the next successful case-detail
read 6.66 s after it logged the successful block response. The same interval
was 9.64 s in the second run. Those reads are consistent with the foreground
assignment refresh, configured at 15 s.

In each Docker project a read-only database check found the photo blocked,
two moderation audit entries, zero mobile media grants, one active assignment
and no photo in its volunteer's current projection. The local API recorded
no further media stream or access requests during either observation.

An initial Compose instrumentation experiment kept the image visible for
65 s without the normal case-detail requests. Its test clock did not establish
release timing. Both measurements above used passive ADB observation with
the app online and in the foreground.
