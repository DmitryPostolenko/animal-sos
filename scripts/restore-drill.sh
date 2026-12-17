#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
umask 077

# All Docker names and PostgreSQL fixtures are disposable and specific to this run.
work=$(mktemp -d)
project="animal-sos-restore-$(date -u +%s)-$$"
source_net="$project-source"
restore_net="$project-recovery"
source_db="$project-source-db"
restore_db="$project-recovery-db"
tooling="$project-tooling"
runtime="$project-runtime"
archive_tool="$project-archive"
archives="$project-archives"
keys="$project-keys"
recipients="$project-recipients"
identities="$project-identities"
pgpass="$project-pgpass"
source_journal="$project-journal"
restore_journal="$project-journal-copy"
incomplete_journal="$project-incomplete-journal"
source_objects="$project-source-objects"
restore_objects="$project-restored-objects"
object_copies="$project-object-copies"
checkpoint_volume="$project-checkpoint"
fixture_tools="$project-fixture-tools"
volumes=("$archives" "$keys" "$recipients" "$identities" "$pgpass" "$source_journal" "$restore_journal"
  "$incomplete_journal" "$source_objects" "$restore_objects" "$object_copies" "$checkpoint_volume" "$fixture_tools")
label=dev.animalsos.restore-drill
postgres_image='postgis/postgis:18-3.6-alpine@sha256:c53a483fc274072dfa02cd491efa79f3c8ae0a10774a0ece6c9c53b6a632cdef'

cleanup() {
  result=$?
  trap - EXIT
  for container in "$source_db" "$restore_db" "$project-api" "$project-worker"; do
    if [[ $(docker container inspect --format "{{index .Config.Labels \"$label\"}}" "$container" 2>/dev/null) == "$project" ]]; then
      docker rm -fv "$container" >/dev/null || result=1
    fi
  done
  for volume in "${volumes[@]}"; do
    if [[ $(docker volume inspect --format "{{index .Labels \"$label\"}}" "$volume" 2>/dev/null) == "$project" ]]; then
      docker volume rm "$volume" >/dev/null || result=1
    fi
  done
  for network in "$source_net" "$restore_net"; do
    if [[ $(docker network inspect --format "{{index .Labels \"$label\"}}" "$network" 2>/dev/null) == "$project" ]]; then
      docker network rm "$network" >/dev/null || result=1
    fi
  done
  docker image rm "$tooling" "$runtime" "$archive_tool" >/dev/null 2>&1 || true
  rm -r -- "$work" || result=1
  exit "$result"
}
trap cleanup EXIT

# Explicit, non-overlapping local subnets are optional on crowded Docker hosts.
docker network create --internal --label "$label=$project" ${ASOS_RESTORE_SOURCE_SUBNET:+--subnet="$ASOS_RESTORE_SOURCE_SUBNET"} "$source_net" >/dev/null
docker network create --internal --label "$label=$project" ${ASOS_RESTORE_TARGET_SUBNET:+--subnet="$ASOS_RESTORE_TARGET_SUBNET"} "$restore_net" >/dev/null
for volume in "${volumes[@]}"; do
  docker volume create --label "$label=$project" "$volume" >/dev/null
done
docker build --quiet --target tooling --tag "$tooling" backend >/dev/null
docker build --quiet --target runtime --tag "$runtime" backend >/dev/null
docker build --platform linux/amd64 --quiet --file infra/backup/Dockerfile --tag "$archive_tool" . >/dev/null
# The fixture runs as the unprivileged app UID in the pinned age tooling image.
docker run --rm --network none -e GOARCH=amd64 --mount "type=volume,source=$fixture_tools,target=/tools" \
  "$tooling" go test -c -o /tools/restore-fixture ./internal/modules/deletion/wiring/postgres

platform=(--platform linux/amd64)
secret_mount=(--mount "type=volume,source=$pgpass,target=/database-secret,readonly")
fixture_password=$(docker run --rm "${platform[@]}" --network none "$postgres_image" sh -eu -c 'od -An -N24 -tx1 /dev/urandom | tr -d "[:space:]"')
[[ $fixture_password =~ ^[0-9a-f]{48}$ ]]
# Pass generated test secrets by environment/stdin without printing them.
printf '%s\n' "$fixture_password" | docker run --rm -i "${platform[@]}" --network none \
  --mount "type=volume,source=$pgpass,target=/database-secret" "$postgres_image" sh -eu -c '
    umask 077
    read -r password
    printf "postgres:5432:*:animalsos:%s\n" "$password" > /database-secret/pgpass
  '

