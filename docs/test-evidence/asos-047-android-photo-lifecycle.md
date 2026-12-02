# ASOS-047 — An open volunteer photo offline and after Home

On December 2, 2026 a normally launched Android 16/API 36 ARM64 release
built from `5825990` ran two independent cases. Each had one synthetic
extreme photo and one active volunteer. The API, PostGIS, Mailpit, staff
dashboard, worker and private HTTPS media stack ran in Docker. All moderation
decisions used the dashboard with fresh MFA. Database inspection was read-only.

| Scenario | What the volunteer saw |
|---|---|
| Phone offline, dashboard online | The image was still visible after network loss. It disappeared between 5.53 and 9.58 s from the pre-disconnect grant measurement. The grant had 57.05 s remaining at that measurement. |
| Back online | During the outage the case reference remained visible and the assignment heading and photo actions disappeared. After reconnecting, the same assigned case and its heading returned. There was no image or open action. |
| Home, staff block, return to existing task | The grant had 57.59 s remaining at baseline. The task returned 2.07 s later in the same process, before natural expiry. None of the 21 captured frames during the 5.33 s return observation, including the first received, contained pixels matching the fixture. The case remained assigned with no photo controls. |

Each case ended with two moderation audit entries, zero mobile media grants,
one active assignment and zero matching rows in the volunteer's photo
projection. The offline result bounds visibility on this emulator; loss of
the current assignment projection can clear the image before its own expiry.
The frame result describes the compositor frames received for a Home/launcher
return. It does not cover every physical display frame or a Recents preview.

## Repeat the rehearsal

Use the [ASOS-045 setup](asos-045-android-photo-moderation.md) with its local
TLS roots, release and test APKs, single-photo pending phase and browser
approval. Start a fresh case for each scenario. End the setup instrumentation
and launch the release normally. Under **My cases → Cases I accepted**, open
the matching case and explicitly reveal the photo. Keep its ID, assignment
heading and image visible. Stage the dashboard block before opening the photo.

Before disconnecting or pressing Home, verify the current image, case and
assignment. Read the remaining lifetime immediately before changing device
state. Use the same Compose project and the IDs from the pending phase.

```sh
"${stack[@]}" exec -T postgres psql -XqAt -U animalsos -d animalsos \
  -v ON_ERROR_STOP=1 -v photo="$photo_id" -v case_id="$case_id" <<'SQL'
SELECT extract(epoch FROM (g.expires_at - clock_timestamp()))
FROM public.mobile_media_grants g
JOIN public.case_assignments a ON a.id = g.assignment_id
WHERE g.media_id = :'photo' AND a.case_id = :'case_id' AND a.ended_at IS NULL;
SQL
```

Require one positive value. Measure elapsed time on the host's monotonic clock
starting immediately before this query.

### Disconnect and reconnect

On the dedicated emulator verify airplane mode is initially disabled, record
its Wi-Fi setting, and confirm the private ingress accepts the TCP probe.
Keep the host and Docker services online.

```sh
adb -s "$serial" shell cmd connectivity airplane-mode
adb -s "$serial" shell settings get global wifi_on
adb -s "$serial" shell toybox nc -z -w 1 10.0.2.2 18443
adb -s "$serial" shell cmd connectivity airplane-mode enable
adb -s "$serial" shell svc wifi disable
```

Confirm the same TCP probe now fails and the image is still displayed.
Block the photo in the dashboard and wait for **Photo blocked.** Sample
the foreground UI through the original expiry. The last visible snapshot's
start and first absent snapshot's end bound the transition. In this run 30
snapshots also checked for reappearance. Restore airplane mode and Wi-Fi to
their initial settings, including on failure. Confirm TCP connectivity,
the original case, the active assignment and the absence of a photo action.

### Home and return

On the separate case, stream the screen while the synthetic photo is open.
The helper accepts Android RGB frames and writes only the frame number, host
monotonic receipt time in nanoseconds and count of pixels matching the
fixture. The RGB channel tolerance is eight levels around the generated
swatch (38, 112, 160). It never writes the image or accessibility tree.

```sh
adb -s "$serial" exec-out screenrecord --output-format=frames --size 192x432 \
  --time-limit 85 - | python3 scripts/measure-pilot-photo-frames.py > "$counts"
```

Run the following steps while the stream drains in another terminal. Record
host timestamps with `time.monotonic_ns()` in the same host process issuing
the Home and return commands. Verify the app PID before Home and after return.

1. Establish a visible positive control. The open fixture yielded 1,176
   matching pixels. Press Home with `adb -s "$serial" shell input keyevent
   KEYCODE_HOME`, confirm the launcher is foreground and that the swatch
   clears from the settled launcher.
2. Block only this photo in the dashboard. Wait for the success message
   while the launcher is still foreground. Check the original grant would
   still have time left upon return.
3. Record the return timestamp immediately before issuing the launcher intent.

```sh
adb -s "$serial" shell am start -a android.intent.action.MAIN \
  -c android.intent.category.LAUNCHER -f 0x10200000 \
  -n dev.animalsos.spike/.MainActivity
```

4. Verify Android brings the existing task forward and shows the same
   assigned case. Continue collecting frames beyond that check. Inspect
   every count received from the return timestamp through the end of the
   observation. In this run the first and maximum counts were both zero.
   Treat missing frames, missing controls for the calibration, a different
   case or a restarted process as inconclusive.
