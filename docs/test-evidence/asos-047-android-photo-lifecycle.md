# ASOS-047 — An open volunteer photo offline and after Home

On December 2, 2026 a normally launched Android 16/API 36 ARM64 release
built from `5825990` ran each scenario twice, on four fresh cases. Each had one synthetic
extreme photo and one active volunteer. The API, PostGIS, Mailpit, staff
dashboard, worker and private HTTPS media stack ran in Docker. All moderation
decisions used the dashboard with fresh MFA. Database inspection was read-only.

| Scenario | What the volunteer saw |
|---|---|
| Phone offline, dashboard online | The image was still visible after network loss. In the timed repeat the last visible snapshot started 6.98 s and the first absent snapshot ended 11.01 s after the first failed TCP probe. At the grant measurement, 0.65 s before that probe completed, 56.78 s remained. |
| Back online | During the outage the case reference remained visible and the assignment heading and photo actions disappeared. After reconnecting, the same assigned case and its heading returned. There was no image or open action. |
| Home, staff block, return to existing task | The grant had 57.59 s remaining at baseline. The task returned 2.07 s later in the same process, before natural expiry. None of the 21 captured frames over 5.33 s contained pixels matching the fixture. The repeat returned 2.36 s after the grant measurement (56.99 s remaining) and produced 19 frames over 5.39 s. The first and maximum counts in both runs were zero. The case remained assigned with no photo controls. |

In the first offline run, 9.58 s from the pre-disconnect measurement was an upper bound on visibility after disconnection. The repeat measured from the first of two consecutive failed device TCP probes and checked airplane mode. The host dashboard and database stayed reachable. The recipe below adds a simultaneous host-side API check for future runs.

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
```

Run the following block in Bash with the original case ID, device serial and
a fresh loss-marker path and the local API trust root in `rehearsal_ca`. Stage the dashboard confirmation in a second window
before starting. The subshell keeps cleanup active through observation. The
dedicated emulator must start with airplane mode disabled.

```bash
(
  set -e
  device=(adb -s "$serial" shell)
  [[ "$("${device[@]}" cmd connectivity airplane-mode)" == disabled ]]
  wifi=$("${device[@]}" settings get global wifi_on)
  [[ "$wifi" == 0 || "$wifi" == 1 ]]
  [[ ! -e "$loss_marker" ]]
  "${device[@]}" toybox nc -z -w 1 10.0.2.2 18443
  restore() {
    local status=$?
    trap - EXIT
    "${device[@]}" cmd connectivity airplane-mode disable || status=1
    if [[ "$wifi" == 1 ]]; then
      "${device[@]}" svc wifi enable || status=1
    else
      "${device[@]}" svc wifi disable || status=1
    fi
    exit "$status"
  }
  trap restore EXIT
  trap 'exit 1' HUP INT TERM
  "${device[@]}" cmd connectivity airplane-mode enable
  "${device[@]}" svc wifi disable
  python3 - "$serial" "$loss_marker" "$case_id" "$rehearsal_ca" <<'PYTHON'
import runpy, subprocess, sys, time
from pathlib import Path
from xml.etree import ElementTree

observer = runpy.run_path("scripts/observe-pilot-photo.py")
adb = ["adb", "-s", sys.argv[1]]
case = "Case ID " + sys.argv[3]
image = observer["IMAGE"]

def labels():
    data = subprocess.check_output(adb + ["exec-out", "uiautomator", "dump", "/dev/tty"], timeout=15)
    end = b"</hierarchy>"
    tree = ElementTree.fromstring(data[data.index(b"<?xml"):data.index(end) + len(end)])
    visible = observer["visible_labels"](tree)
    if case not in visible:
        raise SystemExit("Original case absent from snapshot")
    return visible

def radio(*args):
    return subprocess.check_output(adb + ["shell", *args], timeout=5).strip()

deadline = time.monotonic() + 10
loss = None
while time.monotonic() < deadline:
    probe = subprocess.run(adb + ["shell", "toybox", "nc", "-z", "-w", "1", "10.0.2.2", "18443"], timeout=5)
    if probe.returncode == 0:
        loss = None
    elif loss is None:
        loss = time.monotonic_ns()
    else:
        if radio("cmd", "connectivity", "airplane-mode") != b"enabled" or radio("settings", "get", "global", "wifi_on") != b"0":
            raise SystemExit("Emulator radios did not turn off")
        subprocess.run(["curl", "--silent", "--show-error", "--fail", "--noproxy", "*",
                        "--max-time", "3", "--cacert", sys.argv[4], "--output", "/dev/null",
                        "--resolve", "api.animalsos.test:18443:127.0.0.1",
                        "https://api.animalsos.test:18443/api/v1/config"], check=True)
        Path(sys.argv[2]).write_text(str(loss))
        break
    time.sleep(0.1)
else:
    raise SystemExit("Two consecutive device TCP failures were not confirmed")
start = time.monotonic_ns()
if image not in labels():
    raise SystemExit("Missing visible offline control")
print("Image still visible offline. Confirm the staged block in the dashboard now.", flush=True)
last, first, samples = start, None, 0
while time.monotonic_ns() - loss < 65_000_000_000:
    before = time.monotonic_ns()
    screen = labels()
    after = time.monotonic_ns()
    samples += 1
    if image in screen:
        if first is not None:
            raise SystemExit("Image reappeared while offline")
        last = before
    elif first is None:
        first = after
if first is None or {"Close photo", "Open photo", "I understand. Open photo"} & screen:
    raise SystemExit("Photo or its controls remained")
print(samples, (last - loss) / 1e9, (first - loss) / 1e9)
PYTHON
)
```

Wait for **Photo blocked.** in the dashboard and verify the decision targeted
this case's only photo. Discard a run without confirmation during the offline
observation. Each valid snapshot covers the interval around one ADB call.
Subtract the first of the consecutive failed probes' completion times from the last visible start and
first absent end. The measured runs also sampled through the original grant
expiry (30 and 31 snapshots). After cleanup, check the original radio
settings, successful TCP connectivity and the original active assignment
without a photo action. Allow time for the connection and case details to return.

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
host timestamps with `time.monotonic_ns()` on the host issuing the device commands. Verify the app PID before Home and after return.

1. Establish a visible positive control. The open fixture yielded 1,176
   matching pixels. Press Home with `adb -s "$serial" shell input keyevent
   KEYCODE_HOME`, confirm the launcher is foreground and that the swatch
   clears from the settled launcher.
2. Block only this photo in the dashboard. Wait for the success message
   while the launcher is still foreground. Check the original grant would
   still have time left upon return.
3. Capture the host timestamp immediately before bringing the task forward.
   Keep the marker alongside the frame counts for that run.

```sh
python3 - "$serial" "$counts.return-ns" <<'PYTHON'
from pathlib import Path
import subprocess, sys, time

