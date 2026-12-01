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
photo** and keep the case ID, **Assigned to you** heading and decoded image on
screen. The observer reads the native accessibility tree from a separate host
process. It sends no Android input and keeps the tree in memory.

Use the Compose project name that started this local stack and the case and
photo IDs from the pending phase. Android gives opened photos the same
accessibility label. The observer queries local PostGIS before the measurement,
at browser confirmation and at the end. It checks the case contains exactly the requested
photo and confirms its transition from allowed to blocked. Put the Android
SDK's `adb` on `PATH` and choose a new directory for the confirmation.

```sh
signal_dir=$(mktemp -d)
python3 scripts/observe-pilot-photo.py --project "$project" "$serial" "$case_id" "$photo_id" "$signal_dir"
```

When the observer prints `PILOT_VIEWER_OPEN` with that ID, confirm the block
in the browser. After **Photo blocked.** appears, use a second terminal with
the same directory and ID to create the empty marker.

```sh
touch "$signal_dir/$photo_id.blocked"
```

The observation starts its monotonic clock when it detects the marker. It
checks the first post-confirmation snapshot still shows the image. If that
snapshot already lacks the image, the timing is inconclusive. The observer
samples for at least 65 seconds, counting visible nodes within their parent
and window bounds, and checks for reappearance. The reported interval
runs from the start of the last snapshot that contained the image to the end
of the first snapshot without it. Verify the same case ID and active
assignment remain on screen after the observation.

## Observations

On 2026-12-01 four independent runs used an Android 16/API 36 ARM64 Play
emulator, Android release sources matching `8a47d8b`, the ASOS-044 local HTTPS
overrides and a test signer. Each used a fresh Docker project with the API, PostGIS, worker,
media worker, store, Mailpit and staff console. All four pending instrumentation
runs passed. The volunteer then used the normally launched app. In each run
the dashboard approved access and later blocked the open photo, with HTTP 200
for both decisions.

| Local run | Last visible snapshot started | First absent snapshot ended | First server case-detail read after block |
|---|---:|---:|---:|
| First case | 4.00 s | 8.00 s | 6.66 s |
| Second case | 6.58 s | 10.63 s | 9.64 s |
| Third case, with photo ID verified by the observer | 8.31 s | 12.46 s | 10.00 s |
| Fourth case, with visible bounds and a confirmed-block sample | 2.23 s | 6.30 s | 5.48 s |

The photo was still visible just after confirmation. It disappeared without
user input and stayed absent in all remaining samples of each 65 s observation.
The same case ID and **Assigned to you** remained visible. At the end there
was no image, **Close photo** control or action to open it again.

The host measured image visibility from receipt of the browser confirmation
marker. In the first run, the API logged the next successful case-detail
read 6.66 s after it logged the successful block response. The same interval
was 9.64 s in the second run, 10.00 s in the third and 5.48 s in the fourth.
The reads are consistent with the 15 s foreground assignment refresh.

In each Docker project a read-only database check found the photo blocked,
two moderation audit entries, zero mobile media grants, one active assignment
and no photo in its volunteer's current projection. The local API recorded
no further media stream or access requests during any observation. In the
last two runs the observer verified the sole photo ID in PostGIS. A wrong
ID and a read-only two-photo fixture failed the database check. The fourth
run additionally confirmed the image was within the screen bounds after
PostGIS had acknowledged the block. Synthetic accessibility trees covered
hidden, clipped and partially visible nodes and a missing image at confirmation.

An initial Compose instrumentation experiment kept the image visible for
65 s without the normal case-detail requests. Its test clock did not establish
release timing. All four measurements above used passive ADB observation with
the app online and in the foreground.
