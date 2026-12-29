#!/bin/bash
# shellcheck source=infra/backup/common.sh
source /usr/local/lib/animal-sos-backup.sh
[[ $# == 2 ]] || fail 'Usage: restore SNAPSHOT_ID TARGET_DB'
archive=$(archive_path "$1")
require_database_connection
target=$2
[[ $PGDATABASE == postgres && $target =~ ^[a-z][a-z0-9_]{0,62}$ ]] ||
    fail 'Use the postgres maintenance database and a new simple target name.'
[[ $target != postgres && $target != template0 && $target != template1 ]] || fail 'Reserved target database.'
[[ ${BACKUP_EXPECTED_SHA256:-} =~ ^[0-9a-f]{64}$ ]] || fail 'Supply the archive digest from the independent backup record.'
[[ -f $archive && ! -L $archive ]] || fail 'Expected a regular encrypted archive.'
identity=${AGE_IDENTITY_FILE:-/run/secrets/age-identity}
[[ -f $identity && -r $identity ]] || fail 'Missing age identity file.'
mountpoint -q /restore-scratch && [[ $(stat -f -c %T /restore-scratch) == tmpfs ]] &&
    [[ $(stat -c '%u:%a' /restore-scratch) == "$(id -u):700" ]] ||
    fail 'Mount /restore-scratch as a private mode-0700 tmpfs owned by the recovery user.'

started=$(date +%s)
scratch=$(mktemp -d /restore-scratch/restore.XXXXXXXX)
trap 'rm -f -- "$scratch/archive.age" "$scratch/archive.dump"; rmdir -- "$scratch"' EXIT
trap 'exit 1' HUP INT TERM
# Verify and decrypt the same immutable copy, even if the source is replaced during transfer.
cp -- "$archive" "$scratch/archive.age" 2>/dev/null || fail 'Archive transfer to private tmpfs failed.'
digest=$(sha256sum "$scratch/archive.age")
[[ ${digest%% *} == "$BACKUP_EXPECTED_SHA256" ]] || fail 'Archive digest mismatch.'
age --decrypt -i "$identity" "$scratch/archive.age" >"$scratch/archive.dump" 2>/dev/null ||
    fail 'Archive decryption or authentication failed.'
pg_restore --format=custom --list "$scratch/archive.dump" >/dev/null 2>&1 || fail 'Invalid PostgreSQL custom archive.'

policy=/usr/local/lib/animal-sos-restore
check_policy() {
    psql -X -w -q --single-transaction -v ON_ERROR_STOP=1 "$@" >/dev/null 2>&1
}
check_policy -d postgres -f "$policy/role.sql" ||
    fail 'Recovery requires an isolated, unprivileged NOLOGIN runtime role.'

# CREATE DATABASE is the atomic empty-target check, including concurrent restore attempts.
createdb --no-password --maintenance-db=postgres --template=template0 "$target" >/dev/null 2>&1 ||
    fail 'Could not create a new recovery database. Check target name, connection and role.'
# Seal the empty target before loading data. Never bootstrap table privileges from the current schema.
check_policy -d "$target" -v restore_database_only=1 -f "$policy/role.sql" -f "$policy/grants.sql" ||
    fail 'Cannot restrict recovery database access. Keep the target isolated.'
pg_restore --no-password --single-transaction --exit-on-error --format=custom --dbname="$target" \
    "$scratch/archive.dump" >/dev/null 2>&1 ||
    fail 'Transactional database restore failed. Inspect the isolated target and use a new name for a retry.'
check_policy -d "$target" -f "$policy/verify.sql" ||
    fail 'Restored access policy mismatch. Keep the target isolated and use a new name for a retry.'
printf 'restore_started_epoch=%s\nrestore_completed_epoch=%s\n' "$started" "$(date +%s)"
