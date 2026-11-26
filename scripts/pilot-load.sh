#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
profile=${1:-foreground}
case "$profile" in
    foreground) seed_chat=true ;;
    stress) seed_chat=false ;;
    *) echo "Usage: scripts/pilot-load.sh [foreground|stress]" >&2; exit 1 ;;
esac
project="asos-load-$(python3 -c 'import secrets; print(secrets.token_hex(12))')"
localenv() {
    # Use the locally selected context, ignoring developer dotenv and feature switches.
    env -i PATH="$PATH" HOME="$HOME" DOCKER_CONFIG="${DOCKER_CONFIG:-$HOME/.docker}" \
        COMPOSE_PROJECT_NAME="$project" COMPOSE_FILE=infra/compose.dev.yaml:backend/tests/load/compose.yaml "$@"
}
compose() { localenv docker compose --env-file /dev/null "$@"; }
endpoint=$(localenv docker context inspect --format '{{.Endpoints.docker.Host}}')
case "$endpoint" in
    unix://*) ;;
    *) echo "An isolated local Docker engine is required" >&2; exit 1 ;;
esac
trap '
    status=$?
    trap - EXIT HUP INT TERM
    compose down --volumes --remove-orphans --rmi local >/dev/null || status=1
    exit "$status"
' EXIT
trap 'exit 1' HUP INT TERM

compose up --build --wait --wait-timeout 120 api pilot
compose exec -T pilot go build -o /tmp/pilot ./tests/load
compose exec -T postgres psql -U animalsos -d asos_load -Xq -v ON_ERROR_STOP=1 -v foreground="$seed_chat" --single-transaction \
    <backend/tests/load/seed.sql
status=0
localenv python3 backend/tests/load/resources.py "$profile" || status=1
compose exec -T pilot /tmp/pilot claims || status=1
exit "$status"
