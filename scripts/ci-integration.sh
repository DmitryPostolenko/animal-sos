#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
# Never inherit the regular dev project's identity or published ports.
project="animal-sos-ci-${GITHUB_RUN_ID:-local}-$$"
export ANIMAL_SOS_API_PORT=0 ANIMAL_SOS_ADMIN_PORT=0 ANIMAL_SOS_MAILPIT_PORT=0
export ANIMAL_SOS_REPORTS_ENABLED=false ANIMAL_SOS_AUTH_IP_SENDS_PER_HOUR=30
export ANIMAL_SOS_MEDIA_STORAGE_MODE=off ANIMAL_SOS_MEDIA_PORT=0
compose=(docker compose --project-name "$project" --file infra/compose.dev.yaml)
media_compose=(docker compose --project-name "$project-media" --file infra/compose.dev.yaml --profile media)
cleanup() {
  result=$?
  trap - EXIT
  "${compose[@]}" down --volumes --remove-orphans || result=1
  "${media_compose[@]}" down --volumes --remove-orphans || result=1
  exit "$result"
}
trap cleanup EXIT
export ANIMAL_SOS_WORKER_DELIVERY_ENABLED=false ANIMAL_SOS_PUSH_MODE=off
export ANIMAL_SOS_URGENT_NO_RESPONSE_MINUTES=15 ANIMAL_SOS_STANDARD_NO_RESPONSE_MINUTES=60
"${compose[@]}" run --rm migration-check
"${compose[@]}" up --build --wait --wait-timeout 180 admin api
"${compose[@]}" run --rm --no-deps --build mobile-auth-test
"${compose[@]}" run --rm --no-deps --build staff-auth-test
"${compose[@]}" run --rm --no-deps --build regional-coverage-test
"${compose[@]}" run --rm --no-deps --build \
  -e ASOS_CASE_INTEGRATION=0 -e ASOS_CASE_READ_ONLY=1 case-publication-test \
  go test ./internal/integration -run '^TestCasePublicationReadOnly$' -count=1 -v
# Keep auth and regional checks on the default read-only stack. The case
# suites share a Compose source IP across synthetic sign-ins, including the
# 20 concurrent responders, lifecycle staff and operator queue fixtures.
export ANIMAL_SOS_REPORTS_ENABLED=true ANIMAL_SOS_AUTH_IP_SENDS_PER_HOUR=200
export ANIMAL_SOS_AUTH_IP_VERIFICATIONS_PER_HOUR=200
"${compose[@]}" up --wait --wait-timeout 180 api
"${compose[@]}" run --rm --no-deps --build case-publication-test

# Control the clock and leases against PostGIS while the standard worker is idle.
"${compose[@]}" run --rm --no-deps --build -e ASOS_NOTIFICATIONS=1 case-publication-test \
  go test ./internal/integration -run '^TestNotificationIntegration$' -count=1 -v

"${compose[@]}" run --rm --no-deps -e ASOS_DEVICE_PUSH=1 \
  -e PUSH_DEVICE_KEY_FILE=/run/auth-keys/push-device \
  --volume "${project}_auth-keys:/run/auth-keys:ro" case-publication-test \
  go test ./internal/integration -run '^TestDevicePushIntegration$' -count=1 -v

# Verify operator signals and staff actions with the delivery worker paused.
"${compose[@]}" run --rm --no-deps -e ASOS_OPERATOR_RESPONSE=1 case-publication-test \
  go test ./internal/integration -run '^TestOperatorResponseIntegration$' -count=1 -v

"${compose[@]}" run --rm --no-deps -e ASOS_REPORT_MODERATION=1 -e ASOS_MODERATION_ACTIONS=1 case-publication-test \
  go test ./internal/integration -run '^Test(ReportModeration|ModerationActions)Integration$' -count=1 -v

export ANIMAL_SOS_WORKER_DELIVERY_ENABLED=true
"${compose[@]}" up --wait --wait-timeout 180 worker api
"${compose[@]}" run --rm --no-deps -e ASOS_NOTIFICATIONS_WORKER=1 case-publication-test \
  go test ./internal/integration -run '^TestNotificationWorkerCompose$' -count=1 -v


# Use a separate account and object store fixture for the private media profile.
export ANIMAL_SOS_MEDIA_STORAGE_MODE=local ANIMAL_SOS_MEDIA_UPLOAD_BASE=https://media-store:8443
export ANIMAL_SOS_WORKER_DELIVERY_ENABLED=false
"${media_compose[@]}" up --build --wait --wait-timeout 180 admin api media-store
"${media_compose[@]}" run --rm --no-deps --build media-test
# Run the moderation checks before the upload fault fixtures leave pending work.
"${media_compose[@]}" run --rm --no-deps -e ASOS_REPORT_MEDIA=1 -e ASOS_MODERATION_MEDIA=1 media-test \
  go test ./internal/integration -run '^Test(ReportMediaTarget|ModerationMedia)Integration$' -count=1 -v
"${media_compose[@]}" run --rm --no-deps -e ASOS_MEDIA_INTEGRATION=1 -e ASOS_MEDIA_ACCESS=1 media-test \
  go test ./internal/integration -run '^TestMedia(Upload|Access)Integration$' -count=1 -v
"${media_compose[@]}" up --build --wait --wait-timeout 180 media-worker
"${media_compose[@]}" run --rm --no-deps -e ASOS_MEDIA_WORKER=1 media-test \
  go test ./internal/integration -run '^TestMediaWorkerCompose$' -count=1 -v