launch = ["adb", "-s", sys.argv[1], "shell", "am", "start",
          "-a", "android.intent.action.MAIN", "-c", "android.intent.category.LAUNCHER",
          "-f", "0x10200000", "-n", "dev.animalsos.spike/.MainActivity"]
returned = time.monotonic_ns()
subprocess.run(launch, check=True)
Path(sys.argv[2]).write_text(str(returned))
PYTHON
```

4. Verify Android brings the existing task forward and shows the same
   assigned case. Continue collecting frames beyond that check. Inspect
   every count received from the return timestamp through the end of the
   observation. In this run the first and maximum counts were both zero.
   Treat missing frames, missing controls for the calibration, a different
   case or a restarted process as inconclusive.

After verifying the recovered screen and finishing the observation, record the
end on the same host. Let the recording finish and select the rows using both
markers. The result gives the sample count, first count and maximum count.

```sh
python3 -c 'import time; print(time.monotonic_ns())' > "$counts.end-ns"
# Once the frame stream has drained:
python3 - "$counts" <<'PYTHON'
from pathlib import Path
import sys

counts = Path(sys.argv[1])
start = int(Path(str(counts) + ".return-ns").read_text())
end = int(Path(str(counts) + ".end-ns").read_text())
rows = (map(int, row.split()) for row in counts.read_text().splitlines())
pixels = [n for _, received, n in rows if start <= received <= end]
if not pixels:
    raise SystemExit("No frames in the return interval")
print(len(pixels), pixels[0], max(pixels))
PYTHON
```