docker run --rm "${platform[@]}" --network none \
  --mount "type=volume,source=$recipients,target=/recipients" \
  --mount "type=volume,source=$source_objects,target=/source-objects" \
  --mount "type=volume,source=$restore_objects,target=/restore-objects" \
  --mount "type=volume,source=$object_copies,target=/copies" \
  --mount "type=volume,source=$identities,target=/identities" "$archive_tool" sh -eu -c '
    umask 077
    age-keygen -o /identities/recovery 2>/dev/null
    age-keygen -o /identities/wrong 2>/dev/null
    age-keygen -y /identities/recovery > /recipients/backup
    chmod 0700 /source-objects /restore-objects /copies
    chown 65532:65532 /source-objects /restore-objects /copies /recipients/backup /identities/recovery
  '

docker run --rm "${platform[@]}" --network none \
  --mount "type=volume,source=$keys,target=/run/auth-keys" \
  --mount "type=volume,source=$source_journal,target=/var/lib/animal-sos/deletion-journal" \
  --mount "type=bind,source=$PWD/infra/scripts/init-auth-keys.sh,target=/scripts/init-auth-keys.sh,readonly" \
  "$postgres_image" sh /scripts/init-auth-keys.sh

start_database() {
  local container=$1 network=$2 database=$3
  docker run -d "${platform[@]}" --name "$container" --label "$label=$project" --network "$network" --network-alias postgres \
    -e POSTGRES_USER=animalsos -e "POSTGRES_PASSWORD=$fixture_password" -e "POSTGRES_DB=$database" \
    "$postgres_image" >/dev/null
  for _ in {1..60}; do
    if docker exec "$container" pg_isready -q -h 127.0.0.1 -U animalsos -d "$database"; then return 0; fi
    sleep 1
  done
  printf '%s\n' 'Disposable PostgreSQL did not become ready.' >&2
  return 1
}
url() { printf 'postgres://animalsos:%s@postgres:5432/%s?sslmode=disable' "$fixture_password" "$1"; }

source_url=$(url asos32_source)
restore_url=$(url asos32_restored)
key_mount=(--mount "type=volume,source=$keys,target=/run/auth-keys,readonly" -e DELETION_JOURNAL_KEY_FILE=/run/auth-keys/deletion-journal -e DELETION_JOURNAL_DIR=/journal)
fixture() {
  local network=$1 database_url=$2 phase=$3 journal=$4
  shift 4
  local mounts=()
  if [[ $network == "$source_net" ]]; then
    mounts+=(--mount "type=volume,source=$source_objects,target=/objects"
      --mount "type=volume,source=$object_copies,target=/copies"
      --mount "type=volume,source=$recipients,target=/recipients,readonly")
  else
    mounts+=(--mount "type=volume,source=$restore_objects,target=/objects")
    if [[ $phase == *-objects ]]; then
      mounts+=(--mount "type=volume,source=$object_copies,target=/copies,readonly"
        --mount "type=volume,source=$identities,target=/identities,readonly")
    fi
  fi
  docker run --rm "${platform[@]}" --user 65532:65532 --network "$network" "${mounts[@]}" "$@" \
    -e "DATABASE_URL=$database_url" -e "ASOS_RESTORE_DRILL_PHASE=$phase" \
    "${key_mount[@]}" --mount "type=volume,source=$journal,target=/journal" \
    --mount "type=volume,source=$fixture_tools,target=/tools,readonly" \
    "$archive_tool" /tools/restore-fixture -test.run='^TestRestoreDrillFixture$' -test.count=1
}
archive_read=(--mount "type=volume,source=$archives,target=/archives,readonly")
archive_write=(--mount "type=volume,source=$archives,target=/archives")
backup_client=(-e PGHOST=postgres -e PGUSER=animalsos -e PGPASSFILE=/database-secret/pgpass "${secret_mount[@]}")
checkpoint_flags=(-e APP_ENV=dev -e DELETION_RECOVERY_MODE=true -e SMTP_MODE=off -e PUSH_MODE=off -e WORKER_DELIVERY_ENABLED=false)

