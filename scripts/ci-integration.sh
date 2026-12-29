#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
# Never inherit the regular dev project's identity or published ports.
run_id="animal-sos-ci-${GITHUB_RUN_ID:-local}-$$-$RANDOM"
export ANIMAL_SOS_API_PORT=0 ANIMAL_SOS_ADMIN_PORT=0 ANIMAL_SOS_MAILPIT_PORT=0
export ANIMAL_SOS_REPORTS_ENABLED=false ANIMAL_SOS_AUTH_IP_SENDS_PER_HOUR=30
export ANIMAL_SOS_AUTH_IP_VERIFICATIONS_PER_HOUR=100
export ANIMAL_SOS_MEDIA_STORAGE_MODE=off ANIMAL_SOS_MEDIA_PORT=0
files=(--file infra/compose.dev.yaml --file infra/compose.integration.yaml)
if [[ -n ${ANIMAL_SOS_TEST_SUBNET:-} ]]; then
  files+=(--file infra/compose.integration-subnet.yaml)
fi

# Only one disposable project may use the requested subnet at a time.
start_phase() {
  project="$run_id-$1"
  shift
  compose=(docker compose --project-name "$project" "${files[@]}" "$@")
  trap 'finish_phase "$?"' EXIT
}

# A failed sign-in can exhaust a shared window. Only emit a numeric aggregate.
report_rate_peak() {
  local peak
  peak=$("${compose[@]}" exec -T postgres psql -XAt -U animalsos -d animalsos -v ON_ERROR_STOP=1 \
    -c "SET statement_timeout = '2s'" -q -c "
      SELECT coalesce(max(events), 0) FROM (
        SELECT count(*) AS events FROM public.identity_rate_events
        WHERE created_at > statement_timestamp() - interval '1 hour' GROUP BY scope_key
      ) AS windows" 2>/dev/null) || return 0
  if [[ $peak =~ ^[0-9]+$ ]]; then
    echo "Peak hourly authentication events per scope: $peak" >&2
  fi
}

finish_phase() {
  local result=${1:-0} cleanup_status=0
  trap - EXIT
  if (( result != 0 )); then report_rate_peak; fi
  "${compose[@]}" --profile tools down --volumes --remove-orphans --rmi local || cleanup_status=$?
  if (( cleanup_status != 0 )); then
    echo "Failed to remove integration project $project (status $cleanup_status)" >&2
  fi
  # A teardown error must stop the run, but keep the original test failure.
  if (( result != 0 )); then
    return "$result"
  fi
  return "$cleanup_status"
}
trap 'exit 130' INT
trap 'exit 143' TERM

start_phase cases
export ANIMAL_SOS_WORKER_DELIVERY_ENABLED=false ANIMAL_SOS_PUSH_MODE=off
export ANIMAL_SOS_DELETION_CLEANUP_ENABLED=false
export ANIMAL_SOS_URGENT_NO_RESPONSE_MINUTES=15 ANIMAL_SOS_STANDARD_NO_RESPONSE_MINUTES=60
"${compose[@]}" run --rm migration-check
"${compose[@]}" run --rm --no-deps --build -e ASOS_MODERATION_PROJECTION=1 case-publication-test \
  go test ./internal/integration -run '^TestModerationProjectionIntegration$' -count=1 -v
"${compose[@]}" run --rm --no-deps --build -e ASOS_DELETION_CLEANUP=1 case-publication-test \
  go test ./internal/integration -run '^TestDeletionCleanupIntegration$' -count=1 -v
"${compose[@]}" up --build --wait --wait-timeout 180 admin api
"${compose[@]}" run --rm --no-deps --build -e ASOS_SHARED_SIGNIN=1 mobile-auth-test
"${compose[@]}" run --rm --no-deps --build staff-auth-test
"${compose[@]}" run --rm --no-deps --build regional-coverage-test
"${compose[@]}" run --rm --no-deps --build \
  -e ASOS_CASE_INTEGRATION=0 -e ASOS_CASE_READ_ONLY=1 case-publication-test \
  go test ./internal/integration -run '^TestCasePublicationReadOnly$' -count=1 -v
# Keep auth and regional checks on the default read-only stack. The case
# suites share a Compose source IP across synthetic sign-ins, including the
# 20 concurrent responders and lifecycle staff.
export ANIMAL_SOS_REPORTS_ENABLED=true ANIMAL_SOS_AUTH_IP_SENDS_PER_HOUR=200
export ANIMAL_SOS_AUTH_IP_VERIFICATIONS_PER_HOUR=200
"${compose[@]}" up --wait --wait-timeout 180 api
"${compose[@]}" run --rm --no-deps --build case-publication-test
# A skipped or renamed integration test must not pass this gate.
"${compose[@]}" run --rm -T --no-deps --build live-contract-check | \
  awk '{print} /OpenAPI live responses: 11 passed/ {validated=1} END {exit !validated}'

# Control the clock and leases against PostGIS while the standard worker is idle.
"${compose[@]}" run --rm --no-deps --build -e ASOS_NOTIFICATIONS=1 case-publication-test \
  go test ./internal/integration -run '^TestNotificationIntegration$' -count=1 -v

"${compose[@]}" run --rm --no-deps -e ASOS_DEVICE_PUSH=1 \
  -e PUSH_DEVICE_KEY_FILE=/run/auth-keys/push-device \
  --volume "${project}_auth-keys:/run/auth-keys:ro" case-publication-test \
  go test ./internal/integration -run '^TestDevicePushIntegration$' -count=1 -v

finish_phase

# Start with fresh sign-in counters and mail, keeping the same 200 limits.
# Verify operator signals and staff actions with the delivery worker paused.
start_phase operator
"${compose[@]}" up --build --wait --wait-timeout 180 admin api
"${compose[@]}" run --rm --no-deps --build -e ASOS_OPERATOR_RESPONSE=1 case-publication-test \
  go test ./internal/integration -run '^TestOperatorResponseIntegration$' -count=1 -v

"${compose[@]}" run --rm --no-deps -e ASOS_REPORT_MODERATION=1 -e ASOS_MODERATION_ACTIONS=1 case-publication-test \
  go test ./internal/integration -run '^Test(ReportModeration|ModerationActions)Integration$' -count=1 -v

# Check both running processes with non-default coordination windows.
export ANIMAL_SOS_URGENT_NO_RESPONSE_MINUTES=19 ANIMAL_SOS_STANDARD_NO_RESPONSE_MINUTES=71
export ANIMAL_SOS_WORKER_DELIVERY_ENABLED=true
"${compose[@]}" up --wait --wait-timeout 180 worker api
"${compose[@]}" run --rm --no-deps -e ASOS_NOTIFICATIONS_WORKER=1 case-publication-test \
  go test ./internal/integration -run '^TestNotificationWorkerCompose$' -count=1 -v
export ANIMAL_SOS_URGENT_NO_RESPONSE_MINUTES=15 ANIMAL_SOS_STANDARD_NO_RESPONSE_MINUTES=60
finish_phase

# Use a separate account and object store fixture for the private media profile.
start_phase media --profile media
export ANIMAL_SOS_MEDIA_STORAGE_MODE=local ANIMAL_SOS_MEDIA_UPLOAD_BASE=https://media-store:8443
export ANIMAL_SOS_WORKER_DELIVERY_ENABLED=false ANIMAL_SOS_DELETION_CLEANUP_ENABLED=false
"${compose[@]}" up --build --wait --wait-timeout 180 admin api media-store
"${compose[@]}" run --rm --no-deps --build media-test
# Run the moderation checks before the upload fault fixtures leave pending work.
"${compose[@]}" run --rm --no-deps -e ASOS_REPORT_MEDIA=1 -e ASOS_MODERATION_MEDIA=1 media-test \
  go test ./internal/integration -run '^Test(ReportMediaTarget|ModerationMedia)Integration$' -count=1 -v
"${compose[@]}" run --rm --no-deps -e ASOS_MEDIA_INTEGRATION=1 -e ASOS_MEDIA_ACCESS=1 media-test \
  go test ./internal/integration -run '^TestMedia(Upload|Access)Integration$' -count=1 -v
"${compose[@]}" up --build --wait --wait-timeout 180 media-worker
"${compose[@]}" run --rm --no-deps -e ASOS_MEDIA_WORKER=1 media-test \
  go test ./internal/integration -run '^TestMediaWorkerCompose$' -count=1 -v
finish_phase

# Clone the pre-deletion database before starting live API connections. Run
# deletion requests on this fresh stack so synthetic logins start with fresh rate limits.
start_phase deletion
export ANIMAL_SOS_MEDIA_STORAGE_MODE=off
"${compose[@]}" up -d --wait --wait-timeout 90 postgres
"${compose[@]}" run --rm --no-deps migrate
"${compose[@]}" run --rm --no-deps --build -e ASOS_JOURNAL_RECOVERY=1 case-publication-test \
  go test ./internal/modules/deletion/wiring/postgres -run '^Test(ReplayRestoredSnapshot|TrackMediaSetIntegration|TrackMediaConcurrencyIntegration)$' -count=1 -v
"${compose[@]}" up --build --wait --wait-timeout 180 admin api
"${compose[@]}" run --rm --no-deps -e ASOS_DELETION_READS=1 -e ASOS_STAFF_DELETION=1 -e DELETION_INTEGRATION=1 case-publication-test \
  go test ./internal/integration -run '^Test(Deletion(AuthIntegration|ReadProjections)|StaffDeletionIntegration)$' -count=1 -v
export ANIMAL_SOS_DELETION_CLEANUP_ENABLED=true
"${compose[@]}" up --wait --wait-timeout 180 worker api
"${compose[@]}" run --rm --no-deps -e ASOS_DELETION_WORKER=1 case-publication-test \
  go test ./internal/integration -run '^TestDeletionWorkerCompose$' -count=1 -v
finish_phase
