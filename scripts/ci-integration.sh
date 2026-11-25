#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
# Never inherit the regular dev project's identity or published ports.
project="animal-sos-ci-${GITHUB_RUN_ID:-local}-$$"
export ANIMAL_SOS_API_PORT=0 ANIMAL_SOS_ADMIN_PORT=0 ANIMAL_SOS_MAILPIT_PORT=0
export ANIMAL_SOS_REPORTS_ENABLED=false ANIMAL_SOS_AUTH_IP_SENDS_PER_HOUR=30
compose=(docker compose --project-name "$project" --file infra/compose.dev.yaml)
cleanup() {
  result=$?
  trap - EXIT
  "${compose[@]}" down --volumes --remove-orphans || result=1
  exit "$result"
}
trap cleanup EXIT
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
# 20 concurrent responders, lifecycle staff and participant-block fixtures.
export ANIMAL_SOS_REPORTS_ENABLED=true ANIMAL_SOS_AUTH_IP_SENDS_PER_HOUR=160
export ANIMAL_SOS_AUTH_IP_VERIFICATIONS_PER_HOUR=160
"${compose[@]}" up --wait --wait-timeout 180 api
"${compose[@]}" run --rm --no-deps --build case-publication-test
