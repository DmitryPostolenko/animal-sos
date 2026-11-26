#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."

# Every stop, restart and cleanup is scoped to resources created by this run.
project="animal-sos-failures-$(date -u +%s)-$$"
reports_enabled=true
local_docker() {
  env -i PATH="$PATH" HOME="$HOME" DOCKER_CONFIG="${DOCKER_CONFIG:-$HOME/.docker}" \
    ANIMAL_SOS_REPORTS_ENABLED="$reports_enabled" docker "$@"
}
compose() {
  local_docker compose --env-file /dev/null --project-name "$project" \
    --file infra/compose.dev.yaml --file infra/compose.pilot-failures.yaml "$@"
}
endpoint=$(local_docker context inspect --format '{{.Endpoints.docker.Host}}')
case "$endpoint" in
  unix://*) ;;
  *) echo 'An isolated local Docker engine is required.' >&2; exit 1 ;;
esac

cleanup() {
  local result=$?
  trap - EXIT
  if ! compose down --timeout 10 --volumes --remove-orphans >/dev/null; then
    result=1
  fi
  exit "$result"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

run_phase() {
  compose exec -T -e "ASOS_PILOT_FAILURE_PHASE=$1" failure-probe \
    /tmp/pilot-failures -test.run='^TestPilotFailures$' -test.count=1 -test.timeout=45s -test.v
}

compose up --build --wait --wait-timeout 180 api failure-probe
run_phase baseline

compose stop --timeout 10 mailpit
run_phase smtp-unavailable
compose up --no-deps --no-recreate --wait --wait-timeout 45 mailpit
run_phase smtp-recovered

compose stop --timeout 10 worker
run_phase worker-unavailable
compose up --no-deps --no-recreate --wait --wait-timeout 45 worker
run_phase worker-recovered

compose stop --timeout 10 postgres
run_phase database-unavailable
compose up --no-deps --no-recreate --wait --wait-timeout 90 postgres
run_phase database-recovered

reports_enabled=false
compose up --no-deps --wait --wait-timeout 45 api
run_phase budget-flags