start_database "$source_db" "$source_net" asos32_source
docker run --rm "${platform[@]}" --network "$source_net" "${backup_client[@]}" -e PGDATABASE=asos32_source \
  --mount "type=bind,source=$PWD/infra/scripts/migrate.sql,target=/migrations/run.sql,readonly" \
  --mount "type=bind,source=$PWD/infra/scripts/migration-source.sh,target=/migrations/source.sh,readonly" \
  --mount "type=bind,source=$PWD/backend/db/migrations,target=/migrations/versions,readonly" \
  "$postgres_image" psql -X -q -v ON_ERROR_STOP=1 --single-transaction -f /migrations/run.sql >/dev/null
fixture "$source_net" "$source_url" seed "$source_journal"
docker run --rm "${platform[@]}" --network "$source_net" "${backup_client[@]}" -e PGDATABASE=asos32_source \
  "${archive_write[@]}" -e AGE_RECIPIENTS_FILE=/recipients/backup \
  --mount "type=volume,source=$recipients,target=/recipients,readonly" "$archive_tool" backup drill > "$work/backup"
backup_at=$(awk -F= '$1=="backup_started_epoch" {print $2}' "$work/backup")
archive_digest=$(awk -F= '$1=="backup_archive_sha256" {print $2}' "$work/backup")
[[ $backup_at =~ ^[0-9]+$ && $archive_digest =~ ^[0-9a-f]{64}$ ]]
object_digest=$(fixture "$source_net" "$source_url" snapshot "$source_journal" | awk -F= '$1=="copy_sha256" {print $2}')
[[ $object_digest =~ ^[0-9a-f]{64}$ ]]
object_flags=(-e "ASOS_OBJECT_SHA256=$object_digest" -e "BACKUP_EXPECTED_SHA256=$archive_digest")

# Freeze writers before each paired cutoff. The first authentic pair must no
# longer qualify once post-backup revocations have changed the trusted cutoff.
seal_cutoff() {
  local name=$1
  docker run --rm --network "$source_net" -e "DATABASE_URL=$source_url" \
    "${checkpoint_flags[@]}" "${key_mount[@]}" --mount "type=volume,source=$source_journal,target=/journal" \
    "$runtime" /worker seal-deletion-journal > "$work/$name.json"
  checkpoint_digest=$(docker run --rm -i "${platform[@]}" --network none "$postgres_image" \
    sha256sum < "$work/$name.json" | awk '{print $1}')
  [[ $checkpoint_digest =~ ^[0-9a-f]{64}$ ]]
  docker run --rm -i "${platform[@]}" --network none \
    --mount "type=volume,source=$checkpoint_volume,target=/checkpoint" "$postgres_image" sh -eu -c '
      cat > "/checkpoint/$1.json"
      chmod 0444 "/checkpoint/$1.json"
    ' seal "$name" < "$work/$name.json"
  inventory_digest=$(fixture "$source_net" "$source_url" inventory "$source_journal" "${object_flags[@]}" \
    -e "ASOS_INVENTORY_NAME=$name" -e "DELETION_JOURNAL_CHECKPOINT_SHA256=$checkpoint_digest" | awk -F= '$1=="copy_sha256" {print $2}')
  [[ $inventory_digest =~ ^[0-9a-f]{64}$ ]]
}
seal_cutoff prior
prior_inventory_digest=$inventory_digest
fixture "$source_net" "$source_url" cutoff "$source_journal"
seal_cutoff journal

