#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
source scripts/local-drill-engine.sh
require_local_drill_engine
project="animal-sos-web-drill-$$-$RANDOM"
texts=$(mktemp -d)
export ANIMAL_SOS_DELETION_HOST=privacy.example.invalid ANIMAL_SOS_DELETION_TEXT_DIR="$texts"
export ASOS_TEST_MAIL=mailpit ANIMAL_SOS_REPORTS_ENABLED=false ANIMAL_SOS_ADMIN_PORT=13000
compose=(docker compose --project-name "$project" --env-file /dev/null
  -f infra/compose.dev.yaml -f infra/compose.integration.yaml
  -f infra/compose.prod.deletion.yaml -f infra/compose.deletion-rehearsal.yaml)
if [[ -n ${ANIMAL_SOS_TEST_SUBNET:-} ]]; then compose+=(-f infra/compose.integration-subnet.yaml); fi
cleanup() {
  result=$?
  trap - EXIT
  "${compose[@]}" --profile tools down --volumes --rmi local || result=$?
  rm -f -- "$texts/privacy.txt" "$texts/deletion-help.txt"
  rmdir -- "$texts"
  exit "$result"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
printf '%s\n' 'DEMO /privacy' >"$texts/privacy.txt"
printf '%s\n' 'DEMO /deletion-help' >"$texts/deletion-help.txt"
chmod 0644 "$texts/privacy.txt" "$texts/deletion-help.txt"
"${compose[@]}" up --wait --wait-timeout 180 --build proxy
[[ "$(docker network inspect --format '{{.Internal}}' "${project}_default")" == true ]]
for service in api worker postgres mailpit proxy admin; do
  [[ "$(docker inspect --format '{{len .HostConfig.PortBindings}}' "$("${compose[@]}" ps -q "$service")")" == 0 ]]
done
"${compose[@]}" run --rm --no-deps --build -T -e ASOS_PUBLIC_DELETION=1 case-publication-test \
  go test ./internal/integration -run '^TestPublicDeletion(Origin|Routes)$' -count=1 -v
# Keep SMTP configured while the isolated mail service is unavailable.
"${compose[@]}" stop mailpit
"${compose[@]}" run --rm --no-deps -T -e ASOS_PUBLIC_DELETION=disconnected case-publication-test \
  go test ./internal/integration -run '^TestPublicDeletionOrigin$' -count=1 -v
"${compose[@]}" up --no-deps --no-recreate --wait --wait-timeout 60 mailpit
export ASOS_TEST_MAIL=off
"${compose[@]}" up --no-deps --wait --wait-timeout 180 api
"${compose[@]}" run --rm --no-deps -T -e ASOS_PUBLIC_DELETION=no-mail case-publication-test \
  go test ./internal/integration -run '^TestPublicDeletionOrigin$' -count=1 -v
