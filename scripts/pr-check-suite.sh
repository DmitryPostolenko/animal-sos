#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."

case ${1:-} in
  server|mobile) ;;
  *) echo "Usage: $0 server|mobile" >&2; exit 2 ;;
esac

# One disposable project per revision, including a private PostGIS volume.
project="animal-sos-pr-$$-$RANDOM-$RANDOM"
compose=(docker compose -p "$project" -f infra/compose.dev.yaml -f infra/compose.pr-check.yaml)
cleanup() {
  result=$?
  trap - EXIT
  "${compose[@]}" --profile tools down --volumes --rmi local || result=1
  exit "$result"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

"${compose[@]}" run --rm -T migration-check
make COMPOSE="${compose[*]}" backend-lint test-backend contract-check sqlc-check admin-check
if [[ $1 == mobile ]]; then
  scripts/with-mobile-env.sh mobile/gradlew -p mobile --console=plain \
    :androidApp:checkAndroidRuntimeLocks :composeApp:testAndroidHostTest :androidApp:assembleDebug
fi