copy_journal() {
  local mode=$1 target=$2
  docker run --rm "${platform[@]}" --network none \
    --mount "type=volume,source=$source_journal,target=/source,readonly" \
    --mount "type=volume,source=$target,target=/target" "$postgres_image" sh -eu -c '
      chmod 0700 /target
      chown 65532:65532 /target
      cp -p /source/*.record /target/
      if [ "$1" = incomplete ]; then
        for record in /target/*.record; do rm "$record"; break; done
      fi
    ' copy "$mode"
}
copy_journal incomplete "$incomplete_journal"
copy_journal complete "$restore_journal"

restore() {
  local digest=$1 identity=$2 database=$3 snapshot=${4:-drill}
  docker run --rm "${platform[@]}" --network "$restore_net" "${backup_client[@]}" -e PGDATABASE=postgres \
    "${archive_read[@]}" -e "BACKUP_EXPECTED_SHA256=$digest" -e "AGE_IDENTITY_FILE=/identities/$identity" \
    --mount "type=volume,source=$identities,target=/identities,readonly" \
    --tmpfs /restore-scratch:rw,noexec,nosuid,nodev,mode=0700,size=128m "$archive_tool" restore "$snapshot" "$database"
}
replay() {
  docker run --rm --network "$restore_net" -e "DATABASE_URL=$restore_url" \
    "${checkpoint_flags[@]}" "${key_mount[@]}" --mount "type=volume,source=${2:-$restore_journal},target=/journal,readonly" \
    --mount "type=volume,source=$checkpoint_volume,target=/checkpoint,readonly" \
    -e "DELETION_JOURNAL_CHECKPOINT_FILE=/checkpoint/${3:-journal}.json" -e "DELETION_JOURNAL_CHECKPOINT_SHA256=$1" \
    "$runtime" /worker replay-deletion-journal
}
recover_objects() {
  fixture "$restore_net" "$restore_url" "$1" "$restore_journal" "${object_flags[@]}" \
    -e "ASOS_INVENTORY_NAME=$2" -e "ASOS_INVENTORY_SHA256=$3" -e "DELETION_JOURNAL_CHECKPOINT_SHA256=$checkpoint_digest"
}
expect_failure() {
  local name=$1 message=$2
  shift 2
  if "$@" > "$work/last-rejection" 2>&1; then
    printf 'Recovery incorrectly accepted %s.\n' "$name" >&2
    return 1
  fi
  if ! grep -Fq -- "$message" "$work/last-rejection"; then
    printf 'Unexpected failure while checking rejection of %s.\n' "$name" >&2
    return 1
  fi
  printf 'Rejected %s.\n' "$name"
}

expect_failure 'a source checkpoint with a missing mirrored record' 'deletion journal checkpoint failed' \
  docker run --rm --network "$source_net" \
  -e "DATABASE_URL=$source_url" "${checkpoint_flags[@]}" "${key_mount[@]}" \
  --mount "type=volume,source=$incomplete_journal,target=/journal" "$runtime" /worker seal-deletion-journal
docker stop "$source_db" >/dev/null
outage_at=$(date -u +%s)
# Nothing in the recovery phase may read a file from the original host.
[[ $(docker container inspect --format "{{index .Config.Labels \"$label\"}}" "$source_db") == "$project" ]]
docker rm -v "$source_db" >/dev/null
for volume in "$source_journal" "$source_objects"; do
  [[ $(docker volume inspect --format "{{index .Labels \"$label\"}}" "$volume") == "$project" ]]
  docker volume rm "$volume" >/dev/null
done

start_database "$restore_db" "$restore_net" postgres
[[ $(docker network inspect --format '{{.Internal}}' "$restore_net") == true ]]
[[ $(docker inspect --format '{{len .HostConfig.PortBindings}}' "$restore_db") == 0 ]]
wrong_digest=$(printf '%064d' 0)
expect_failure 'an unexpected archive digest' 'Archive digest mismatch.' restore "$wrong_digest" recovery asos32_wrong_digest
expect_failure 'an incorrect decryption key' 'Archive decryption or authentication failed.' \
  restore "$archive_digest" wrong asos32_wrong_key
restore "$archive_digest" recovery asos32_restored > "$work/restore"
expect_failure 'an existing restore database' 'Could not create a new recovery database.' \
  restore "$archive_digest" recovery asos32_restored
fixture "$restore_net" "$restore_url" baseline "$restore_journal"
expect_failure 'a journal missing a record' 'deletion journal replay failed checkpoint or database validation' \
  replay "$checkpoint_digest" "$incomplete_journal"
fixture "$restore_net" "$restore_url" baseline "$restore_journal"
expect_failure 'an unknown cutoff' 'deletion journal replay failed checkpoint or database validation' replay ''
expect_failure 'a superseded checkpoint' 'deletion journal replay failed checkpoint or database validation' \
  replay "$checkpoint_digest" "$restore_journal" prior
expect_failure 'a different checkpoint digest' 'deletion journal replay failed checkpoint or database validation' \
  replay "$wrong_digest"
fixture "$restore_net" "$restore_url" baseline "$restore_journal"
expect_failure 'serving during recovery' 'serving is disabled during journal recovery' \
  docker run --rm --network "$restore_net" \
  "${checkpoint_flags[@]}" "$runtime" /api
replay "$checkpoint_digest"
fixture "$restore_net" "$restore_url" verify "$restore_journal"
expect_failure 'an untrusted object inventory' 'private copy digest mismatch' recover_objects restore-objects journal "$wrong_digest"
expect_failure 'a previously valid object inventory' 'inventory does not match the selected cutoff and archives' \
  recover_objects restore-objects prior "$prior_inventory_digest"
recover_objects restore-objects journal "$inventory_digest"
replay "$checkpoint_digest"
fixture "$restore_net" "$restore_url" cleanup "$restore_journal"
replay "$checkpoint_digest"
fixture "$restore_net" "$restore_url" verify "$restore_journal"
recover_objects verify-objects journal "$inventory_digest"
printf '%s\n' 'Verified two private derivatives; six deleted, blocked or expired derivatives were excluded.'

wait_for_service() {
  local container=$1 binary=$2
  for _ in {1..30}; do
    if docker exec "$container" "$binary" healthcheck >/dev/null 2>&1; then return 0; fi
    sleep 1
  done
  printf '%s\n' 'Restored service readiness failed.' >&2
  return 1
}
# Readiness is measured after reconciliation with all outbound delivery disabled.
# The verified internal network remains detached from public ingress.
service_flags=(-e APP_ENV=dev -e "DATABASE_URL=$restore_url" -e SMTP_MODE=off -e PUSH_MODE=off -e WORKER_DELIVERY_ENABLED=false)
service_mounts=("${key_mount[@]}" --mount "type=volume,source=$restore_journal,target=/journal")
docker run -d --name "$project-worker" --label "$label=$project" --network "$restore_net" --network-alias worker \
  "${service_flags[@]}" "${service_mounts[@]}" "$runtime" /worker >/dev/null
wait_for_service "$project-worker" /worker
docker run -d --name "$project-api" --label "$label=$project" --network "$restore_net" \
  "${service_flags[@]}" "${service_mounts[@]}" \
  -e AUTH_OTP_KEY_FILE=/run/auth-keys/otp -e AUTH_REPLAY_KEY_FILE=/run/auth-keys/replay \
  -e STAFF_AUTH_KEY_FILE=/run/auth-keys/staff -e CASE_CREATE_KEY_FILE=/run/auth-keys/case-create \
  -e PUSH_DEVICE_KEY_FILE=/run/auth-keys/push-device -e AUTH_TERMS_VERSION=demo-terms-v1 \
  -e AUTH_PRIVACY_VERSION=demo-privacy-v1 -e CASE_UGC_RULES_VERSION=demo-ugc-v1 \
  -e STAFF_ADMIN_ORIGIN=http://localhost:13000 -e WORKER_READY_URL=http://worker:8080/readyz \
  "$runtime" /api >/dev/null
wait_for_service "$project-api" /api
[[ $(docker inspect --format '{{len .HostConfig.PortBindings}}' "$project-api") == 0 ]]

rpo=$((outage_at - backup_at))
rto=$(($(date -u +%s) - outage_at))
printf 'rpo_seconds=%d\nrto_seconds=%d\n' "$rpo" "$rto"
if ((rpo < 0 || rpo > 24 * 60 * 60 || rto < 0 || rto > 4 * 60 * 60)); then
  printf '%s\n' 'Observed recovery fell outside the pilot timing bounds.' >&2
  exit 1
fi
printf '%s\n' 'The isolated database passed restore, journal replay, deletion cleanup and API readiness.'
