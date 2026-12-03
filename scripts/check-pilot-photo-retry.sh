#!/usr/bin/env bash
# Run on a prepared, clean API 36 pilot emulator against its disposable Compose project.
set -euo pipefail

if (( $# < 3 )); then
  echo "Usage: $0 emulator-serial media-ca-file docker compose [project and overlay options...]" >&2
  exit 2
fi
serial=$1
ca=$2
shift 2
stack=("$@")
device=(adb -s "$serial")
port=${ANIMAL_SOS_PILOT_MEDIA_TLS_PORT:-19443}
origin="https://media-store:$port"
[[ "$serial" == emulator-* && "$("${device[@]}" shell getprop ro.build.version.sdk)" == 36 ]]
store=$("${stack[@]}" ps --status running -q media-store)
[[ -r "$ca" && -n "$store" ]]
health() {
  curl --silent --show-error --fail --noproxy '*' --max-time 5 --cacert "$ca" \
    --resolve "media-store:$port:127.0.0.1" "$origin/healthz" --output /dev/null
}
health

tmp=$(mktemp -d)
receiver="animal-sos-upload-retry-$$-$RANDOM"
instrumentation=""
restore_needed=true
restore_store() {
  if docker container inspect "$receiver" >/dev/null 2>&1; then
    docker stop "$receiver" >/dev/null || return 1
  fi
  docker start "$store" >/dev/null || return 1
  local deadline=$((SECONDS + 45))
  until health 2>/dev/null; do
    if (( SECONDS >= deadline )); then echo "Media store did not recover" >&2; return 1; fi
    sleep 1
  done
  restore_needed=false
}
cleanup() {
  local status=$?
  trap - EXIT
  if [[ -n "$instrumentation" ]] && kill -0 "$instrumentation" 2>/dev/null; then
    kill "$instrumentation" 2>/dev/null || true
    "${device[@]}" shell am force-stop dev.animalsos.spike >/dev/null || true
  fi
  if [[ "$restore_needed" == true ]]; then restore_store || status=1; fi
  rm -f "$tmp/instrumentation"
  rmdir "$tmp"
  exit "$status"
}
trap cleanup EXIT
trap 'exit 1' INT TERM HUP

"${stack[@]}" stop media-store >/dev/null
"${stack[@]}" run --rm --detach --no-deps --name "$receiver" \
  --publish "127.0.0.1:$port:8443" photo-upload-interruption >/dev/null
: > "$tmp/instrumentation"
suite=dev.animalsos.spike.PilotCaseJourneyTest
"${device[@]}" shell am instrument -w -e class "$suite#retriesAnInterruptedGalleryUploadOnTheSameCase" \
  -e pilotPhotoRetryProbe true -e pilotPolicyMailpitPort 18444 \
  dev.animalsos.spike.test/androidx.test.runner.AndroidJUnitRunner > "$tmp/instrumentation" &
instrumentation=$!
deadline=$((SECONDS + 150))
case_id=""
while [[ -z "$case_id" ]]; do
  case_id=$(sed -nE 's/^PILOT_UPLOAD_RETRY_CASE=([0-9a-f-]{36}).*/\1/p' "$tmp/instrumentation")
  if [[ -z "$case_id" ]]; then
    if (( SECONDS >= deadline )) || ! kill -0 "$instrumentation" 2>/dev/null; then
      echo "Android did not reach the retry state" >&2
      exit 1
    fi
    sleep 1
  fi
done

counts() {
  "${stack[@]}" exec -T postgres psql -XqAt -U animalsos -d animalsos \
    -v ON_ERROR_STOP=1 -v case_id="$case_id" <<'SQL'
SELECT c.status,
 (SELECT count(*) FROM public.media_upload_sessions u WHERE u.case_id = c.id),
 (SELECT count(*) FROM public.case_media m WHERE m.case_id = c.id),
 (SELECT count(*) FROM public.case_media m JOIN public.media_upload_sessions u
    ON u.id = m.upload_id AND u.attached_id = m.id
    WHERE m.case_id = c.id AND m.processing_state = 'ready'
    AND m.processed_key IS NOT NULL AND m.preview_key IS NOT NULL),
 (SELECT count(*) FROM public.media_completion_keys k JOIN public.media_upload_sessions u
    ON u.id = k.upload_id WHERE u.case_id = c.id),
 (SELECT min(u.id::text) FROM public.media_upload_sessions u WHERE u.case_id = c.id)
FROM public.cases c WHERE c.id = :'case_id'::uuid;
SQL
}
before=$(counts)
[[ "${before%|*}" == 'open|1|0|0|0' ]]
docker logs "$receiver" 2>&1 | grep -Fx 'Interrupted a synthetic JPEG upload after reading its first byte.'
restore_store
"${device[@]}" shell touch "/sdcard/Android/data/dev.animalsos.spike/files/retry-store-$case_id"
deadline=$((SECONDS + 100))
while kill -0 "$instrumentation" 2>/dev/null; do
  if (( SECONDS >= deadline )); then echo "Android did not complete the retry" >&2; exit 1; fi
  sleep 1
done
wait "$instrumentation"
instrumentation=""
grep -Fx 'OK (1 test)' "$tmp/instrumentation"
after=$(counts)
[[ "${after%|*}" == 'open|1|1|1|1' && "${before##*|}" == "${after##*|}" ]]
echo "Same open case and reservation. One completion, one ready photo and both renditions."
