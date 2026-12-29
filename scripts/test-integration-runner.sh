#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
work=$(mktemp -d "${TMPDIR:-/tmp}/animal-sos-integration.XXXXXX")
trap 'rm -f "$work/docker" "$work/calls" "$work/project"; rmdir "$work"' EXIT
export PATH="$work:$PATH" RUNNER_TEST_DIR="$work"
# Keep the daemon unreachable even if the temporary filesystem is noexec.
unset -f docker
unset DOCKER_CONTEXT
export DOCKER_HOST="unix://$work/no-daemon.sock"

# Record the service or suite selector. The active project must be torn down
# before another one can start, even when they share an explicit subnet.
cat >"$work/docker" <<'DOCKER'
#!/usr/bin/env bash
set -euo pipefail
[[ $1 == compose && $2 == --project-name && $3 == animal-sos-ci-* ]]
project=$3
phase=${project##*-}
args=" $* "
[[ $args == *' --file infra/compose.dev.yaml --file infra/compose.integration.yaml '* ]]
if [[ $TEST_SUBNET ]]; then
  [[ $args == *' --file infra/compose.integration-subnet.yaml '* && $ANIMAL_SOS_TEST_SUBNET == "$TEST_SUBNET" ]]
else
  [[ $args != *'compose.integration-subnet.yaml'* ]]
fi
active=$RUNNER_TEST_DIR/project
if [[ -f $active ]]; then
  [[ $(<"$active") == "$project" ]]
else
  echo "$project" >"$active"
fi
if [[ $args == *' exec -T postgres psql '* ]]; then
  [[ $args == *'max(events)'* ]]
  if [[ $SCENARIO == fail ]]; then echo 200; else exit 2; fi
  exit 0
fi
step=${!#}
if [[ $args == *' down '* ]]; then
  [[ $args == *' --volumes '* && $args == *' --remove-orphans '* && $args == *' --rmi local '* ]]
  rm "$active"
  step=down
elif [[ $args == *' worker api '* ]]; then
  step=worker
elif [[ $args =~ ASOS_([A-Z_]+)=1 ]]; then
  step=${BASH_REMATCH[1]}
fi
echo "$phase $step" >>"$RUNNER_TEST_DIR/calls"
case "$step" in
  down)
    if [[ $SCENARIO == teardown ]]; then exit 8; fi ;;
  SHARED_SIGNIN)
    [[ $ANIMAL_SOS_REPORTS_ENABLED == false && $ANIMAL_SOS_AUTH_IP_SENDS_PER_HOUR == 30 ]]
    [[ $ANIMAL_SOS_AUTH_IP_VERIFICATIONS_PER_HOUR == 100 ]] ;;
  live-contract-check)
    if [[ $SCENARIO != missing ]]; then echo 'OpenAPI live responses: 11 passed'; fi ;;
  OPERATOR_RESPONSE)
    [[ $ANIMAL_SOS_REPORTS_ENABLED == true && $ANIMAL_SOS_WORKER_DELIVERY_ENABLED == false ]]
    [[ $ANIMAL_SOS_AUTH_IP_SENDS_PER_HOUR == 200 && $ANIMAL_SOS_AUTH_IP_VERIFICATIONS_PER_HOUR == 200 ]]
    if [[ $SCENARIO == fail ]]; then exit 7; fi ;;
  NOTIFICATIONS_WORKER)
    [[ $ANIMAL_SOS_WORKER_DELIVERY_ENABLED == true ]]
    [[ $ANIMAL_SOS_URGENT_NO_RESPONSE_MINUTES == 19 && $ANIMAL_SOS_STANDARD_NO_RESPONSE_MINUTES == 71 ]] ;;
esac
DOCKER
chmod +x "$work/docker"

expected() {
  printf 'cases %s\n' migration-check MODERATION_PROJECTION DELETION_CLEANUP api SHARED_SIGNIN \
    staff-auth-test regional-coverage-test CASE_READ_ONLY api case-publication-test live-contract-check
  if [[ $1 == missing ]]; then echo 'cases down'; return; fi
  printf 'cases %s\n' NOTIFICATIONS DEVICE_PUSH down
  if [[ $1 == teardown ]]; then return; fi
  printf 'operator %s\n' api OPERATOR_RESPONSE
  if [[ $1 == fail ]]; then echo 'operator down'; return; fi
  printf 'operator %s\n' REPORT_MODERATION worker NOTIFICATIONS_WORKER down
  printf 'media %s\n' media-store media-test REPORT_MEDIA MEDIA_INTEGRATION media-worker MEDIA_WORKER down
  printf 'deletion %s\n' postgres migrate JOURNAL_RECOVERY api DELETION_READS worker DELETION_WORKER down
}

check() {
  local result=0 errors
  : >"$work/calls"
  errors=$(SCENARIO=$1 TEST_SUBNET=${3:-} ANIMAL_SOS_TEST_SUBNET=${3:-} \
    scripts/ci-integration.sh 2>&1 >/dev/null) || result=$?
  expected "$1" | diff -u - "$work/calls"
  [[ ! -e $work/project ]]
  if [[ $1 == fail ]]; then
    [[ $errors == 'Peak hourly authentication events per scope: 200' ]]
  fi
  if [[ $1 == teardown ]]; then
    [[ $errors == *'Failed to remove integration project '*'(status 8)'* ]]
  fi
  if [[ $result != "$2" ]]; then
    echo "$1: expected exit $2, got $result" >&2
    exit 1
  fi
}

check success 0
check success 0 192.168.252.0/24
check fail 7
check missing 1
check teardown 8 192.168.252.0/24
echo 'Integration runner checks passed'
