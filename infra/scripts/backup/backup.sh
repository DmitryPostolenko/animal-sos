#!/bin/bash
# shellcheck source=infra/backup/common.sh
source /usr/local/lib/animal-sos-backup.sh
[[ $# == 1 ]] || fail 'Usage: backup SNAPSHOT_ID'
archive=$(archive_path "$1")
require_database_connection
recipients=${AGE_RECIPIENTS_FILE:-/run/secrets/age-recipients}
[[ -f $recipients && -r $recipients ]] || fail 'Missing age recipients file.'

started=$(date +%s)
pending=$(mktemp /archives/.backup.XXXXXXXX)
trap 'rm -f -- "$pending"' EXIT
trap 'exit 1' HUP INT TERM
# pipefail prevents publishing even a valid age stream when pg_dump fails mid-dump.
if ! { pg_dump --no-password --format=custom | age --encrypt -R "$recipients"; } >"$pending" 2>/dev/null; then
    fail 'Database backup or encryption failed.'
fi
digest=$(sha256sum "$pending")
# link(2) never replaces an existing name, even if another backup wins a race.
ln -T -- "$pending" "$archive" 2>/dev/null || fail 'Archive publish failed. Use a new ID and a hard-link-capable store.'
sync -f /archives || fail 'Archive published but store synchronization failed. Inspect it before retrying.'
printf 'backup_started_epoch=%s\nbackup_completed_epoch=%s\nbackup_archive_sha256=%s\n' \
    "$started" "$(date +%s)" "${digest%% *}"
