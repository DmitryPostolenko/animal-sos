#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
# Never inherit the regular dev project's identity or published ports.
project="animal-sos-ci-${GITHUB_RUN_ID:-local}-$$"
export ANIMAL_SOS_API_PORT=0 ANIMAL_SOS_ADMIN_PORT=0 ANIMAL_SOS_MAILPIT_PORT=0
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
